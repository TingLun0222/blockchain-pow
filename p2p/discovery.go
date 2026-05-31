package p2p

import (
	"encoding/json"
	"time"

	"github.com/rs/zerolog"
)

const dialTimeout = 5 * time.Second

// Discovery handles bootstrap and periodic peer exchange.
type Discovery struct {
	srv    *Server
	boots  []string
	log    zerolog.Logger
}

// NewDiscovery creates a Discovery that connects to the given bootstrap peers.
func NewDiscovery(srv *Server, bootstrapPeers []string, log zerolog.Logger) *Discovery {
	return &Discovery{srv: srv, boots: bootstrapPeers, log: log}
}

// Bootstrap dials all bootstrap peers.
func (d *Discovery) Bootstrap() {
	for _, addr := range d.boots {
		if err := d.srv.Connect(addr); err != nil {
			d.log.Warn().Err(err).Str("boot", addr).Msg("bootstrap connect failed")
		}
	}
}

// SharePeers sends our known peer list to p.
func (d *Discovery) SharePeers(p *Peer) {
	env, err := MakeEnvelope(MsgPeers, PeersMsg{Addrs: d.srv.PeerAddrs()})
	if err != nil {
		return
	}
	_ = p.Send(env)
}

// HandlePeers processes an inbound MsgPeers message and dials new ones.
func (d *Discovery) HandlePeers(data json.RawMessage) {
	var msg PeersMsg
	if err := json.Unmarshal(data, &msg); err != nil {
		d.log.Warn().Err(err).Msg("bad peers msg")
		return
	}
	known := make(map[string]bool)
	for _, a := range d.srv.PeerAddrs() {
		known[a] = true
	}
	for _, addr := range msg.Addrs {
		if known[addr] {
			continue
		}
		if len(d.srv.PeerAddrs()) >= d.srv.MaxPeers() {
			break
		}
		if err := d.srv.Connect(addr); err != nil {
			d.log.Debug().Err(err).Str("peer", addr).Msg("peer exchange dial failed")
		}
	}
}
