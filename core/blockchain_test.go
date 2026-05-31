package core

import (
	"fmt"
	"testing"
	"time"

	"github.com/rs/zerolog"
)

// memStore is an in-memory Store for tests.
type memStore struct {
	blocks  map[[32]byte]*Block
	headers map[uint64]*BlockHeader
	head    [32]byte
	accts   map[[20]byte]Account
}

func newMemStore() *memStore {
	return &memStore{
		blocks:  make(map[[32]byte]*Block),
		headers: make(map[uint64]*BlockHeader),
		accts:   make(map[[20]byte]Account),
	}
}

func (m *memStore) GetBlock(h [32]byte) (*Block, error) {
	b, ok := m.blocks[h]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return b, nil
}
func (m *memStore) PutBlock(b *Block) error       { m.blocks[b.Hash] = b; return nil }
func (m *memStore) GetHeaderByNumber(n uint64) (*BlockHeader, error) {
	h, ok := m.headers[n]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return h, nil
}
func (m *memStore) PutHeader(n uint64, h *BlockHeader) error { m.headers[n] = h; return nil }
func (m *memStore) GetHead() ([32]byte, error)               { return m.head, nil }
func (m *memStore) SetHead(h [32]byte) error                 { m.head = h; return nil }
func (m *memStore) GetAccount(a [20]byte) (*Account, error) {
	acc, ok := m.accts[a]
	if !ok {
		return &Account{}, nil
	}
	return &acc, nil
}
func (m *memStore) PutAccount(a [20]byte, acc Account) error { m.accts[a] = acc; return nil }
func (m *memStore) GetAllAccounts() (map[[20]byte]Account, error) {
	cp := make(map[[20]byte]Account, len(m.accts))
	for k, v := range m.accts {
		cp[k] = v
	}
	return cp, nil
}
func (m *memStore) CommitBlock(b *Block, accounts map[[20]byte]Account) error {
	m.blocks[b.Hash] = b
	m.headers[b.Header.Number] = &b.Header
	m.head = b.Hash
	for addr, acc := range accounts {
		m.accts[addr] = acc
	}
	return nil
}

// nopValidator skips PoW checks in tests.
type nopValidator struct{}

func (nopValidator) ValidatePoW(*BlockHeader) bool { return true }

func setupChain(t *testing.T) (*Blockchain, *Block) {
	t.Helper()
	genesis, state := NewGenesisBlock(DefaultGenesisAlloc(), 1)
	log := zerolog.Nop()
	bc, err := NewBlockchain(newMemStore(), genesis, state, nopValidator{}, log)
	if err != nil {
		t.Fatalf("NewBlockchain: %v", err)
	}
	return bc, genesis
}

func TestGenesisBlock(t *testing.T) {
	bc, genesis := setupChain(t)
	head := bc.Head()
	if head.Hash != genesis.Hash {
		t.Fatalf("head hash mismatch")
	}
	if head.Header.Number != 0 {
		t.Fatalf("genesis must be block 0")
	}
}

func TestInsertBlock(t *testing.T) {
	bc, genesis := setupChain(t)

	var miner [20]byte
	miner[19] = 0xFF

	stCopy := bc.CurrentState().Copy()
	stCopy.ApplyCoinbase(miner, CoinbaseReward)
	stateRoot := stCopy.ComputeRoot()

	hdr := BlockHeader{
		ParentHash: genesis.Hash,
		StateRoot:  stateRoot,
		TxRoot:     [32]byte{},
		Difficulty: 1,
		Number:     1,
		Timestamp:  time.Now().Unix(),
		Nonce:      0,
		Miner:      miner,
	}
	hdr.TxRoot = [32]byte{} // empty tx merkle root – Build(nil).Root
	blk := &Block{Header: hdr}
	blk.Hash = HashHeader(&hdr)

	if err := bc.InsertBlock(blk); err != nil {
		t.Fatalf("InsertBlock: %v", err)
	}
	if bc.Head().Header.Number != 1 {
		t.Fatalf("expected head #1")
	}
}

func TestInsertDuplicateParent(t *testing.T) {
	bc, genesis := setupChain(t)

	var miner [20]byte
	stCopy := bc.CurrentState().Copy()
	stCopy.ApplyCoinbase(miner, CoinbaseReward)

	makeBlock := func() *Block {
		hdr := BlockHeader{
			ParentHash: genesis.Hash,
			StateRoot:  stCopy.ComputeRoot(),
			Number:     1,
			Timestamp:  time.Now().Unix(),
			Miner:      miner,
		}
		blk := &Block{Header: hdr}
		blk.Hash = HashHeader(&hdr)
		return blk
	}

	blk := makeBlock()
	if err := bc.InsertBlock(blk); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	// Second insert with same parent is wrong number – should fail.
	blk2 := makeBlock()
	if err := bc.InsertBlock(blk2); err == nil {
		t.Fatal("expected error for duplicate block")
	}
}

func TestApplyCoinbaseOverflow(t *testing.T) {
	s := NewState()
	var miner [20]byte
	s.SetAccount(miner, Account{Balance: ^uint64(0) - 1}) // MaxUint64 - 1

	s.ApplyCoinbase(miner, 100) // would overflow without the guard
	got := s.GetBalance(miner)
	if got != ^uint64(0) {
		t.Fatalf("expected balance capped at MaxUint64, got %d", got)
	}
}

func TestStateRebuildOnRestart(t *testing.T) {
	store := newMemStore()
	genesis, state := NewGenesisBlock(DefaultGenesisAlloc(), 1)
	log := zerolog.Nop()

	// First boot: insert one block so accounts are persisted.
	bc, err := NewBlockchain(store, genesis, state, nopValidator{}, log)
	if err != nil {
		t.Fatalf("first NewBlockchain: %v", err)
	}

	var miner [20]byte
	miner[19] = 0xFF
	stCopy := bc.CurrentState().Copy()
	stCopy.ApplyCoinbase(miner, CoinbaseReward)
	hdr := BlockHeader{
		ParentHash: genesis.Hash,
		StateRoot:  stCopy.ComputeRoot(),
		Number:     1,
		Timestamp:  1000,
		Miner:      miner,
	}
	blk := &Block{Header: hdr}
	blk.Hash = HashHeader(&hdr)
	if err := bc.InsertBlock(blk); err != nil {
		t.Fatalf("InsertBlock: %v", err)
	}
	wantBalance := bc.CurrentState().GetBalance(miner)

	// Simulate restart: new Blockchain instance with the same store.
	bc2, err := NewBlockchain(store, genesis, NewState(), nopValidator{}, log)
	if err != nil {
		t.Fatalf("second NewBlockchain: %v", err)
	}
	gotBalance := bc2.CurrentState().GetBalance(miner)
	if gotBalance != wantBalance {
		t.Fatalf("after restart: miner balance = %d, want %d", gotBalance, wantBalance)
	}
}
