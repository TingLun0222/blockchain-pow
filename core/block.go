package core

import (
	"bytes"
	"encoding/binary"

	ethcrypto "github.com/bc-pow/eth-pow/crypto"
)

// BlockHeader contains all consensus-critical metadata for a block.
type BlockHeader struct {
	ParentHash [32]byte `json:"parentHash"`
	StateRoot  [32]byte `json:"stateRoot"`
	TxRoot     [32]byte `json:"txRoot"`
	Difficulty uint64   `json:"difficulty"`
	Number     uint64   `json:"number"`
	Timestamp  int64    `json:"timestamp"`
	Nonce      uint64   `json:"nonce"`
	Miner      [20]byte `json:"miner"`
}

// Block is a full block containing header and transactions.
type Block struct {
	Header       BlockHeader   `json:"header"`
	Transactions []Transaction `json:"transactions"`
	Hash         [32]byte      `json:"hash"`
}

// HeaderBytesForMining returns deterministic bytes covering all header fields
// except Nonce. Used for PoW candidate hashing.
func HeaderBytesForMining(h *BlockHeader) []byte {
	var buf bytes.Buffer
	buf.Write(h.ParentHash[:])
	buf.Write(h.StateRoot[:])
	buf.Write(h.TxRoot[:])
	binary.Write(&buf, binary.BigEndian, h.Difficulty) //nolint:errcheck
	binary.Write(&buf, binary.BigEndian, h.Number)     //nolint:errcheck
	binary.Write(&buf, binary.BigEndian, h.Timestamp)  //nolint:errcheck
	buf.Write(h.Miner[:])
	return buf.Bytes()
}

// headerBytes returns the full deterministic serialization including Nonce.
func headerBytes(h *BlockHeader) []byte {
	base := HeaderBytesForMining(h)
	nonce := make([]byte, 8)
	binary.BigEndian.PutUint64(nonce, h.Nonce)
	return append(base, nonce...)
}

// HashHeader computes SHA256(full header bytes).
func HashHeader(h *BlockHeader) [32]byte {
	return ethcrypto.SHA256Hash(headerBytes(h))
}

