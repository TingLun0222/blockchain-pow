package node

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/config"
	"github.com/bc-pow/eth-pow/consensus"
	"github.com/bc-pow/eth-pow/core"
	"github.com/bc-pow/eth-pow/merkle"
	"github.com/bc-pow/eth-pow/p2p"
	"github.com/bc-pow/eth-pow/rpc"
)

const maxTxPerBlock = 50

// Miner extends baseNode with a proof-of-work mining loop.
type Miner struct {
	*baseNode
	minerAddr [20]byte
	wg        sync.WaitGroup
}

// NewMiner creates a fully wired miner node.
func NewMiner(cfg *config.Config, log zerolog.Logger) (*Miner, error) {
	base, err := newBaseNode(cfg, log)
	if err != nil {
		return nil, err
	}
	m := &Miner{
		baseNode:  base,
		minerAddr: cfg.MinerAddr,
	}

	srvCfg := p2p.ServerConfig{
		ListenAddr: fmt.Sprintf(":%d", cfg.P2PPort),
		MaxPeers:   cfg.MaxPeers,
	}
	m.srv = p2p.NewServer(srvCfg, m.handleMsg, log)
	m.disc = p2p.NewDiscovery(m.srv, cfg.BootPeers, log)
	m.rpcSrv = rpc.New(m.chain, m, fmt.Sprintf(":%d", cfg.RPCPort), log)

	return m, nil
}

// Start launches P2P, RPC, and the mining loop.
func (m *Miner) Start(ctx context.Context) error {
	if err := m.srv.Start(ctx); err != nil {
		return fmt.Errorf("p2p start: %w", err)
	}
	m.disc.Bootstrap()
	if err := m.rpcSrv.Start(ctx); err != nil {
		return fmt.Errorf("rpc start: %w", err)
	}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.mineLoop(ctx)
	}()
	m.log.Info().
		Str("type", "miner").
		Hex("coinbase", m.minerAddr[:]).
		Msg("miner started")
	return nil
}

// Wait blocks until the mining goroutine and all P2P goroutines have exited.
func (m *Miner) Wait() {
	m.wg.Wait()
	m.srv.Wait()
}

func (m *Miner) mineLoop(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}

		blk, err := m.buildCandidate()
		if err != nil {
			m.log.Error().Err(err).Msg("build candidate failed")
			time.Sleep(time.Second)
			continue
		}

		blk.Header.Difficulty = consensus.AdjustDifficulty(m.chain, blk.Header.Difficulty)

		mineCtx, cancel := context.WithCancel(ctx)
		minedHdr, err := m.pow.Mine(mineCtx, blk.Header)
		cancel()
		if err != nil {
			continue
		}

		blk.Header = minedHdr
		blk.Hash = core.HashHeader(&blk.Header)

		if err := m.chain.InsertBlock(blk); err != nil {
			m.log.Warn().Err(err).Msg("self-mined block rejected")
			continue
		}

		dto := p2p.BlockToDTO(blk)
		env, _ := p2p.MakeEnvelope(p2p.MsgNewBlock, dto)
		m.srv.Broadcast(env, nil)

		m.log.Info().
			Uint64("number", blk.Header.Number).
			Hex("hash", blk.Hash[:4]).
			Int("txs", len(blk.Transactions)).
			Msg("block mined and broadcast")
	}
}

func (m *Miner) buildCandidate() (*core.Block, error) {
	head := m.chain.Head()
	txs := m.pool.Pick(maxTxPerBlock)

	stCopy := m.chain.CurrentState().Copy()
	stCopy.ApplyCoinbase(m.minerAddr, core.CoinbaseReward)

	validTxs := make([]core.Transaction, 0, len(txs))
	for _, tx := range txs {
		if err := stCopy.ApplyTransaction(tx); err != nil {
			m.log.Debug().Err(err).Hex("tx", tx.Hash[:4]).Msg("tx invalid, skipping")
			continue
		}
		validTxs = append(validTxs, *tx)
	}

	txLeaves := make([][32]byte, len(validTxs))
	for i, tx := range validTxs {
		txLeaves[i] = tx.Hash
	}
	txRoot := merkle.BuildFromHashes(txLeaves).Root
	stateRoot := stCopy.ComputeRoot()

	hdr := core.BlockHeader{
		ParentHash: head.Hash,
		StateRoot:  stateRoot,
		TxRoot:     txRoot,
		Difficulty: head.Header.Difficulty,
		Number:     head.Header.Number + 1,
		Timestamp:  time.Now().Unix(),
		Miner:      m.minerAddr,
	}
	return &core.Block{Header: hdr, Transactions: validTxs}, nil
}

func (m *Miner) handleMsg(peer *p2p.Peer, env p2p.Envelope) {
	switch env.Type {
	case p2p.MsgNewBlock:
		m.handleNewBlock(peer, env.Payload)
	case p2p.MsgNewTx:
		m.handleNewTx(peer, env.Payload)
	case p2p.MsgGetHeaders:
		m.handleGetHeaders(peer, env.Payload)
	case p2p.MsgHeaders:
		// Miner is the canonical chain source; ignore sync responses.
	case p2p.MsgGetBlockBodies:
		m.handleGetBlockBodies(peer, env.Payload)
	case p2p.MsgBlockBodies:
		// Ignore; miner doesn't sync from others.
	case p2p.MsgGetProof:
		m.handleGetProof(peer, env.Payload)
	case p2p.MsgGetPeers:
		m.disc.SharePeers(peer)
	case p2p.MsgPeers:
		m.disc.HandlePeers(env.Payload)
	case p2p.MsgPing:
		resp, _ := p2p.MakeEnvelope(p2p.MsgPong, nil)
		peer.Send(resp) //nolint:errcheck
	}
}
