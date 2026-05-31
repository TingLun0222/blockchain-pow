package p2p

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sync"

	"github.com/rs/zerolog"
)

// Handler is called for every inbound message from a peer.
type Handler func(peer *Peer, env Envelope)

// Server manages inbound and outbound TCP connections.
type Server struct {
	cfg      ServerConfig
	handler  Handler
	log      zerolog.Logger
	mu       sync.RWMutex
	peers    map[string]*Peer
	listener net.Listener
	wg       sync.WaitGroup
}

// ServerConfig holds Server parameters.
type ServerConfig struct {
	ListenAddr string
	MaxPeers   int
}

// NewServer creates a Server with the given config and message handler.
func NewServer(cfg ServerConfig, handler Handler, log zerolog.Logger) *Server {
	return &Server{
		cfg:     cfg,
		handler: handler,
		log:     log,
		peers:   make(map[string]*Peer),
	}
}

// Start begins listening for inbound connections.
func (s *Server) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.cfg.ListenAddr, err)
	}
	s.listener = ln
	s.log.Info().Str("addr", s.cfg.ListenAddr).Msg("P2P server listening")

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		<-ctx.Done()
		ln.Close()
	}()

	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.acceptLoop()
	}()
	return nil
}

func (s *Server) acceptLoop() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			s.log.Debug().Err(err).Msg("accept stopped")
			return
		}
		peer := NewPeer(conn, s.log)
		if !s.addPeer(peer) {
			s.log.Warn().Str("addr", peer.Addr()).Msg("peer limit reached, dropping")
			peer.Close()
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.runPeer(peer)
		}()
	}
}

// Connect dials addr and registers the resulting peer.
func (s *Server) Connect(addr string) error {
	conn, err := net.DialTimeout("tcp", addr, dialTimeout)
	if err != nil {
		return fmt.Errorf("dial %s: %w", addr, err)
	}
	peer := NewPeer(conn, s.log)
	if !s.addPeer(peer) {
		peer.Close()
		return fmt.Errorf("peer limit reached")
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		s.runPeer(peer)
	}()
	s.log.Info().Str("addr", addr).Msg("connected to peer")
	return nil
}

func (s *Server) addPeer(p *Peer) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.peers) >= s.cfg.MaxPeers {
		return false
	}
	s.peers[p.Addr()] = p
	return true
}

func (s *Server) removePeer(p *Peer) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.peers, p.Addr())
}

func (s *Server) runPeer(p *Peer) {
	defer func() {
		s.removePeer(p)
		p.Close()
		s.log.Info().Str("peer", p.Addr()).Msg("peer disconnected")
	}()
	s.log.Info().Str("peer", p.Addr()).Msg("peer connected")

	for {
		env, err := p.ReadEnvelope()
		if err != nil {
			s.log.Debug().Err(err).Str("peer", p.Addr()).Msg("read error")
			return
		}
		s.handler(p, env)
	}
}

// Broadcast sends env to all connected peers except exclude (may be nil).
func (s *Server) Broadcast(env Envelope, exclude *Peer) {
	s.mu.RLock()
	peers := make([]*Peer, 0, len(s.peers))
	for _, p := range s.peers {
		if p != exclude {
			peers = append(peers, p)
		}
	}
	s.mu.RUnlock()

	for _, p := range peers {
		if err := p.Send(env); err != nil {
			s.log.Warn().Err(err).Str("peer", p.Addr()).Msg("broadcast failed")
		}
	}
}

// Send sends env to a specific peer by address.
func (s *Server) Send(addr string, env Envelope) error {
	s.mu.RLock()
	p, ok := s.peers[addr]
	s.mu.RUnlock()
	if !ok {
		return fmt.Errorf("peer %s not connected", addr)
	}
	return p.Send(env)
}

// MaxPeers returns the configured peer limit.
func (s *Server) MaxPeers() int { return s.cfg.MaxPeers }

// PeerAddrs returns the addresses of all connected peers.
func (s *Server) PeerAddrs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	addrs := make([]string, 0, len(s.peers))
	for a := range s.peers {
		addrs = append(addrs, a)
	}
	return addrs
}

// Wait blocks until all goroutines have exited.
func (s *Server) Wait() { s.wg.Wait() }

// MakeEnvelope is a helper that marshals payload into an Envelope.
func MakeEnvelope(msgType string, payload interface{}) (Envelope, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, fmt.Errorf("marshal payload: %w", err)
	}
	return Envelope{Type: msgType, Payload: json.RawMessage(data)}, nil
}
