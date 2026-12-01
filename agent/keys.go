// Package agent stores agent tasks and holds the custody of their session keys.
//
// A session key is a throwaway ECDSA key generated per task. The on-chain vault
// accepts its signatures only within that task's budget and rules, but a leaked
// key still lets an attacker spend the task's remaining budget at allowlisted
// merchants. Keys are therefore generated server-side, stored only encrypted
// (AES-256-GCM, bound to the task id) and wiped when the task ends.
//
// The primary control is that callers never put a key object or key bytes into
// a step payload, result or failure text. Redact is defence in depth, not a
// licence to pass secrets around.
package agent

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"
)

const (
	keyVersion = 0x01
	masterLen  = 32
	nonceLen   = 12
	scalarLen  = 32
)

var errOpen = errors.New("cannot open session key")

// KeyVault encrypts and decrypts session keys under a master secret.
//
// Stored blob layout: version byte (0x01) || 12-byte random nonce ||
// ciphertext+tag. The additional authenticated data is the 16 raw bytes of the
// task uuid, so a blob copied to another task's row does not open.
type KeyVault struct {
	aead cipher.AEAD
}

// NewKeyVault builds a vault from a standard-base64 encoded 32-byte secret. The
// returned error never contains the secret.
func NewKeyVault(secretB64 string) (*KeyVault, error) {
	raw, err := base64.StdEncoding.DecodeString(secretB64)
	if err != nil || len(raw) != masterLen {
		return nil, fmt.Errorf("agent key secret must be standard base64 of exactly %d bytes", masterLen)
	}
	defer zero(raw)
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, errors.New("agent key secret rejected")
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.New("agent key secret rejected")
	}
	return &KeyVault{aead: aead}, nil
}

// Generate creates a fresh secp256k1 session key for the task and returns its
// address with the encrypted private scalar.
func (k *KeyVault) Generate(task uuid.UUID) (addr common.Address, enc []byte, err error) {
	key, err := crypto.GenerateKey()
	if err != nil {
		return common.Address{}, nil, errors.New("cannot generate session key")
	}
	addr = crypto.PubkeyToAddress(key.PublicKey)
	scalar := crypto.FromECDSA(key) // 32 bytes, left-padded
	// Best effort only: Go cannot guarantee that no copy of the key remains in
	// memory (the GC may have moved it, and the big.Int inside the ecdsa key is not erasable).
	defer zero(scalar)
	enc, err = k.seal(task, scalar)
	if err != nil {
		return common.Address{}, nil, err
	}
	return addr, enc, nil
}

func (k *KeyVault) seal(task uuid.UUID, plain []byte) ([]byte, error) {
	nonce := make([]byte, nonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return nil, errors.New("cannot generate session key")
	}
	out := make([]byte, 0, 1+nonceLen+len(plain)+k.aead.Overhead())
	out = append(out, keyVersion)
	out = append(out, nonce...)
	return k.aead.Seal(out, nonce, plain, task[:]), nil
}

// Open decrypts a stored session key. The caller owns the returned key and
// should drop it as soon as it is done. Errors are deliberately generic.
func (k *KeyVault) Open(task uuid.UUID, enc []byte) (*ecdsa.PrivateKey, error) {
	if len(enc) < 1+nonceLen+k.aead.Overhead() || enc[0] != keyVersion {
		return nil, errOpen
	}
	nonce := enc[1 : 1+nonceLen]
	plain, err := k.aead.Open(nil, nonce, enc[1+nonceLen:], task[:])
	if err != nil {
		return nil, errOpen
	}
	defer zero(plain) // best effort, see Generate
	if len(plain) != scalarLen {
		return nil, errOpen
	}
	key, err := crypto.ToECDSA(plain)
	if err != nil {
		return nil, errOpen
	}
	return key, nil
}

func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
