package consensus

import (
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/core"
	ethcrypto "github.com/bc-pow/eth-pow/crypto"
)

func TestMeetsTarget(t *testing.T) {
	var hash [32]byte // all zeros – satisfies any difficulty
	for diff := uint64(0); diff <= 64; diff++ {
		if !MeetsTarget(hash, diff) {
			t.Fatalf("all-zero hash should meet difficulty %d", diff)
		}
	}

	// A hash with first byte 0x01 fails difficulty >= 2.
	hash[0] = 0x01
	if !MeetsTarget(hash, 1) {
		t.Fatal("first nibble 0 should meet difficulty 1")
	}
	if MeetsTarget(hash, 2) {
		t.Fatal("0x01.. should not meet difficulty 2 (second nibble is 1)")
	}
}

func TestMine(t *testing.T) {
	eng := New(zerolog.Nop())
	hdr := core.BlockHeader{
		ParentHash: ethcrypto.ZeroHash,
		Difficulty: 2, // fast – just 2 leading hex zeros
		Number:     1,
		Timestamp:  time.Now().Unix(),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	result, err := eng.Mine(ctx, hdr)
	if err != nil {
		t.Fatalf("Mine: %v", err)
	}
	if !eng.ValidatePoW(&result) {
		t.Fatal("mined block fails PoW validation")
	}
}

func TestMineCancelled(t *testing.T) {
	eng := New(zerolog.Nop())
	hdr := core.BlockHeader{
		Difficulty: 99, // impossible in time
		Number:     1,
		Timestamp:  time.Now().Unix(),
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := eng.Mine(ctx, hdr)
	if err == nil {
		t.Fatal("expected context cancellation error")
	}
}
