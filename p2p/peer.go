package p2p

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/rs/zerolog"
)

// Peer represents a single TCP connection to a remote node.
type Peer struct {
	conn    net.Conn
	addr    string
	log     zerolog.Logger
	sendMu  sync.Mutex
	closeCh chan struct{}
	once    sync.Once
}

// NewPeer wraps an established connection.
func NewPeer(conn net.Conn, log zerolog.Logger) *Peer {
	return &Peer{
		conn:    conn,
		addr:    conn.RemoteAddr().String(),
		log:     log.With().Str("peer", conn.RemoteAddr().String()).Logger(),
		closeCh: make(chan struct{}),
	}
}

// Addr returns the remote address string.
func (p *Peer) Addr() string { return p.addr }

// Send serialises env and writes it with a 4-byte big-endian length prefix.
func (p *Peer) Send(env Envelope) error {
	data, err := json.Marshal(env)
	if err != nil {
		return fmt.Errorf("marshal envelope: %w", err)
	}
	p.sendMu.Lock()
	defer p.sendMu.Unlock()

	hdr := make([]byte, 4)
	binary.BigEndian.PutUint32(hdr, uint32(len(data)))
	if _, err := p.conn.Write(hdr); err != nil {
		return fmt.Errorf("write header: %w", err)
	}
	if _, err := p.conn.Write(data); err != nil {
		return fmt.Errorf("write body: %w", err)
	}
	return nil
}

const readTimeout = 60 * time.Second

// ReadEnvelope blocks until a full message arrives.
func (p *Peer) ReadEnvelope() (Envelope, error) {
	p.conn.SetReadDeadline(time.Now().Add(readTimeout)) //nolint:errcheck
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(p.conn, hdr); err != nil {
		return Envelope{}, fmt.Errorf("read length: %w", err)
	}
	length := binary.BigEndian.Uint32(hdr)
	if length > 8*1024*1024 { // 8 MiB cap
		return Envelope{}, fmt.Errorf("message too large: %d", length)
	}
	body := make([]byte, length)
	if _, err := io.ReadFull(p.conn, body); err != nil {
		return Envelope{}, fmt.Errorf("read body: %w", err)
	}
	var env Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return Envelope{}, fmt.Errorf("unmarshal envelope: %w", err)
	}
	return env, nil
}

// Close shuts down the peer connection.
func (p *Peer) Close() {
	p.once.Do(func() {
		close(p.closeCh)
		p.conn.Close()
	})
}

// Done returns a channel closed when the peer is disconnected.
func (p *Peer) Done() <-chan struct{} { return p.closeCh }
