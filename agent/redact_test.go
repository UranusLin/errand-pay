package agent_test

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math/big"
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

func TestRedact_rules(t *testing.T) {
	_, raw := testKey(t)
	h := hex.EncodeToString(raw)
	dec := new(big.Int).SetBytes(raw)
	nums := func(b []byte) []any {
		out := make([]any, len(b))
		for i, x := range b {
			out[i] = int(x)
		}
		return out
	}
	other := make([]any, 32)
	for i := range other {
		other[i] = i + 1
	}
	type tc struct {
		name string
		in   any
		want string // exact JSON of the redacted value
	}
	cases := []tc{
		{"decimal string", map[string]any{"a": dec.String()}, `{"a":"[redacted]"}`},
		{"decimal number", map[string]any{"a": dec}, `{"a":"[redacted]"}`},
		{"stripped hex", map[string]any{"a": "0x" + strings.TrimLeft(h, "0")}, `{"a":"[redacted]"}`},
		{"byte array", map[string]any{"a": nums(raw)}, `{"a":"[redacted]"}`},
		{"byte array with padding", map[string]any{"a": append(append([]any{1, 2}, nums(raw)...), 3)}, `{"a":"[redacted]"}`},
		{"unrelated 32 numbers", map[string]any{"a": other}, ""},
		{"unrelated big number", map[string]any{"a": new(big.Int).Lsh(big.NewInt(1), 200)}, ""},
		{"map key", map[string]any{h: 1, "ok": 2}, `{"[redacted]":"[redacted]","ok":2}`},
		{"literal api key", map[string]any{"msg": "using sk-ant-0123456789abcdef now"}, `{"msg":"[redacted]"}`},
		{"curve object", map[string]any{"k": map[string]any{"Curve": map[string]any{}, "X": 1, "Y": 2, "D": 3}}, `{"k":"[redacted key]"}`},
		{"D X Y object", map[string]any{"k": map[string]any{"d": 3, "X": 1, "y": 2, "z": 9}}, `{"k":{"X":1,"y":2,"z":9}}`},
		{"D without X Y kept", map[string]any{"d": 3, "distance": 4}, `{"d":3,"distance":4}`},
		{"names", map[string]any{
			"X-Api-Key": 1, "Set-Cookie": 1, "Bearer": 1, "sessionKey": 1, "session_key": 1, "sessionKeyEnc": 1, "SEED": 1,
			"seed phrase": 1, "passphrase": 1, "privKey": 1, "Authorization": 1,
			"seedling": 1, "signature": 2, "merchantSig": 3, "sessionAddress": 4, "sessionKeyAddress": 5, "session_key_addr": 6,
		}, `{"merchantSig":3,"seedling":1,"sessionAddress":4,"sessionKeyAddress":5,"session_key_addr":6,"signature":2}`},
	}
	secret := []byte("sk-ant-0123456789abcdef")
	for _, c := range cases {
		got, _ := json.Marshal(agent.Redact(c.in, raw, secret))
		want := c.want
		if want == "" {
			w, _ := json.Marshal(c.in)
			want = string(w)
		}
		if string(got) != want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, want)
		}
	}
}

func TestRedact_keyShapeWithoutSecrets(t *testing.T) {
	key, raw := testKey(t)
	got, _ := json.Marshal(agent.Redact(map[string]any{"k": key}))
	if strings.Contains(string(got), "Curve") || strings.Contains(string(got), new(big.Int).SetBytes(raw).String()) {
		t.Fatalf("key leaked: %s", got)
	}
}

func TestRedactString(t *testing.T) {
	_, raw := testKey(t)
	if got := agent.RedactString("failed with "+hex.EncodeToString(raw), raw); got != "[redacted]" {
		t.Fatal(got)
	}
	if got := agent.RedactString("plain \x00error"); got != "plain error" {
		t.Fatal(got)
	}
	if got := agent.RedactString(strings.Repeat("x", 600)); len(got) != 500+len("…[truncated]") {
		t.Fatal(len(got))
	}
}
