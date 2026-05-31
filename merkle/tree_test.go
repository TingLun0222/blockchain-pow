package merkle

import (
	"testing"

	ethcrypto "github.com/bc-pow/eth-pow/crypto"
)

func TestBuildEmpty(t *testing.T) {
	tree := Build(nil)
	if tree.Root != ethcrypto.ZeroHash {
		t.Fatal("empty tree root must be zero hash")
	}
}

func TestBuildSingle(t *testing.T) {
	data := [][]byte{[]byte("only")}
	tree := Build(data)
	if tree.Root == ethcrypto.ZeroHash {
		t.Fatal("single-leaf root must not be zero")
	}
}

func TestBuildAndVerifyProof(t *testing.T) {
	data := [][]byte{
		[]byte("tx0"),
		[]byte("tx1"),
		[]byte("tx2"),
		[]byte("tx3"),
	}
	for i := range data {
		root, proof := GenerateProof(data, i)
		leaf := ethcrypto.SHA256Hash(data[i])
		if !VerifyProof(root, leaf, proof) {
			t.Fatalf("proof verification failed for index %d", i)
		}
		var badLeaf [32]byte
		if VerifyProof(root, badLeaf, proof) {
			t.Fatalf("proof should fail for wrong leaf at index %d", i)
		}
	}
}

func TestBuildOddLeaves(t *testing.T) {
	data := [][]byte{
		[]byte("a"),
		[]byte("b"),
		[]byte("c"),
	}
	root, proof := GenerateProof(data, 2)
	leaf := ethcrypto.SHA256Hash(data[2])
	if !VerifyProof(root, leaf, proof) {
		t.Fatal("odd-leaf proof verification failed")
	}
}

func TestConsistency(t *testing.T) {
	data := [][]byte{[]byte("x"), []byte("y")}
	tree := Build(data)
	root2, _ := GenerateProof(data, 0)
	if tree.Root != root2 {
		t.Fatal("Build and GenerateProof must produce the same root")
	}
}
