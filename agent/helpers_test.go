package agent_test

import (
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/hex"

	"github.com/ethereum/go-ethereum/crypto"
)

func hexOf(b []byte) string                      { return hex.EncodeToString(b) }
func b64Of(b []byte) string                      { return base64.StdEncoding.EncodeToString(b) }
func cryptoFromECDSA(k *ecdsa.PrivateKey) []byte { return crypto.FromECDSA(k) }
