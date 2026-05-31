package core

import (
	"fmt"
	"sync"

	"github.com/rs/zerolog"
	"github.com/bc-pow/eth-pow/merkle"
)

// Store is the persistence interface used by Blockchain. Implementations live
// in the storage package; this interface lives in core to break the import cycle.
type Store interface {
	GetBlock(hash [32]byte) (*Block, error)
	PutBlock(block *Block) error
	GetHeaderByNumber(number uint64) (*BlockHeader, error)
	PutHeader(number uint64, header *BlockHeader) error
	GetHead() ([32]byte, error)
	SetHead(hash [32]byte) error
	GetAccount(addr [20]byte) (*Account, error)
	PutAccount(addr [20]byte, acc Account) error
	GetAllAccounts() (map[[20]byte]Account, error)
	CommitBlock(block *Block, accounts map[[20]byte]Account) error
}

// PoWValidator checks whether a block header satisfies the difficulty target.
type PoWValidator interface {
	ValidatePoW(header *BlockHeader) bool
}

// Blockchain manages the canonical chain, state transitions, and persistence.
type Blockchain struct {
	mu    sync.RWMutex
	store Store
	state *State
	head  *Block
	log   zerolog.Logger
	pow   PoWValidator
}

// NewBlockchain initialises the chain from store. If no head exists it writes
// the provided genesis block.
func NewBlockchain(store Store, genesis *Block, genesisState *State, pow PoWValidator, log zerolog.Logger) (*Blockchain, error) {
	bc := &Blockchain{
		store: store,
		state: genesisState,
		log:   log,
		pow:   pow,
	}

	headHash, err := store.GetHead()
	if err != nil || headHash == [32]byte{} {
		// Fresh chain – write genesis atomically.
		if err := store.CommitBlock(genesis, genesisState.Snapshot()); err != nil {
			return nil, fmt.Errorf("commit genesis: %w", err)
		}
		bc.head = genesis
		log.Info().Uint64("number", genesis.Header.Number).Hex("hash", genesis.Hash[:]).Msg("genesis written")
		return bc, nil
	}

	// Reload existing head block.
	head, err := store.GetBlock(headHash)
	if err != nil {
		return nil, fmt.Errorf("get head block: %w", err)
	}
	bc.head = head

	// Rebuild in-memory state from persisted accounts.
	accounts, err := store.GetAllAccounts()
	if err != nil {
		return nil, fmt.Errorf("load accounts: %w", err)
	}
	for addr, acc := range accounts {
		bc.state.SetAccount(addr, acc)
	}

	log.Info().Uint64("number", head.Header.Number).Hex("hash", head.Hash[:]).
		Int("accounts", len(accounts)).Msg("chain loaded")
	return bc, nil
}

// Head returns the current best block.
func (bc *Blockchain) Head() *Block {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	return bc.head
}

// GetBlock fetches a block by hash.
func (bc *Blockchain) GetBlock(hash [32]byte) (*Block, error) {
	return bc.store.GetBlock(hash)
}

// GetHeaderByNumber fetches a header by block number.
func (bc *Blockchain) GetHeaderByNumber(number uint64) (*BlockHeader, error) {
	return bc.store.GetHeaderByNumber(number)
}

// InsertBlock validates and applies a new block to the chain.
func (bc *Blockchain) InsertBlock(block *Block) error {
	bc.mu.Lock()
	defer bc.mu.Unlock()

	// Basic structural checks.
	if err := bc.validateBlock(block); err != nil {
		return fmt.Errorf("validate block: %w", err)
	}

	// Apply transactions to a state copy, verify StateRoot.
	stCopy := bc.state.Copy()
	stCopy.ApplyCoinbase(block.Header.Miner, CoinbaseReward)
	for _, tx := range block.Transactions {
		if err := stCopy.ApplyTransaction(&tx); err != nil {
			return fmt.Errorf("apply tx %x: %w", tx.Hash[:4], err)
		}
	}
	computedStateRoot := stCopy.ComputeRoot()
	if computedStateRoot != block.Header.StateRoot {
		return fmt.Errorf("state root mismatch: got %x want %x",
			computedStateRoot[:4], block.Header.StateRoot[:4])
	}

	// Atomically persist block, header, head pointer, and updated accounts.
	if err := bc.store.CommitBlock(block, stCopy.Snapshot()); err != nil {
		return fmt.Errorf("commit block: %w", err)
	}

	bc.state = stCopy
	bc.head = block
	bc.log.Info().Uint64("number", block.Header.Number).
		Hex("hash", block.Hash[:4]).
		Int("txs", len(block.Transactions)).
		Msg("block inserted")
	return nil
}

func (bc *Blockchain) validateBlock(b *Block) error {
	head := bc.head
	if b.Header.Number != head.Header.Number+1 {
		return fmt.Errorf("block number %d does not follow %d", b.Header.Number, head.Header.Number)
	}
	if b.Header.ParentHash != head.Hash {
		return fmt.Errorf("parent hash mismatch")
	}
	if b.Hash != HashHeader(&b.Header) {
		return fmt.Errorf("block hash invalid")
	}
	if bc.pow != nil && !bc.pow.ValidatePoW(&b.Header) {
		return fmt.Errorf("PoW invalid")
	}
	// Verify TxRoot.
	txLeaves := make([][32]byte, len(b.Transactions))
	for i, tx := range b.Transactions {
		txLeaves[i] = tx.Hash
	}
	expectedTxRoot := merkle.BuildFromHashes(txLeaves).Root
	if expectedTxRoot != b.Header.TxRoot {
		return fmt.Errorf("tx root mismatch")
	}
	return nil
}

// State returns the current canonical state (read-only copy).
func (bc *Blockchain) State() *State {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	return bc.state.Copy()
}

// CurrentState returns a reference to the live state (caller must not mutate).
func (bc *Blockchain) CurrentState() *State {
	bc.mu.RLock()
	defer bc.mu.RUnlock()
	return bc.state
}
