package agent_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
)

func newVault(t *testing.T) *agent.KeyVault {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	v, err := agent.NewKeyVault(base64.StdEncoding.EncodeToString(raw))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestKeyVault_roundTrip(t *testing.T) {
	v := newVault(t)
	task := uuid.New()
	addr, enc, err := v.Generate(task)
	if err != nil {
		t.Fatal(err)
	}
	key, err := v.Open(task, enc)
	if err != nil {
		t.Fatal(err)
	}
	if got := crypto.PubkeyToAddress(key.PublicKey); got != addr {
		t.Fatalf("address %s != %s", got, addr)
	}
	if bytes.Contains(enc, crypto.FromECDSA(key)) {
		t.Fatal("ciphertext contains the plaintext key")
	}
}

func TestKeyVault_blobLayoutAndNonceFreshness(t *testing.T) {
	v := newVault(t)
	task := uuid.New()
	_, a, _ := v.Generate(task)
	_, b, _ := v.Generate(task)
	// version(1) + nonce(12) + 32-byte key + 16-byte tag
	if len(a) != 1+12+32+16 || a[0] != 0x01 {
		t.Fatalf("layout: len=%d version=%#x", len(a), a[0])
	}
	if bytes.Equal(a[1:13], b[1:13]) {
		t.Fatal("nonce reused across Generate calls")
	}
}

func TestKeyVault_wrongTaskOrTamperFails(t *testing.T) {
	v := newVault(t)
	task := uuid.New()
	_, enc, _ := v.Generate(task)

	if _, err := v.Open(uuid.New(), enc); err == nil {
		t.Fatal("opened under another task id")
	}
	for i := range enc {
		bad := bytes.Clone(enc)
		bad[i] ^= 0x01
		if _, err := v.Open(task, bad); err == nil {
			t.Fatalf("tampered byte %d accepted", i)
		}
	}
	if _, err := v.Open(task, enc[:20]); err == nil {
		t.Fatal("truncated blob accepted")
	}
	if _, err := v.Open(task, nil); err == nil {
		t.Fatal("nil blob accepted")
	}
	other := newVault(t)
	if _, err := other.Open(task, enc); err == nil {
		t.Fatal("opened under another master secret")
	}
}

func TestKeyVault_errorsAreGeneric(t *testing.T) {
	v := newVault(t)
	task := uuid.New()
	_, enc, _ := v.Generate(task)
	_, err := v.Open(uuid.New(), enc)
	if err == nil || err.Error() != "cannot open session key" {
		t.Fatalf("err = %v", err)
	}
}

func TestKeyVault_rejectsShortSecret(t *testing.T) {
	secret := base64.StdEncoding.EncodeToString(make([]byte, 16))
	cases := []string{
		secret, "", "!!!notbase64", base64.StdEncoding.EncodeToString(make([]byte, 33)),
		base64.RawStdEncoding.EncodeToString(make([]byte, 32)),
	}
	for _, c := range cases {
		_, err := agent.NewKeyVault(c)
		if err == nil {
			t.Errorf("accepted %q", c)
			continue
		}
		if c != "" && strings.Contains(err.Error(), c) {
			t.Errorf("error echoes the secret: %v", err)
		}
	}
}
