package core

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"sync"

	ethcrypto "github.com/bc-pow/eth-pow/crypto"
	"github.com/bc-pow/eth-pow/merkle"
)

// Account is the on-chain state of a single address.
type Account struct {
	Balance uint64 `json:"balance"`
	Nonce   uint64 `json:"nonce"`
}

// State is an in-memory map from address to account, protected by a mutex.
type State struct {
	mu       sync.RWMutex
	accounts map[[20]byte]*Account
}

// NewState constructs an empty state.
func NewState() *State {
	return &State{accounts: make(map[[20]byte]*Account)}
}

// GetAccount returns a copy of the account at addr (zero value if missing).
func (s *State) GetAccount(addr [20]byte) Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if acc, ok := s.accounts[addr]; ok {
		return *acc
	}
	return Account{}
}

// GetBalance returns the balance of addr.
func (s *State) GetBalance(addr [20]byte) uint64 {
	return s.GetAccount(addr).Balance
}

// GetNonce returns the nonce of addr.
func (s *State) GetNonce(addr [20]byte) uint64 {
	return s.GetAccount(addr).Nonce
}

// SetAccount overwrites the account at addr.
func (s *State) SetAccount(addr [20]byte, acc Account) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := acc
	s.accounts[addr] = &cp
}

// ApplyTransaction validates and applies a value transfer.
func (s *State) ApplyTransaction(tx *Transaction) error {
	if err := tx.VerifySender(); err != nil {
		return fmt.Errorf("signature invalid: %w", err)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	from := s.getOrCreate(tx.From)
	if from.Balance < tx.Value {
		return fmt.Errorf("insufficient balance: have %d need %d", from.Balance, tx.Value)
	}
	if from.Nonce != tx.Nonce {
		return fmt.Errorf("nonce mismatch: state %d tx %d", from.Nonce, tx.Nonce)
	}

	from.Balance -= tx.Value
	from.Nonce++

	to := s.getOrCreate(tx.To)
	to.Balance += tx.Value

	return nil
}

// ApplyCoinbase credits the block reward to miner.
func (s *State) ApplyCoinbase(miner [20]byte, reward uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc := s.getOrCreate(miner)
	if acc.Balance > math.MaxUint64-reward {
		acc.Balance = math.MaxUint64
		return
	}
	acc.Balance += reward
}

func (s *State) getOrCreate(addr [20]byte) *Account {
	acc, ok := s.accounts[addr]
	if !ok {
		acc = &Account{}
		s.accounts[addr] = acc
	}
	return acc
}

// Copy returns an independent deep copy of the state.
func (s *State) Copy() *State {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ns := NewState()
	for addr, acc := range s.accounts {
		cp := *acc
		ns.accounts[addr] = &cp
	}
	return ns
}

// Snapshot returns all account data as a plain map.
func (s *State) Snapshot() map[[20]byte]Account {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[[20]byte]Account, len(s.accounts))
	for addr, acc := range s.accounts {
		out[addr] = *acc
	}
	return out
}

// AccountLeafBytes returns the deterministic 36-byte leaf encoding for an account:
// 20-byte address || 8-byte balance (BigEndian) || 8-byte nonce (BigEndian).
// Used by both state root computation and light node proof verification.
func AccountLeafBytes(addr [20]byte, acc Account) []byte {
	entry := make([]byte, 36)
	copy(entry[:20], addr[:])
	binary.BigEndian.PutUint64(entry[20:], acc.Balance)
	binary.BigEndian.PutUint64(entry[28:], acc.Nonce)
	return entry
}

// accountLeaves sorts accounts by address and returns their deterministic leaf data.
func accountLeaves(snap map[[20]byte]Account) ([][20]byte, [][]byte) {
	addrs := make([][20]byte, 0, len(snap))
	for addr := range snap {
		addrs = append(addrs, addr)
	}
	sort.Slice(addrs, func(i, j int) bool {
		for k := 0; k < 20; k++ {
			if addrs[i][k] != addrs[j][k] {
				return addrs[i][k] < addrs[j][k]
			}
		}
		return false
	})
	data := make([][]byte, len(addrs))
	for i, addr := range addrs {
		data[i] = AccountLeafBytes(addr, snap[addr])
	}
	return addrs, data
}

// ComputeRoot returns the Merkle root of all accounts sorted by address.
func (s *State) ComputeRoot() [32]byte {
	snap := s.Snapshot()
	if len(snap) == 0 {
		return ethcrypto.ZeroHash
	}
	_, data := accountLeaves(snap)
	return merkle.Build(data).Root
}

// GenerateAccountProof returns the Merkle root and proof for addr's account.
func (s *State) GenerateAccountProof(addr [20]byte) ([32]byte, []merkle.ProofElement) {
	snap := s.Snapshot()
	addrs, data := accountLeaves(snap)
	idx := -1
	for i, a := range addrs {
		if a == addr {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ethcrypto.ZeroHash, nil
	}
	return merkle.GenerateProof(data, idx)
}
