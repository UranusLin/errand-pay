package agent_test

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/UranusLin/errand-pay/agent"
)

func TestRedact_fieldNames(t *testing.T) {
	in := map[string]any{
		"privateKey": "a", "private_key": "b", "SESSIONKEYENC": "c", "apiKey": "d", "api_key": "e",
		"Authorization": "Bearer x", "mnemonic": "m", "seedPhrase": "s", "dbPassword": "p", "clientSecret": "z",
		"keep":      "yes",
		"signature": "0xabc", "merchantSig": "0xdef", "amount": 5.0,
		"nested": map[string]any{"password": "x", "ok": []any{map[string]any{"Seed": 1, "n": 2.0}}},
	}
	gotJSON, _ := json.Marshal(agent.Redact(in))
	var got any
	_ = json.Unmarshal(gotJSON, &got)
	want := map[string]any{
		"keep": "yes", "signature": "0xabc", "merchantSig": "0xdef", "amount": 5.0,
		"nested": map[string]any{"ok": []any{map[string]any{"n": 2.0}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v\nwant %#v", got, want)
	}
}

func TestRedact_secretForms(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789ABCDEF")
	h := hex.EncodeToString(secret)
	forms := []string{
		h, "0x" + h, strings.ToUpper(h), "0X" + strings.ToUpper(h),
		base64.StdEncoding.EncodeToString(secret), base64.URLEncoding.EncodeToString(secret),
		base64.RawStdEncoding.EncodeToString(secret),
		"my key is " + h + " ok", "key=0x" + strings.ToUpper(h) + ";",
		"x" + base64.StdEncoding.EncodeToString(secret) + "y",
	}
	for _, f := range forms {
		in := map[string]any{"a": []any{map[string]any{"b": f}}, "c": f}
		out, _ := json.Marshal(agent.Redact(in, secret))
		if strings.Contains(string(out), h) || strings.Contains(strings.ToLower(string(out)), strings.ToLower(h)) ||
			strings.Contains(string(out), base64.StdEncoding.EncodeToString(secret)) {
			t.Errorf("form %q leaked: %s", f, out)
		}
		if !strings.Contains(string(out), "[redacted]") {
			t.Errorf("form %q not replaced: %s", f, out)
		}
	}
}

func TestRedact_structsAndUnrelatedStrings(t *testing.T) {
	type payload struct {
		Tool       string `json:"tool"`
		PrivateKey string `json:"privateKey"`
		Sig        string `json:"signature"`
		Note       string `json:"note"`
	}
	secret := make([]byte, 32)
	secret[0] = 7
	out := agent.Redact(payload{"pay", "k", "0x" + strings.Repeat("ab", 65), "hello"}, secret).(map[string]any)
	if _, ok := out["privateKey"]; ok {
		t.Fatal("privateKey kept")
	}
	if out["signature"] != "0x"+strings.Repeat("ab", 65) || out["note"] != "hello" || out["tool"] != "pay" {
		t.Fatalf("%v", out)
	}
}

func TestRedact_nilAndScalars(t *testing.T) {
	if agent.Redact(nil) != nil {
		t.Fatal("nil")
	}
	if agent.Redact("plain") != "plain" {
		t.Fatal("string")
	}
	if got := agent.Redact(make(chan int)); got == nil {
		t.Fatal("unserializable payload must not pass through or vanish")
	}
}
