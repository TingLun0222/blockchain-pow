package mempool

import (
	"testing"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/core"
	ethcrypto "github.com/bc-pow/eth-pow/crypto"
)

func makeTestTx(nonce uint64) *core.Transaction {
	pub, priv, _ := ethcrypto.GenerateKey()
	from := ethcrypto.PubKeyToAddress(pub)
	var to [20]byte
	to[0] = 2
	tx := core.NewTransaction(from, to, 100, nonce, nil)
	tx.Sign(priv)
	return tx
}

func TestAddAndPick(t *testing.T) {
	mp := New(zerolog.Nop())

	for i := uint64(0); i < 5; i++ {
		if err := mp.Add(makeTestTx(i)); err != nil {
			t.Fatalf("Add(%d): %v", i, err)
		}
	}
	if mp.Len() != 5 {
		t.Fatalf("expected 5 txs, got %d", mp.Len())
	}

	picked := mp.Pick(3)
	if len(picked) != 3 {
		t.Fatalf("expected 3 picked, got %d", len(picked))
	}
	if mp.Len() != 2 {
		t.Fatalf("expected 2 remaining, got %d", mp.Len())
	}
}

func TestAddDuplicate(t *testing.T) {
	mp := New(zerolog.Nop())
	tx := makeTestTx(0)
	mp.Add(tx)
	mp.Add(tx) // should be idempotent
	if mp.Len() != 1 {
		t.Fatalf("duplicate add should be ignored")
	}
}

func TestRemove(t *testing.T) {
	mp := New(zerolog.Nop())
	tx := makeTestTx(7)
	mp.Add(tx)
	mp.Remove(tx.Hash)
	if mp.Len() != 0 {
		t.Fatal("tx should be removed")
	}
}

func TestPickMore(t *testing.T) {
	mp := New(zerolog.Nop())
	tx := makeTestTx(0)
	mp.Add(tx)
	picked := mp.Pick(100)
	if len(picked) != 1 {
		t.Fatalf("expected 1, got %d", len(picked))
	}
}
