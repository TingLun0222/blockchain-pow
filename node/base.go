package node

import (
	"encoding/json"
	"fmt"
	"net"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/config"
	"github.com/bc-pow/eth-pow/consensus"
	"github.com/bc-pow/eth-pow/core"
	"github.com/bc-pow/eth-pow/mempool"
	"github.com/bc-pow/eth-pow/p2p"
	"github.com/bc-pow/eth-pow/rpc"
	"github.com/bc-pow/eth-pow/storage"
)

// baseNode holds the fields and handlers shared by Full and Miner.
type baseNode struct {
	cfg    *config.Config
	chain  *core.Blockchain
	pool   *mempool.Mempool
	srv    *p2p.Server
	disc   *p2p.Discovery
	rpcSrv *rpc.Server
	pow    *consensus.Engine
	log    zerolog.Logger
}

// newBaseNode initialises the chain, mempool, and PoW engine.
// The caller must still assign srv, disc, and rpcSrv after wiring the handler.
func newBaseNode(cfg *config.Config, log zerolog.Logger) (*baseNode, error) {
	db, err := storage.Open(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("open storage: %w", err)
	}
	pow := consensus.New(log)
	genesis, genesisState := core.NewGenesisBlock(core.DefaultGenesisAlloc(), cfg.Difficulty)
	chain, err := core.NewBlockchain(db, genesis, genesisState, pow, log)
	if err != nil {
		return nil, fmt.Errorf("init blockchain: %w", err)
	}
	return &baseNode{
		cfg:   cfg,
		chain: chain,
		pool:  mempool.New(log),
		pow:   pow,
		log:   log,
	}, nil
}

// SubmitTx validates a transaction and adds it to the pool, then broadcasts.
func (b *baseNode) SubmitTx(tx *core.Transaction) error {
	state := b.chain.CurrentState()
	acc := state.GetAccount(tx.From)
	if acc.Balance < tx.Value {
		return fmt.Errorf("insufficient balance")
	}
	if acc.Nonce != tx.Nonce {
		return fmt.Errorf("invalid nonce")
	}
	if err := b.pool.Add(tx); err != nil {
		return fmt.Errorf("mempool: %w", err)
	}
	env, err := p2p.MakeEnvelope(p2p.MsgNewTx, p2p.TxToDTO(tx))
	if err == nil {
		b.srv.Broadcast(env, nil)
	}
	return nil
}

func (b *baseNode) handleNewBlock(sender *p2p.Peer, raw json.RawMessage) {
	var dto p2p.BlockDTO
	if err := json.Unmarshal(raw, &dto); err != nil {
		b.log.Warn().Err(err).Msg("bad new_block payload")
		return
	}
	blk := p2p.DTOToBlock(dto)
	if err := b.chain.InsertBlock(&blk); err != nil {
		b.log.Debug().Err(err).Msg("block rejected")
		return
	}
	for _, tx := range blk.Transactions {
		b.pool.Remove(tx.Hash)
	}
	env, _ := p2p.MakeEnvelope(p2p.MsgNewBlock, dto)
	b.srv.Broadcast(env, sender)
}

func (b *baseNode) handleNewTx(sender *p2p.Peer, raw json.RawMessage) {
	var dto p2p.TxDTO
	if err := json.Unmarshal(raw, &dto); err != nil {
		b.log.Warn().Err(err).Msg("bad new_tx payload")
		return
	}
	tx := p2p.DTOToTx(dto)
	if err := b.pool.Add(&tx); err != nil {
		return
	}
	env, _ := p2p.MakeEnvelope(p2p.MsgNewTx, dto)
	b.srv.Broadcast(env, sender)
}

func (b *baseNode) handleGetHeaders(peer *p2p.Peer, raw json.RawMessage) {
	var req p2p.GetHeadersMsg
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	dtos := make([]p2p.HeaderDTO, 0, req.Count)
	for i := uint64(0); i < req.Count; i++ {
		hdr, err := b.chain.GetHeaderByNumber(req.From + i)
		if err != nil {
			break
		}
		dtos = append(dtos, p2p.HeaderToDTO(hdr))
	}
	env, _ := p2p.MakeEnvelope(p2p.MsgHeaders, dtos)
	peer.Send(env) //nolint:errcheck
}

func (b *baseNode) handleGetBlockBodies(peer *p2p.Peer, raw json.RawMessage) {
	var req p2p.GetBlockBodiesMsg
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	bodies := make([]p2p.BlockDTO, 0, len(req.Hashes))
	for _, h := range req.Hashes {
		blk, err := b.chain.GetBlock([32]byte(h))
		if err != nil {
			continue
		}
		bodies = append(bodies, p2p.BlockToDTO(blk))
	}
	env, _ := p2p.MakeEnvelope(p2p.MsgBlockBodies, bodies)
	peer.Send(env) //nolint:errcheck
}

func (b *baseNode) handleGetProof(peer *p2p.Peer, raw json.RawMessage) {
	var req p2p.GetProofMsg
	if err := json.Unmarshal(raw, &req); err != nil {
		return
	}
	addr := [20]byte(req.Address)
	state := b.chain.CurrentState()
	_, proof := state.GenerateAccountProof(addr)
	acc := state.GetAccount(addr)
	head := b.chain.Head()
	msg := p2p.ProofMsg{
		Address:   req.Address,
		Balance:   acc.Balance,
		Nonce:     acc.Nonce,
		StateRoot: p2p.HashHex(head.Header.StateRoot),
		Proof:     proof,
	}
	env, _ := p2p.MakeEnvelope(p2p.MsgProof, msg)
	peer.Send(env) //nolint:errcheck
}

func (b *baseNode) localAddr() string {
	if host, err := localIP(); err == nil {
		return fmt.Sprintf("%s:%d", host, b.cfg.P2PPort)
	}
	return fmt.Sprintf("localhost:%d", b.cfg.P2PPort)
}

func localIP() (string, error) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return "", err
	}
	for _, a := range addrs {
		if ipnet, ok := a.(*net.IPNet); ok && !ipnet.IP.IsLoopback() && ipnet.IP.To4() != nil {
			return ipnet.IP.String(), nil
		}
	}
	return "", fmt.Errorf("no suitable IP")
}
