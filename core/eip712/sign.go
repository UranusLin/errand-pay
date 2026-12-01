package eip712

import (
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// Signature errors returned by Recover.
var (
	ErrSigLength = errors.New("signature must be 65 bytes")
	ErrSigV      = errors.New("signature v must be 27 or 28")
	ErrSigHighS  = errors.New("signature s is in the upper half of the curve order")
)

var halfOrder = new(big.Int).Rsh(crypto.S256().Params().N, 1)

// Sign signs digest and returns the 65-byte r||s||v signature with v in {27,28} and low-s.
func Sign(digest common.Hash, key *ecdsa.PrivateKey) ([]byte, error) {
	sig, err := crypto.Sign(digest[:], key) // v in {0,1}; go-ethereum emits canonical low-s
	if err != nil {
		return nil, fmt.Errorf("sign: %w", err)
	}
	sig[64] += 27
	return sig, nil
}

// Recover returns the signer of digest. It rejects any length other than 65, v outside {27,28}
// (so 0/1 and 29+ are errors) and high-s signatures. EIP-2098 compact signatures are not accepted.
func Recover(digest common.Hash, sig []byte) (common.Address, error) {
	if len(sig) != 65 {
		return common.Address{}, fmt.Errorf("%w: got %d", ErrSigLength, len(sig))
	}
	if sig[64] != 27 && sig[64] != 28 {
		return common.Address{}, fmt.Errorf("%w: got %d", ErrSigV, sig[64])
	}
	if new(big.Int).SetBytes(sig[32:64]).Cmp(halfOrder) > 0 {
		return common.Address{}, ErrSigHighS
	}
	raw := append([]byte(nil), sig...)
	raw[64] -= 27
	pub, err := crypto.SigToPub(digest[:], raw)
	if err != nil {
		return common.Address{}, fmt.Errorf("recover: %w", err)
	}
	return crypto.PubkeyToAddress(*pub), nil
}
