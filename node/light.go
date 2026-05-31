package node

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/config"
	"github.com/bc-pow/eth-pow/consensus"
	"github.com/bc-pow/eth-pow/core"
	ethcrypto "github.com/bc-pow/eth-pow/crypto"
	"github.com/bc-pow/eth-pow/merkle"
	"github.com/bc-pow/eth-pow/p2p"
	"github.com/bc-pow/eth-pow/rpc"
	"github.com/bc-pow/eth-pow/storage"
)

// Light stores only block headers and verifies PoW; balances are
// proven via Merkle proofs fetched from full nodes.
type Light struct {
	cfg    *config.Config
	db     *storage.DB
	pow    *consensus.Engine
	srv    *p2p.Server
	disc   *p2p.Discovery
	rpcSrv *rpc.Server
	log    zerolog.Logger

	mu           sync.RWMutex
	headers      map[uint64]*core.BlockHeader // number → header
	headNum      uint64
	proofResults sync.Map // [20]byte → ProofResult
}

// NewLight creates a light node.
func NewLight(cfg *config.Config, log zerolog.Logger) (*Light, error) {
	db, err := storage.Open(cfg.DataDir)
	if err != nil {
		return nil, fmt.Errorf("open storage: %w", err)
	}

	pow := consensus.New(log)
	n := &Light{
		cfg:     cfg,
		db:      db,
		pow:     pow,
		log:     log,
		headers: make(map[uint64]*core.BlockHeader),
	}

	srvCfg := p2p.ServerConfig{
		ListenAddr: fmt.Sprintf(":%d", cfg.P2PPort),
		MaxPeers:   cfg.MaxPeers,
	}
	n.srv = p2p.NewServer(srvCfg, n.handleMsg, log)
	n.disc = p2p.NewDiscovery(n.srv, cfg.BootPeers, log)
	n.rpcSrv = rpc.New(n, n, fmt.Sprintf(":%d", cfg.RPCPort), log)

	// Insert genesis header.
	genesis, _ := core.NewGenesisBlock(core.DefaultGenesisAlloc(), cfg.Difficulty)
	n.headers[0] = &genesis.Header
	n.headNum = 0

	return n, nil
}

// Start launches all services.
func (n *Light) Start(ctx context.Context) error {
	if err := n.srv.Start(ctx); err != nil {
		return fmt.Errorf("p2p start: %w", err)
	}
	n.disc.Bootstrap()
	if err := n.rpcSrv.Start(ctx); err != nil {
		return fmt.Errorf("rpc start: %w", err)
	}
	n.log.Info().Str("type", "light").Msg("light node started")
	return nil
}

// Wait blocks until goroutines exit.
func (n *Light) Wait() { n.srv.Wait() }

// --- rpc.ChainReader implementation ---

func (n *Light) Head() *core.Block {
	n.mu.RLock()
	hdr := n.headers[n.headNum]
	n.mu.RUnlock()
	if hdr == nil {
		return &core.Block{}
	}
	return &core.Block{Header: *hdr, Hash: core.HashHeader(hdr)}
}

func (n *Light) GetBlock(_ [32]byte) (*core.Block, error) {
	return nil, fmt.Errorf("light node: full blocks not stored")
}

func (n *Light) GetHeaderByNumber(number uint64) (*core.BlockHeader, error) {
	n.mu.RLock()
	hdr, ok := n.headers[number]
	n.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("header %d not found", number)
	}
	return hdr, nil
}

func (n *Light) CurrentState() *core.State {
	// Light nodes have no local state; return empty.
	return core.NewState()
}

// --- rpc.TxSubmitter: forward to a full-node peer ---

func (n *Light) SubmitTx(tx *core.Transaction) error {
	env, err := p2p.MakeEnvelope(p2p.MsgNewTx, p2p.TxToDTO(tx))
	if err != nil {
		return fmt.Errorf("marshal tx: %w", err)
	}
	n.srv.Broadcast(env, nil)
	return nil
}

// --- P2P handler ---

func (n *Light) handleMsg(peer *p2p.Peer, env p2p.Envelope) {
	switch env.Type {
	case p2p.MsgNewBlock:
		n.handleNewBlock(peer, env.Payload)
	case p2p.MsgHeaders:
		n.handleHeaders(env.Payload)
	case p2p.MsgProof:
		n.handleProof(env.Payload)
	case p2p.MsgGetPeers:
		n.disc.SharePeers(peer)
	case p2p.MsgPeers:
		n.disc.HandlePeers(env.Payload)
	case p2p.MsgPing:
		resp, _ := p2p.MakeEnvelope(p2p.MsgPong, nil)
		peer.Send(resp) //nolint:errcheck
	}
}

func (n *Light) handleNewBlock(peer *p2p.Peer, raw json.RawMessage) {
	var dto p2p.BlockDTO
	if err := json.Unmarshal(raw, &dto); err != nil {
		n.log.Warn().Err(err).Msg("bad new_block")
		return
	}
	hdr := p2p.DTOToHeader(dto.Header)
	if !n.pow.ValidatePoW(&hdr) {
		n.log.Warn().Uint64("number", hdr.Number).Msg("PoW invalid, header rejected")
		return
	}

	n.mu.Lock()
	if hdr.Number > n.headNum {
		n.headNum = hdr.Number
	}
	n.headers[hdr.Number] = &hdr
	n.mu.Unlock()

	if err := n.db.PutHeader(hdr.Number, &hdr); err != nil {
		n.log.Warn().Err(err).Msg("persist header failed")
	}

	hdrHash := core.HashHeader(&hdr)
	n.log.Info().Uint64("number", hdr.Number).Hex("hash", hdrHash[:4]).Msg("header accepted")
}

func (n *Light) handleHeaders(raw json.RawMessage) {
	var dtos []p2p.HeaderDTO
	if err := json.Unmarshal(raw, &dtos); err != nil {
		return
	}
	for _, d := range dtos {
		hdr := p2p.DTOToHeader(d)
		if !n.pow.ValidatePoW(&hdr) {
			continue
		}
		n.mu.Lock()
		n.headers[hdr.Number] = &hdr
		if hdr.Number > n.headNum {
			n.headNum = hdr.Number
		}
		n.mu.Unlock()
	}
}

// ProofResult holds a verified balance proof.
type ProofResult struct {
	Balance uint64
	Nonce   uint64
	Valid   bool
}

func (n *Light) handleProof(raw json.RawMessage) {
	var msg p2p.ProofMsg
	if err := json.Unmarshal(raw, &msg); err != nil {
		n.log.Warn().Err(err).Msg("bad proof msg")
		return
	}

	// Verify the proof against the state root in the latest known header.
	n.mu.RLock()
	hdr := n.headers[n.headNum]
	n.mu.RUnlock()
	if hdr == nil {
		return
	}

	stateRoot := hdr.StateRoot
	if [32]byte(msg.StateRoot) != stateRoot {
		n.log.Warn().Msg("proof state root mismatch")
		return
	}

	// Re-derive the leaf bytes for this account (must match core/state.go AccountLeafBytes).
	addr := [20]byte(msg.Address)
	leaf := core.AccountLeafBytes(addr, core.Account{Balance: msg.Balance, Nonce: msg.Nonce})
	leafHash := ethcrypto.SHA256Hash(leaf)

	valid := merkle.VerifyProof(stateRoot, leafHash, msg.Proof)
	result := ProofResult{Balance: msg.Balance, Nonce: msg.Nonce, Valid: valid}
	n.proofResults.Store(addr, result)

	n.log.Info().
		Hex("addr", addr[:]).
		Uint64("balance", msg.Balance).
		Bool("valid", valid).
		Msg("proof received")
}

// RequestProof asks a connected peer for an account's Merkle proof.
func (n *Light) RequestProof(addr [20]byte) {
	head := n.Head()
	env, _ := p2p.MakeEnvelope(p2p.MsgGetProof, p2p.GetProofMsg{
		BlockHash: p2p.HashHex(head.Hash),
		Address:   p2p.AddrHex(addr),
	})
	n.srv.Broadcast(env, nil)
}

