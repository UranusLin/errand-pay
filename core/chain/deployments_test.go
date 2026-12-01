package chain_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/core/chain"
)

func TestLoadDeployments(t *testing.T) {
	dep, err := chain.LoadDeployments("testdata/deployments.json")
	if err != nil {
		t.Fatal(err)
	}
	want := chain.Deployments{
		ChainID:        44005,
		Token:          common.HexToAddress("0x71"),
		PaymentChannel: common.HexToAddress("0xC4"),
		Escrow:         common.HexToAddress("0xE5"),
		Factory:        common.HexToAddress("0xFA"),
		StartBlock:     1234,
		DisputeWindow:  86400,
		Arbiter:        common.HexToAddress("0xA4"),
		Deployer:       common.HexToAddress("0xD1"),
	}
	if dep != want {
		t.Fatalf("got %+v, want %+v", dep, want)
	}
}

func TestLoadDeployments_MissingKey(t *testing.T) {
	for _, key := range []string{
		"chainId", "token", "paymentChannel", "escrow", "factory", "startBlock", "disputeWindow",
	} {
		t.Run(key, func(t *testing.T) {
			raw, err := os.ReadFile("testdata/deployments.json")
			if err != nil {
				t.Fatal(err)
			}
			var kept []string
			for _, line := range strings.Split(string(raw), "\n") {
				if !strings.Contains(line, `"`+key+`"`) {
					kept = append(kept, line)
				}
			}
			// Keep the JSON valid: the dropped key is never the last line, and no key
			// needs a trailing-comma fix except "token" (last property).
			body := strings.Join(kept, "\n")
			body = strings.Replace(body, ",\n}", "\n}", 1)
			path := filepath.Join(t.TempDir(), "d.json")
			if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			_, err = chain.LoadDeployments(path)
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("want error naming %q, got %v", key, err)
			}
		})
	}
}

func TestLoadDeployments_Errors(t *testing.T) {
	if _, err := chain.LoadDeployments(filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("want error for missing file")
	}
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := chain.LoadDeployments(path); err == nil {
		t.Fatal("want error for malformed JSON")
	}
}
