package chain_test

import (
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/core/chain"
)

func selector(sig string) []byte { return crypto.Keccak256([]byte(sig))[:4] }

func word(b []byte) []byte { return common.LeftPadBytes(b, 32) }

func TestDecodeRevert(t *testing.T) {
	// Error("x"): selector, offset 0x20, length 1, "x" right-padded.
	errorX := append(selector("Error(string)"), word([]byte{0x20})...)
	errorX = append(errorX, word([]byte{1})...)
	errorX = append(errorX, common.RightPadBytes([]byte("x"), 32)...)

	panic11 := append(selector("Panic(uint256)"), word([]byte{0x11})...)

	token := common.HexToAddress("0x71")
	safeERC20 := append(selector("SafeERC20FailedOperation(address)"), word(token.Bytes())...)

	tests := []struct {
		name     string
		data     []byte
		wantName string
		wantArgs []any
	}{
		{"NotAllowedPayee", selector("NotAllowedPayee()"), "NotAllowedPayee", nil},
		{"TaskIsClosed", selector("TaskIsClosed()"), "TaskIsClosed", nil},
		{"factory error", selector("TokenMismatch()"), "TokenMismatch", nil},
		{"Error(string)", errorX, "Error", []any{"x"}},
		{"Panic(uint256)", panic11, "Panic", []any{big.NewInt(0x11)}},
		{"inherited OZ error with args", safeERC20, "SafeERC20FailedOperation", []any{token}},
		{"random 3 bytes", []byte{0xde, 0xad, 0xbe}, "", nil},
		{"unknown selector", []byte{0xde, 0xad, 0xbe, 0xef}, "", nil},
		{"known selector truncated args", append(selector("Panic(uint256)"), 0x01), "", nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := chain.DecodeRevert(tc.data)
			if got == nil {
				t.Fatal("DecodeRevert returned nil")
			}
			if got.Name != tc.wantName {
				t.Fatalf("Name = %q, want %q", got.Name, tc.wantName)
			}
			if string(got.Raw) != string(tc.data) {
				t.Fatalf("Raw = %x, want %x", got.Raw, tc.data)
			}
			if len(got.Args) != len(tc.wantArgs) {
				t.Fatalf("Args = %v, want %v", got.Args, tc.wantArgs)
			}
			for i := range tc.wantArgs {
				switch w := tc.wantArgs[i].(type) {
				case *big.Int:
					if g, ok := got.Args[i].(*big.Int); !ok || g.Cmp(w) != 0 {
						t.Fatalf("Args[%d] = %v, want %v", i, got.Args[i], w)
					}
				default:
					if got.Args[i] != w {
						t.Fatalf("Args[%d] = %v, want %v", i, got.Args[i], w)
					}
				}
			}
		})
	}
}

func TestDecodeRevert_EmptyInput(t *testing.T) {
	for _, in := range [][]byte{nil, {}} {
		got := chain.DecodeRevert(in)
		if got == nil || got.Name != "" || len(got.Raw) != 0 {
			t.Fatalf("DecodeRevert(%v) = %+v, want non-nil with empty Name", in, got)
		}
	}
}

func TestRevertError_Error(t *testing.T) {
	if s := chain.DecodeRevert(selector("NotOwner()")).Error(); s == "" {
		t.Fatal("empty message")
	}
	if s := chain.DecodeRevert([]byte{1, 2}).Error(); s == "" {
		t.Fatal("empty message for unknown revert")
	}
}

func TestRegisterErrors(t *testing.T) {
	parsed, err := abi.JSON(strings.NewReader(`[{"type":"error","name":"Boom","inputs":[]}]`))
	if err != nil {
		t.Fatal(err)
	}
	boom := parsed.Errors["Boom"]
	data := boom.ID[:4]
	if got := chain.DecodeRevert(data).Name; got != "" {
		t.Fatalf("before registration Name = %q, want empty", got)
	}
	chain.RegisterErrors(&parsed)
	if got := chain.DecodeRevert(data).Name; got != "Boom" {
		t.Fatalf("after registration Name = %q, want Boom", got)
	}
}
