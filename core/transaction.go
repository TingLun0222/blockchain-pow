package core

import (
	"bytes"
	"encoding/binary"
	"fmt"

	ethcrypto "github.com/bc-pow/eth-pow/crypto"
)

// Transaction represents a value transfer between two accounts.
type Transaction struct {
	From         [20]byte `json:"from"`
	To           [20]byte `json:"to"`
	Value        uint64   `json:"value"`
	Nonce        uint64   `json:"nonce"`
	Data         []byte   `json:"data"`
	SenderPubKey []byte   `json:"senderPubKey"` // ed25519 public key of the sender
	Signature    []byte   `json:"signature"`
	Hash         [32]byte `json:"hash"`
}

// txSignBytes returns the canonical bytes that should be signed and hashed.
func txSignBytes(tx *Transaction) []byte {
	var buf bytes.Buffer
	buf.Write(tx.From[:])
	buf.Write(tx.To[:])
	binary.Write(&buf, binary.BigEndian, tx.Value) //nolint:errcheck
	binary.Write(&buf, binary.BigEndian, tx.Nonce) //nolint:errcheck
	buf.Write(tx.Data)
	return buf.Bytes()
}

// HashTransaction returns SHA256 of the transaction's signing bytes.
func HashTransaction(tx *Transaction) [32]byte {
	return ethcrypto.SHA256Hash(txSignBytes(tx))
}

// NewTransaction creates a transaction and fills its Hash. Caller must still
// sign and attach the Signature field if sending to the network.
func NewTransaction(from, to [20]byte, value, nonce uint64, data []byte) *Transaction {
	tx := &Transaction{
		From:  from,
		To:    to,
		Value: value,
		Nonce: nonce,
		Data:  data,
	}
	tx.Hash = HashTransaction(tx)
	return tx
}

// Sign attaches an ed25519 signature and stores the sender's public key.
func (tx *Transaction) Sign(priv ethcrypto.PrivateKey) {
	pub := priv.Public().(ethcrypto.PublicKey)
	tx.SenderPubKey = []byte(pub)
	tx.Signature = ethcrypto.Sign(priv, txSignBytes(tx))
}

// VerifySender checks that SenderPubKey matches From address and signature is valid.
func (tx *Transaction) VerifySender() error {
	if len(tx.SenderPubKey) == 0 {
		return fmt.Errorf("missing sender public key")
	}
	pub := ethcrypto.PublicKey(tx.SenderPubKey)
	if ethcrypto.PubKeyToAddress(pub) != tx.From {
		return fmt.Errorf("public key does not match From address")
	}
	if len(tx.Signature) == 0 {
		return fmt.Errorf("missing signature")
	}
	if !ethcrypto.Verify(pub, txSignBytes(tx), tx.Signature) {
		return fmt.Errorf("invalid signature")
	}
	return nil
}

// TxBytes returns a deterministic byte encoding of the full transaction for
// use as a Merkle leaf.
func TxBytes(tx *Transaction) []byte {
	var buf bytes.Buffer
	buf.Write(tx.Hash[:])
	buf.Write(tx.From[:])
	buf.Write(tx.To[:])
	binary.Write(&buf, binary.BigEndian, tx.Value) //nolint:errcheck
	binary.Write(&buf, binary.BigEndian, tx.Nonce) //nolint:errcheck
	buf.Write(tx.Data)
	buf.Write(tx.SenderPubKey)
	buf.Write(tx.Signature)
	return buf.Bytes()
}
