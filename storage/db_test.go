package storage

import (
	"os"
	"testing"
	"time"

	"github.com/bc-pow/eth-pow/core"
	ethcrypto "github.com/bc-pow/eth-pow/crypto"
)

func openTestDB(t *testing.T) (*DB, func()) {
	t.Helper()
	dir, err := os.MkdirTemp("", "eth-pow-test-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	db, err := Open(dir)
	if err != nil {
		os.RemoveAll(dir)
		t.Fatalf("Open: %v", err)
	}
	return db, func() {
		db.Close()
		os.RemoveAll(dir)
	}
}

func TestPutGetBlock(t *testing.T) {
	db, cleanup := openTestDB(t)
	defer cleanup()

	hdr := core.BlockHeader{
		ParentHash: ethcrypto.ZeroHash,
		Number:     0,
		Timestamp:  time.Now().Unix(),
		Difficulty: 4,
	}
	blk := &core.Block{Header: hdr}
	blk.Hash = core.HashHeader(&hdr)

	if err := db.PutBlock(blk); err != nil {
		t.Fatalf("PutBlock: %v", err)
	}
	got, err := db.GetBlock(blk.Hash)
	if err != nil {
		t.Fatalf("GetBlock: %v", err)
	}
	if got.Hash != blk.Hash {
		t.Fatalf("hash mismatch: got %x want %x", got.Hash, blk.Hash)
	}
}

func TestHeadRoundTrip(t *testing.T) {
	db, cleanup := openTestDB(t)
	defer cleanup()

	var h [32]byte
	h[0] = 0xAB
	if err := db.SetHead(h); err != nil {
		t.Fatalf("SetHead: %v", err)
	}
	got, err := db.GetHead()
	if err != nil {
		t.Fatalf("GetHead: %v", err)
	}
	if got != h {
		t.Fatalf("head mismatch: got %x want %x", got, h)
	}
}

func TestAccountRoundTrip(t *testing.T) {
	db, cleanup := openTestDB(t)
	defer cleanup()

	var addr [20]byte
	addr[0] = 0x42
	acc := core.Account{Balance: 999, Nonce: 3}

	if err := db.PutAccount(addr, acc); err != nil {
		t.Fatalf("PutAccount: %v", err)
	}
	got, err := db.GetAccount(addr)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	if *got != acc {
		t.Fatalf("account mismatch: got %+v want %+v", *got, acc)
	}
}

func TestMissingAccount(t *testing.T) {
	db, cleanup := openTestDB(t)
	defer cleanup()

	var addr [20]byte
	addr[0] = 0xFF
	acc, err := db.GetAccount(addr)
	if err != nil {
		t.Fatalf("GetAccount missing: %v", err)
	}
	if acc.Balance != 0 || acc.Nonce != 0 {
		t.Fatal("missing account should be zero")
	}
}
