// Package sealbox derives subkeys from one master key and seals small
// values with AES-GCM in a self-describing, versioned blob.
//
// Blob layout (version 1):
//
//	0x01 || nonce (12 bytes) || AES-GCM ciphertext || tag (16 bytes)
//
// The additional authenticated data (AAD) is not stored: the caller
// rebuilds it from where the blob lives (for example "table|row id|field"),
// so a blob copied to another row fails to open.
//
// Subkeys come from HKDF-SHA256 with an empty salt and a caller-chosen
// info string, 32 bytes long. The info strings are wire constants of the
// application that uses this package: once data is sealed under a key
// derived with a given info string, that string can never change.
//
// The format is byte-compatible with the Python "cryptography" package:
// AESGCM(key).encrypt(nonce, plaintext, aad) prefixed with the version
// byte and the nonce, and HKDF(SHA256, length=32, salt=b"", info=...).
//
// Nonces are 96 random bits from crypto/rand. Keep the number of values
// sealed under one key well below 2^32 (the NIST SP 800-38D bound for
// random nonces); derive a fresh subkey per tenant or per purpose to stay
// far from it.
package sealbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

const (
	// Version is the first byte of every blob this package writes.
	Version byte = 0x01
	// NonceSize is the AES-GCM nonce length.
	NonceSize = 12
	// Overhead is the size a blob adds to its plaintext.
	Overhead = 1 + NonceSize + 16
	// KeySize is the length of every derived key.
	KeySize = 32
)

var (
	// ErrFormat means the blob is too short or has an unknown version.
	ErrFormat = errors.New("sealbox: bad blob format")
	// ErrIntegrity means the key, the AAD or the blob is wrong.
	ErrIntegrity = errors.New("sealbox: integrity check failed")
	// ErrKeySize means a key is not 16, 24 or 32 bytes long.
	ErrKeySize = errors.New("sealbox: key must be 16, 24 or 32 bytes")
)

// DeriveKey returns HKDF-SHA256(master, salt = empty, info, 32 bytes).
// The master key should hold at least 32 bytes of entropy; an empty
// master key is an error.
func DeriveKey(master []byte, info string) ([]byte, error) {
	if len(master) == 0 {
		return nil, errors.New("sealbox: empty master key")
	}
	return hkdf.Key(sha256.New, master, nil, info, KeySize)
}

// Seal encrypts plaintext under key (16, 24 or 32 bytes) with a fresh
// random nonce and binds aad to the result. aad may be nil.
func Seal(key, plaintext, aad []byte) ([]byte, error) {
	return SealWithRand(rand.Reader, key, plaintext, aad)
}

// SealWithRand is Seal with the nonce read from r. Use it only to build
// reproducible test vectors: reusing a nonce under the same key breaks
// AES-GCM.
func SealWithRand(r io.Reader, key, plaintext, aad []byte) ([]byte, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 1+NonceSize, Overhead+len(plaintext))
	out[0] = Version
	if _, err := io.ReadFull(r, out[1:1+NonceSize]); err != nil {
		return nil, fmt.Errorf("sealbox: nonce: %w", err)
	}
	return aead.Seal(out, out[1:1+NonceSize], plaintext, aad), nil
}

// Open checks and decrypts a blob made by Seal. It returns ErrFormat for
// a truncated or unknown blob, ErrKeySize for a bad key and ErrIntegrity
// when the key, the AAD or the blob does not match.
func Open(key, blob, aad []byte) ([]byte, error) {
	if len(blob) < Overhead || blob[0] != Version {
		return nil, ErrFormat
	}
	aead, err := newAEAD(key)
	if err != nil {
		return nil, err
	}
	pt, err := aead.Open(nil, blob[1:1+NonceSize], blob[1+NonceSize:], aad)
	if err != nil {
		return nil, ErrIntegrity
	}
	return pt, nil
}

// HMACHex returns the lowercase hex HMAC-SHA256 of msg under key, the
// usual way to index a secret value (an email address, an account name)
// without storing it.
func HMACHex(key []byte, msg string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}

func newAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != 16 && len(key) != 24 && len(key) != 32 {
		return nil, ErrKeySize
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
