package core

import (
	"time"

	ethcrypto "github.com/bc-pow/eth-pow/crypto"
	"github.com/bc-pow/eth-pow/merkle"
)

// CoinbaseReward is the block reward credited to the miner (5 × 10^9 = "5 ETH").
const CoinbaseReward uint64 = 5_000_000_000

// GenesisAlloc maps addresses to their initial balance.
type GenesisAlloc map[[20]byte]uint64

// DefaultGenesisAlloc provides two funded test accounts.
func DefaultGenesisAlloc() GenesisAlloc {
	var a1, a2 [20]byte
	a1[19] = 0x01
	a2[19] = 0x02
	return GenesisAlloc{
		a1: 1_000_000_000_000,
		a2: 1_000_000_000_000,
	}
}

// NewGenesisBlock creates block #0 with the given allocations and difficulty.
// It also returns the initial State so the caller can persist it.
func NewGenesisBlock(alloc GenesisAlloc, difficulty uint64) (*Block, *State) {
	state := NewState()
	for addr, bal := range alloc {
		state.SetAccount(addr, Account{Balance: bal})
	}

	stateRoot := state.ComputeRoot()
	txRoot := merkle.BuildFromHashes(nil).Root

	hdr := BlockHeader{
		ParentHash: ethcrypto.ZeroHash,
		StateRoot:  stateRoot,
		TxRoot:     txRoot,
		Difficulty: difficulty,
		Number:     0,
		Timestamp:  time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Unix(),
		Nonce:      0,
		Miner:      [20]byte{},
	}
	blk := &Block{
		Header:       hdr,
		Transactions: nil,
	}
	blk.Hash = HashHeader(&blk.Header)
	return blk, state
}
