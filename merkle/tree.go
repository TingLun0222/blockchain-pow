package merkle

import (
	ethcrypto "github.com/bc-pow/eth-pow/crypto"
)

// ProofElement is one node in a Merkle inclusion proof.
type ProofElement struct {
	Hash   [32]byte `json:"hash"`
	IsLeft bool     `json:"isLeft"` // true if this sibling is to the left
}

// Tree holds the root of a Merkle tree built from a set of leaves.
type Tree struct {
	Root [32]byte
}

// Build constructs a Merkle tree from raw data items and returns the tree.
func Build(data [][]byte) *Tree {
	if len(data) == 0 {
		return &Tree{Root: ethcrypto.ZeroHash}
	}
	leaves := make([][32]byte, len(data))
	for i, d := range data {
		leaves[i] = ethcrypto.SHA256Hash(d)
	}
	return &Tree{Root: buildLayer(leaves)}
}

// BuildFromHashes constructs a Merkle tree from pre-hashed leaves.
func BuildFromHashes(hashes [][32]byte) *Tree {
	if len(hashes) == 0 {
		return &Tree{Root: ethcrypto.ZeroHash}
	}
	return &Tree{Root: buildLayer(hashes)}
}

func buildLayer(layer [][32]byte) [32]byte {
	if len(layer) == 1 {
		return layer[0]
	}
	if len(layer)%2 != 0 {
		layer = append(layer, layer[len(layer)-1])
	}
	next := make([][32]byte, len(layer)/2)
	for i := 0; i < len(layer); i += 2 {
		next[i/2] = hashPair(layer[i], layer[i+1])
	}
	return buildLayer(next)
}

func hashPair(l, r [32]byte) [32]byte {
	buf := make([]byte, 64)
	copy(buf[:32], l[:])
	copy(buf[32:], r[:])
	return ethcrypto.SHA256Hash(buf)
}

// GenerateProof returns the Merkle root and an inclusion proof for the item
// at index within data.
func GenerateProof(data [][]byte, index int) ([32]byte, []ProofElement) {
	if len(data) == 0 || index < 0 || index >= len(data) {
		return ethcrypto.ZeroHash, nil
	}
	leaves := make([][32]byte, len(data))
	for i, d := range data {
		leaves[i] = ethcrypto.SHA256Hash(d)
	}
	return generateProof(leaves, index)
}

// GenerateProofFromHashes returns the Merkle root and inclusion proof for
// the pre-hashed leaf at index.
func GenerateProofFromHashes(hashes [][32]byte, index int) ([32]byte, []ProofElement) {
	if len(hashes) == 0 || index < 0 || index >= len(hashes) {
		return ethcrypto.ZeroHash, nil
	}
	return generateProof(hashes, index)
}

func generateProof(leaves [][32]byte, index int) ([32]byte, []ProofElement) {
	layer := make([][32]byte, len(leaves))
	copy(layer, leaves)

	var proof []ProofElement
	idx := index

	for len(layer) > 1 {
		if len(layer)%2 != 0 {
			layer = append(layer, layer[len(layer)-1])
		}
		if idx%2 == 0 {
			proof = append(proof, ProofElement{Hash: layer[idx+1], IsLeft: false})
		} else {
			proof = append(proof, ProofElement{Hash: layer[idx-1], IsLeft: true})
		}
		next := make([][32]byte, len(layer)/2)
		for i := 0; i < len(layer); i += 2 {
			next[i/2] = hashPair(layer[i], layer[i+1])
		}
		idx /= 2
		layer = next
	}
	return layer[0], proof
}

// VerifyProof checks whether leaf with the given proof resolves to root.
func VerifyProof(root, leaf [32]byte, proof []ProofElement) bool {
	cur := leaf
	for _, elem := range proof {
		if elem.IsLeft {
			cur = hashPair(elem.Hash, cur)
		} else {
			cur = hashPair(cur, elem.Hash)
		}
	}
	return cur == root
}
