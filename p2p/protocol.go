package p2p

import (
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/bc-pow/eth-pow/core"
	"github.com/bc-pow/eth-pow/merkle"
)

// Message type constants.
const (
	MsgNewBlock       = "new_block"
	MsgNewTx          = "new_tx"
	MsgGetHeaders     = "get_headers"
	MsgHeaders        = "headers"
	MsgGetBlockBodies = "get_block_bodies"
	MsgBlockBodies    = "block_bodies"
	MsgGetProof       = "get_proof"
	MsgProof          = "proof"
	MsgGetPeers       = "get_peers"
	MsgPeers          = "peers"
	MsgPing           = "ping"
	MsgPong           = "pong"
)

// Envelope is the top-level wire message.
type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// --- Payload DTOs (hex-encoded byte arrays for clean JSON) ---

// HashHex is a [32]byte serialised as a hex string.
type HashHex [32]byte

func (h HashHex) MarshalJSON() ([]byte, error) {
	return json.Marshal(hex.EncodeToString(h[:]))
}
func (h *HashHex) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return err
	}
	if len(b) != 32 {
		return fmt.Errorf("HashHex: expected 32 bytes, got %d", len(b))
	}
	copy(h[:], b)
	return nil
}

// AddrHex is a [20]byte serialised as a hex string.
type AddrHex [20]byte

func (a AddrHex) MarshalJSON() ([]byte, error) {
	return json.Marshal(hex.EncodeToString(a[:]))
}
func (a *AddrHex) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return err
	}
	if len(b) != 20 {
		return fmt.Errorf("AddrHex: expected 20 bytes, got %d", len(b))
	}
	copy(a[:], b)
	return nil
}

// HeaderDTO is the wire representation of a BlockHeader.
type HeaderDTO struct {
	ParentHash HashHex `json:"parentHash"`
	StateRoot  HashHex `json:"stateRoot"`
	TxRoot     HashHex `json:"txRoot"`
	Difficulty uint64  `json:"difficulty"`
	Number     uint64  `json:"number"`
	Timestamp  int64   `json:"timestamp"`
	Nonce      uint64  `json:"nonce"`
	Miner      AddrHex `json:"miner"`
}

// TxDTO is the wire representation of a Transaction.
type TxDTO struct {
	From         AddrHex `json:"from"`
	To           AddrHex `json:"to"`
	Value        uint64  `json:"value"`
	Nonce        uint64  `json:"nonce"`
	Data         []byte  `json:"data"`
	SenderPubKey []byte  `json:"senderPubKey"`
	Signature    []byte  `json:"signature"`
	Hash         HashHex `json:"hash"`
}

// BlockDTO is the wire representation of a Block.
type BlockDTO struct {
	Header       HeaderDTO `json:"header"`
	Transactions []TxDTO   `json:"transactions"`
	Hash         HashHex   `json:"hash"`
}

// GetHeadersMsg requests a range of headers.
type GetHeadersMsg struct {
	From  uint64 `json:"from"`
	Count uint64 `json:"count"`
}

// GetBlockBodiesMsg requests block bodies by hash.
type GetBlockBodiesMsg struct {
	Hashes []HashHex `json:"hashes"`
}

// GetProofMsg requests a Merkle proof for an address at a specific block.
type GetProofMsg struct {
	BlockHash HashHex `json:"blockHash"`
	Address   AddrHex `json:"address"`
}

// ProofMsg carries the response to a GetProofMsg.
type ProofMsg struct {
	Address   AddrHex              `json:"address"`
	Balance   uint64               `json:"balance"`
	Nonce     uint64               `json:"nonce"`
	StateRoot HashHex              `json:"stateRoot"`
	Proof     []merkle.ProofElement `json:"proof"`
}

// PeersMsg carries a list of peer addresses.
type PeersMsg struct {
	Addrs []string `json:"addrs"`
}

// --- Conversion helpers ---

func HeaderToDTO(h *core.BlockHeader) HeaderDTO {
	return HeaderDTO{
		ParentHash: HashHex(h.ParentHash),
		StateRoot:  HashHex(h.StateRoot),
		TxRoot:     HashHex(h.TxRoot),
		Difficulty: h.Difficulty,
		Number:     h.Number,
		Timestamp:  h.Timestamp,
		Nonce:      h.Nonce,
		Miner:      AddrHex(h.Miner),
	}
}

func DTOToHeader(d HeaderDTO) core.BlockHeader {
	return core.BlockHeader{
		ParentHash: [32]byte(d.ParentHash),
		StateRoot:  [32]byte(d.StateRoot),
		TxRoot:     [32]byte(d.TxRoot),
		Difficulty: d.Difficulty,
		Number:     d.Number,
		Timestamp:  d.Timestamp,
		Nonce:      d.Nonce,
		Miner:      [20]byte(d.Miner),
	}
}

func TxToDTO(tx *core.Transaction) TxDTO {
	return TxDTO{
		From:         AddrHex(tx.From),
		To:           AddrHex(tx.To),
		Value:        tx.Value,
		Nonce:        tx.Nonce,
		Data:         tx.Data,
		SenderPubKey: tx.SenderPubKey,
		Signature:    tx.Signature,
		Hash:         HashHex(tx.Hash),
	}
}

func DTOToTx(d TxDTO) core.Transaction {
	return core.Transaction{
		From:         [20]byte(d.From),
		To:           [20]byte(d.To),
		Value:        d.Value,
		Nonce:        d.Nonce,
		Data:         d.Data,
		SenderPubKey: d.SenderPubKey,
		Signature:    d.Signature,
		Hash:         [32]byte(d.Hash),
	}
}

func BlockToDTO(b *core.Block) BlockDTO {
	txs := make([]TxDTO, len(b.Transactions))
	for i := range b.Transactions {
		txs[i] = TxToDTO(&b.Transactions[i])
	}
	return BlockDTO{
		Header:       HeaderToDTO(&b.Header),
		Transactions: txs,
		Hash:         HashHex(b.Hash),
	}
}

func DTOToBlock(d BlockDTO) core.Block {
	txs := make([]core.Transaction, len(d.Transactions))
	for i, td := range d.Transactions {
		txs[i] = DTOToTx(td)
	}
	return core.Block{
		Header:       DTOToHeader(d.Header),
		Transactions: txs,
		Hash:         [32]byte(d.Hash),
	}
}
