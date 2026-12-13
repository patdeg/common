package sealbox

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"
)

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// RFC 5869, test case 3 (SHA-256, empty salt and info), truncated to 32 bytes.
func TestDeriveKeyRFC5869Case3(t *testing.T) {
	ikm := bytes.Repeat([]byte{0x0b}, 22)
	got, err := DeriveKey(ikm, "")
	if err != nil {
		t.Fatal(err)
	}
	want := mustHex(t, "8da4e775a563c18f715f802a063c5a31b8a11f5c5ee1879ec3454e5f3c738d2d")
	if !bytes.Equal(got, want) {
		t.Fatalf("got %x", got)
	}
}

func TestSealOpenRoundTrip(t *testing.T) {
	key := bytes.Repeat([]byte{7}, 32)
	blob, err := Seal(key, []byte("hello"), []byte("aad"))
	if err != nil {
		t.Fatal(err)
	}
	if blob[0] != Version || len(blob) != Overhead+5 {
		t.Fatalf("bad layout %x", blob)
	}
	pt, err := Open(key, blob, []byte("aad"))
	if err != nil || string(pt) != "hello" {
		t.Fatalf("open: %q %v", pt, err)
	}
	if _, err := Open(key, blob, []byte("other")); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("wrong aad: %v", err)
	}
	bad := append([]byte{}, blob...)
	bad[0] = 2
	if _, err := Open(key, bad, []byte("aad")); !errors.Is(err, ErrFormat) {
		t.Fatalf("version: %v", err)
	}
	if _, err := Open(key, blob[:Overhead-1], []byte("aad")); !errors.Is(err, ErrFormat) {
		t.Fatalf("short: %v", err)
	}
}

func TestSealWithRandIsDeterministic(t *testing.T) {
	key := bytes.Repeat([]byte{1}, 32)
	nonce := bytes.Repeat([]byte{9}, NonceSize)
	a, _ := SealWithRand(bytes.NewReader(nonce), key, []byte("x"), nil)
	b, _ := SealWithRand(bytes.NewReader(nonce), key, []byte("x"), nil)
	if !bytes.Equal(a, b) || !bytes.Equal(a[1:13], nonce) {
		t.Fatal("not deterministic")
	}
	if _, err := SealWithRand(bytes.NewReader(nil), key, []byte("x"), nil); err == nil {
		t.Fatal("short nonce source accepted")
	}
}

func TestHMACHex(t *testing.T) {
	// RFC 4231 test case 2
	got := HMACHex([]byte("Jefe"), "what do ya want for nothing?")
	if got != "5bdcc146bf60754e6a042426089575c75a003f089d2739839dec58b964ec3843" {
		t.Fatal(got)
	}
}
