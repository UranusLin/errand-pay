package agent_test

import (
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
)

func hexOf(b []byte) string { return hex.EncodeToString(b) }
func b64Of(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// testKey returns a random valid key whose scalar starts with a zero nibble (so
// the leading-zero-stripped hex differs) and whose URL-safe base64 differs from
// the standard form.
func testKey(t *testing.T) (*ecdsa.PrivateKey, []byte) {
	t.Helper()
	for {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			t.Fatal(err)
		}
		raw[0] &= 0x0f
		if raw[0] == 0 {
			continue
		}
		if s := b64Of(raw); !strings.ContainsAny(s, "+/") {
			continue
		}
		key, err := crypto.ToECDSA(raw)
		if err != nil {
			continue
		}
		return key, raw
	}
}
