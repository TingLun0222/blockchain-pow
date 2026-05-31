package node

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/config"
	"github.com/bc-pow/eth-pow/core"
	"github.com/bc-pow/eth-pow/p2p"
	"github.com/bc-pow/eth-pow/rpc"
)

// Full is a full node: stores the complete chain, validates everything, serves RPC.
type Full struct {
	*baseNode
}

// NewFull builds a full node from cfg.
func NewFull(cfg *config.Config, log zerolog.Logger) (*Full, error) {
	base, err := newBaseNode(cfg, log)
	if err != nil {
		return nil, err
	}
	n := &Full{baseNode: base}

	srvCfg := p2p.ServerConfig{
		ListenAddr: fmt.Sprintf(":%d", cfg.P2PPort),
		MaxPeers:   cfg.MaxPeers,
	}
	n.srv = p2p.NewServer(srvCfg, n.handleMsg, log)
	n.disc = p2p.NewDiscovery(n.srv, cfg.BootPeers, log)
	n.rpcSrv = rpc.New(n.chain, n, fmt.Sprintf(":%d", cfg.RPCPort), log)

	return n, nil
}

// Start launches all services including a background sync loop.
func (n *Full) Start(ctx context.Context) error {
	if err := n.srv.Start(ctx); err != nil {
		return fmt.Errorf("p2p start: %w", err)
	}
	n.disc.Bootstrap()
	if err := n.rpcSrv.Start(ctx); err != nil {
		return fmt.Errorf("rpc start: %w", err)
	}
	go n.syncLoop(ctx)
	n.log.Info().Str("type", "full").Msg("node started")
	return nil
}

// Wait blocks until all P2P goroutines finish.
func (n *Full) Wait() { n.srv.Wait() }

// syncLoop periodically requests headers from peers so the node catches up
// after a late join or network partition.
func (n *Full) syncLoop(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			head := n.chain.Head()
			req := p2p.GetHeadersMsg{From: head.Header.Number + 1, Count: 64}
			env, _ := p2p.MakeEnvelope(p2p.MsgGetHeaders, req)
			n.srv.Broadcast(env, nil)
		}
	}
}

// handleMsg dispatches inbound P2P messages.
func (n *Full) handleMsg(peer *p2p.Peer, env p2p.Envelope) {
	switch env.Type {
	case p2p.MsgNewBlock:
		n.handleNewBlock(peer, env.Payload)
	case p2p.MsgNewTx:
		n.handleNewTx(peer, env.Payload)
	case p2p.MsgGetHeaders:
		n.handleGetHeaders(peer, env.Payload)
	case p2p.MsgHeaders:
		n.handleSyncHeaders(peer, env.Payload)
	case p2p.MsgGetBlockBodies:
		n.handleGetBlockBodies(peer, env.Payload)
	case p2p.MsgBlockBodies:
		n.handleSyncBlockBodies(env.Payload)
	case p2p.MsgGetProof:
		n.handleGetProof(peer, env.Payload)
	case p2p.MsgGetPeers:
		n.disc.SharePeers(peer)
	case p2p.MsgPeers:
		n.disc.HandlePeers(env.Payload)
	case p2p.MsgPing:
		resp, _ := p2p.MakeEnvelope(p2p.MsgPong, nil)
		peer.Send(resp) //nolint:errcheck
	}
}

// handleSyncHeaders receives headers from peers during catch-up sync and
// immediately requests the corresponding block bodies.
func (n *Full) handleSyncHeaders(peer *p2p.Peer, raw json.RawMessage) {
	var dtos []p2p.HeaderDTO
	if err := json.Unmarshal(raw, &dtos); err != nil || len(dtos) == 0 {
		return
	}
	hashes := make([]p2p.HashHex, 0, len(dtos))
	for _, d := range dtos {
		h := p2p.DTOToHeader(d)
		hashes = append(hashes, p2p.HashHex(core.HashHeader(&h)))
	}
	req := p2p.GetBlockBodiesMsg{Hashes: hashes}
	env, _ := p2p.MakeEnvelope(p2p.MsgGetBlockBodies, req)
	peer.Send(env) //nolint:errcheck
}

// handleSyncBlockBodies inserts received blocks in number order.
func (n *Full) handleSyncBlockBodies(raw json.RawMessage) {
	var dtos []p2p.BlockDTO
	if err := json.Unmarshal(raw, &dtos); err != nil || len(dtos) == 0 {
		return
	}
	sort.Slice(dtos, func(i, j int) bool {
		return dtos[i].Header.Number < dtos[j].Header.Number
	})
	for _, dto := range dtos {
		blk := p2p.DTOToBlock(dto)
		if err := n.chain.InsertBlock(&blk); err != nil {
			n.log.Debug().Err(err).Uint64("number", blk.Header.Number).Msg("sync insert failed")
			return
		}
	}
}
