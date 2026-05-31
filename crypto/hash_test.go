package crypto

import (
	"testing"
)

func TestSHA256Hash(t *testing.T) {
	data := []byte("hello world")
	h := SHA256Hash(data)
	if h == ZeroHash {
		t.Fatal("expected non-zero hash")
	}
	if h != SHA256Hash(data) {
		t.Fatal("hash must be deterministic")
	}
}

func TestKeccak256Hash(t *testing.T) {
	data := []byte("hello world")
	h := Keccak256Hash(data)
	if h == ZeroHash {
		t.Fatal("expected non-zero hash")
	}
	if h == SHA256Hash(data) {
		t.Fatal("Keccak256 and SHA256 should differ")
	}
}

func TestHashHexRoundTrip(t *testing.T) {
	data := []byte("roundtrip test")
	h := SHA256Hash(data)
	hex := HashToHex(h)
	h2, err := HexToHash(hex)
	if err != nil {
		t.Fatalf("HexToHash: %v", err)
	}
	if h != h2 {
		t.Fatalf("round-trip mismatch: got %x, want %x", h2, h)
	}
}

func TestAddressHexRoundTrip(t *testing.T) {
	var addr [20]byte
	for i := range addr {
		addr[i] = byte(i)
	}
	hex := AddressToHex(addr)
	addr2, err := HexToAddress(hex)
	if err != nil {
		t.Fatalf("HexToAddress: %v", err)
	}
	if addr != addr2 {
		t.Fatalf("round-trip mismatch: got %x, want %x", addr2, addr)
	}
}

func TestGenerateKeyAndSign(t *testing.T) {
	pub, priv, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	msg := []byte("test message")
	sig := Sign(priv, msg)
	if !Verify(pub, msg, sig) {
		t.Fatal("signature verification failed")
	}
	if Verify(pub, []byte("other"), sig) {
		t.Fatal("verification should fail for wrong message")
	}
}

func TestHexToHashTooLong(t *testing.T) {
	// 33 bytes encoded as hex = 66 chars — must be rejected.
	tooLong := "aa" + "0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := HexToHash(tooLong); err == nil {
		t.Fatal("expected error for input longer than 32 bytes")
	}
}

func TestPubKeyToAddress(t *testing.T) {
	pub, _, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	addr := PubKeyToAddress(pub)
	var zero [20]byte
	if addr == zero {
		t.Fatal("expected non-zero address")
	}
}
