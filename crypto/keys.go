package crypto

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
)

// PrivateKey is an ed25519 private key.
type PrivateKey = ed25519.PrivateKey

// PublicKey is an ed25519 public key.
type PublicKey = ed25519.PublicKey

// GenerateKey generates a new ed25519 key pair, returning (public, private, error).
func GenerateKey() (PublicKey, PrivateKey, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate key: %w", err)
	}
	return pub, priv, nil
}

// PubKeyToAddress derives a 20-byte address from a public key.
// Uses last 20 bytes of Keccak256(pubkey), matching Ethereum's convention.
func PubKeyToAddress(pub PublicKey) [20]byte {
	h := Keccak256Hash(pub)
	var addr [20]byte
	copy(addr[:], h[12:])
	return addr
}

// Sign signs data with the given private key.
func Sign(priv PrivateKey, data []byte) []byte {
	return ed25519.Sign(priv, data)
}

// Verify verifies a signature against a public key and data.
func Verify(pub PublicKey, data, sig []byte) bool {
	return ed25519.Verify(pub, data, sig)
}

// PrivKeyToAddress derives the address from a private key.
func PrivKeyToAddress(priv PrivateKey) [20]byte {
	pub := priv.Public().(PublicKey)
	return PubKeyToAddress(pub)
}
