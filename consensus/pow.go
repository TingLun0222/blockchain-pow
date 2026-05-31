package consensus

import (
	"context"
	"encoding/binary"
	"encoding/hex"

	"github.com/rs/zerolog"

	"github.com/bc-pow/eth-pow/core"
	ethcrypto "github.com/bc-pow/eth-pow/crypto"
)

// Engine implements SHA-256 PoW mining and validation.
// Difficulty N means the block hash must start with N leading zero hex chars.
type Engine struct {
	log zerolog.Logger
}

// New returns a new PoW Engine.
func New(log zerolog.Logger) *Engine {
	return &Engine{log: log}
}

// ValidatePoW returns true when the header's hash satisfies its difficulty target.
func (e *Engine) ValidatePoW(h *core.BlockHeader) bool {
	return MeetsTarget(core.HashHeader(h), h.Difficulty)
}

// MeetsTarget checks that hash has at least difficulty leading zero hex characters.
func MeetsTarget(hash [32]byte, difficulty uint64) bool {
	s := hex.EncodeToString(hash[:])
	for i := uint64(0); i < difficulty && int(i) < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}

// Mine searches for a nonce that makes the header meet its difficulty target.
// It returns a copy of the header with Nonce set, or ctx.Err() if cancelled.
func (e *Engine) Mine(ctx context.Context, hdr core.BlockHeader) (core.BlockHeader, error) {
	base := core.HeaderBytesForMining(&hdr)

	// Pre-allocate the full candidate buffer so we only write the nonce each iteration.
	candidate := make([]byte, len(base)+8)
	copy(candidate, base)

	for nonce := uint64(0); ; nonce++ {
		select {
		case <-ctx.Done():
			return core.BlockHeader{}, ctx.Err()
		default:
		}

		binary.BigEndian.PutUint64(candidate[len(base):], nonce)
		hash := ethcrypto.SHA256Hash(candidate)

		if MeetsTarget(hash, hdr.Difficulty) {
			hdr.Nonce = nonce
			e.log.Debug().
				Uint64("nonce", nonce).
				Uint64("diff", hdr.Difficulty).
				Str("hash", hex.EncodeToString(hash[:4])).
				Msg("block mined")
			return hdr, nil
		}
	}
}
