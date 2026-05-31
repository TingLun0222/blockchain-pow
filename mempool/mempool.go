package mempool

import (
	"fmt"
	"sync"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/core"
)

const maxSize = 4096

// Mempool is a thread-safe pending-transaction pool ordered by insertion time.
type Mempool struct {
	mu     sync.RWMutex
	txs    map[[32]byte]*core.Transaction
	order  [][32]byte // insertion order for deterministic picking
	log    zerolog.Logger
}

// New creates an empty Mempool.
func New(log zerolog.Logger) *Mempool {
	return &Mempool{
		txs:   make(map[[32]byte]*core.Transaction),
		order: make([][32]byte, 0, 256),
		log:   log,
	}
}

// Add validates basic fields and adds tx if not already present.
func (m *Mempool) Add(tx *core.Transaction) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.txs) >= maxSize {
		return fmt.Errorf("mempool full")
	}
	if _, exists := m.txs[tx.Hash]; exists {
		return nil // idempotent
	}
	if tx.Hash != core.HashTransaction(tx) {
		return fmt.Errorf("tx hash mismatch")
	}
	if err := tx.VerifySender(); err != nil {
		return fmt.Errorf("invalid tx: %w", err)
	}

	m.txs[tx.Hash] = tx
	m.order = append(m.order, tx.Hash)
	m.log.Debug().Hex("hash", tx.Hash[:4]).Msg("tx added to mempool")
	return nil
}

// Remove deletes tx from the pool (called after a block is mined/received).
func (m *Mempool) Remove(hash [32]byte) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.txs, hash)
	// Lazy removal from order slice; compacted on next Pick.
}

// Pick returns up to n pending transactions in insertion order and removes
// them from the pool (caller owns them once returned).
func (m *Mempool) Pick(n int) []*core.Transaction {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Compact order slice.
	valid := m.order[:0]
	for _, h := range m.order {
		if _, ok := m.txs[h]; ok {
			valid = append(valid, h)
		}
	}
	m.order = valid

	if n > len(m.order) {
		n = len(m.order)
	}
	picked := make([]*core.Transaction, 0, n)
	for i := 0; i < n; i++ {
		h := m.order[i]
		if tx, ok := m.txs[h]; ok {
			picked = append(picked, tx)
			delete(m.txs, h)
		}
	}
	m.order = m.order[n:]
	return picked
}

// Len returns the current pool size.
func (m *Mempool) Len() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.txs)
}

// All returns a snapshot of all pending transactions.
func (m *Mempool) All() []*core.Transaction {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*core.Transaction, 0, len(m.txs))
	for _, tx := range m.txs {
		out = append(out, tx)
	}
	return out
}
