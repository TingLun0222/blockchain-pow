package crypto

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"golang.org/x/crypto/sha3"
)

// ZeroHash is the all-zero hash sentinel.
var ZeroHash [32]byte

// SHA256Hash computes the SHA-256 digest of data.
func SHA256Hash(data []byte) [32]byte {
	return sha256.Sum256(data)
}

// Keccak256Hash computes the Keccak-256 (legacy Ethereum hash) of data.
func Keccak256Hash(data []byte) [32]byte {
	h := sha3.NewLegacyKeccak256()
	h.Write(data)
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// HashToHex encodes a 32-byte hash as a lowercase hex string.
func HashToHex(h [32]byte) string {
	return hex.EncodeToString(h[:])
}

// HexToHash decodes a hex string (with or without 0x prefix) to a [32]byte.
func HexToHash(s string) ([32]byte, error) {
	s = strings.TrimPrefix(s, "0x")
	b, err := hex.DecodeString(s)
	if err != nil {
		return [32]byte{}, fmt.Errorf("HexToHash: %w", err)
	}
	if len(b) > 32 {
		return [32]byte{}, fmt.Errorf("HexToHash: input too long (%d bytes, max 32)", len(b))
	}
	var h [32]byte
	copy(h[32-len(b):], b)
	return h, nil
}

// AddressToHex encodes a 20-byte address as a 0x-prefixed hex string.
func AddressToHex(a [20]byte) string {
	return "0x" + hex.EncodeToString(a[:])
}

// HexToAddress decodes a hex string (with or without 0x prefix) to a [20]byte.
func HexToAddress(s string) ([20]byte, error) {
	s = strings.TrimPrefix(s, "0x")
	b, err := hex.DecodeString(s)
	if err != nil {
		return [20]byte{}, fmt.Errorf("HexToAddress: %w", err)
	}
	var a [20]byte
	copy(a[20-len(b):], b)
	return a, nil
}
