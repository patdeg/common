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

// AES-256-GCM known answer: McGrew & Viega, "The Galois/Counter Mode of
// Operation", test case 14 (zero key, zero IV, 16 zero bytes, no AAD).
func TestSealKnownAnswer(t *testing.T) {
	key := make([]byte, 32)
	nonce := make([]byte, NonceSize)
	blob, err := SealWithRand(bytes.NewReader(nonce), key, make([]byte, 16), nil)
	if err != nil {
		t.Fatal(err)
	}
	want := mustHex(t, "01"+"000000000000000000000000"+
		"cea7403d4d606b6e074ec5d3baf39d18"+"d0d1c8a799996bf0265b98b5d48ab919")
	if !bytes.Equal(blob, want) {
		t.Fatalf("got %x", blob)
	}
}

func TestKeySizes(t *testing.T) {
	for _, n := range []int{16, 24, 32} {
		key := bytes.Repeat([]byte{3}, n)
		blob, err := Seal(key, []byte("v"), nil)
		if err != nil {
			t.Fatalf("%d: %v", n, err)
		}
		if pt, err := Open(key, blob, nil); err != nil || string(pt) != "v" {
			t.Fatalf("%d: %q %v", n, pt, err)
		}
	}
	for _, n := range []int{0, 15, 31, 33, 64} {
		key := make([]byte, n)
		if _, err := Seal(key, []byte("v"), nil); !errors.Is(err, ErrKeySize) {
			t.Fatalf("seal %d: %v", n, err)
		}
		blob := make([]byte, Overhead+1)
		blob[0] = Version
		if _, err := Open(key, blob, nil); !errors.Is(err, ErrKeySize) {
			t.Fatalf("open %d: %v", n, err)
		}
	}
}

func TestOpenDetectsTampering(t *testing.T) {
	key := bytes.Repeat([]byte{5}, 32)
	blob, err := Seal(key, []byte("secret value"), []byte("t|1|f"))
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(blob); i++ {
		bad := append([]byte{}, blob...)
		bad[i] ^= 0x01
		if _, err := Open(key, bad, []byte("t|1|f")); !errors.Is(err, ErrIntegrity) {
			t.Fatalf("byte %d flipped: %v", i, err)
		}
	}
	other := bytes.Repeat([]byte{6}, 32)
	if _, err := Open(other, blob, []byte("t|1|f")); !errors.Is(err, ErrIntegrity) {
		t.Fatalf("wrong key: %v", err)
	}
}

func TestSealUsesFreshNonces(t *testing.T) {
	key := bytes.Repeat([]byte{8}, 32)
	seen := map[string]bool{}
	for i := 0; i < 256; i++ {
		blob, err := Seal(key, []byte("same"), nil)
		if err != nil {
			t.Fatal(err)
		}
		n := string(blob[1 : 1+NonceSize])
		if seen[n] {
			t.Fatal("nonce reused")
		}
		seen[n] = true
	}
}

func TestDeriveKey(t *testing.T) {
	if _, err := DeriveKey(nil, "x"); err == nil {
		t.Fatal("empty master key accepted")
	}
	master := bytes.Repeat([]byte{1}, 32)
	a, err := DeriveKey(master, "app/one")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := DeriveKey(master, "app/two")
	if len(a) != KeySize || bytes.Equal(a, b) {
		t.Fatalf("subkeys not distinct: %x %x", a, b)
	}
}

// FuzzOpen checks that Open never panics and never accepts a blob that
// was not produced under the key and AAD.
func FuzzOpen(f *testing.F) {
	key := bytes.Repeat([]byte{7}, 32)
	// Deterministic, so every fuzz worker process builds the same blob.
	good, _ := SealWithRand(bytes.NewReader(make([]byte, NonceSize)), key, []byte("hello"), []byte("aad"))
	f.Add(good, []byte("aad"))
	f.Add([]byte{}, []byte(nil))
	f.Add([]byte{Version}, []byte("x"))
	f.Add(make([]byte, Overhead), []byte(nil))
	f.Fuzz(func(t *testing.T, blob, aad []byte) {
		pt, err := Open(key, blob, aad)
		if err == nil && !(bytes.Equal(blob, good) && bytes.Equal(aad, []byte("aad")) && string(pt) == "hello") {
			t.Fatalf("forged blob accepted: %x", blob)
		}
	})
}
