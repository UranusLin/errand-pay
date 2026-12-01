// Package chaintest is test support for packages that need a local EVM chain:
// it starts anvil on chain id 44005, deploys the Errand contracts with the
// generated bindings and writes deployments files. Not for production use.
package chaintest

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/chain/bindings/testbind"
)

// ChainID is the chain id anvil is started with (QDay Aevum testnet).
const ChainID = 44005

// DisputeWindow is the escrow dispute window used by DeployAll, in seconds.
const DisputeWindow = 86400

// anvilKeyHex is anvil's well-known, publicly documented dev account #0 key.
// It holds no real funds anywhere and is not a secret.
const anvilKeyHex = "ac0974bec39a17e36ba4a6b4d238ff944bacb478cbed5efcae784d7bf4f2ff80"

// AnvilKey returns anvil's pre-funded dev account #0 key.
func AnvilKey() *ecdsa.PrivateKey {
	k, err := crypto.HexToECDSA(anvilKeyHex)
	if err != nil {
		panic(err)
	}
	return k
}

// StartAnvil starts `anvil --chain-id 44005` on a free port and returns its
// RPC URL and a funded key. The process is killed when the test ends. The test
// is skipped when anvil is not on PATH.
func StartAnvil(t testing.TB) (rpcURL string, funded *ecdsa.PrivateKey) {
	t.Helper()
	return startAnvil(t, 15*time.Second), AnvilKey()
}

// StartAnvilFork starts anvil forking forkURL at forkBlock (0 = latest) with
// chain id 44005 and returns its RPC URL. State is fetched lazily from forkURL;
// nothing is ever written to it. Skips when anvil is not on PATH.
func StartAnvilFork(t testing.TB, forkURL string, forkBlock uint64) (rpcURL string) {
	t.Helper()
	args := []string{"--fork-url", forkURL, "--no-rate-limit"}
	if forkBlock > 0 {
		args = append(args, "--fork-block-number", fmt.Sprint(forkBlock))
	}
	return startAnvil(t, 90*time.Second, args...)
}

func startAnvil(t testing.TB, ready time.Duration, extra ...string) (rpcURL string) {
	t.Helper()
	bin, err := exec.LookPath("anvil")
	if err != nil {
		t.Skip("anvil not found on PATH (install Foundry: https://getfoundry.sh); skipping chain integration test")
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	var out bytes.Buffer
	args := append([]string{"--chain-id", fmt.Sprint(ChainID), "--port", fmt.Sprint(port), "--host", "127.0.0.1", "--silent"}, extra...)
	cmd := exec.Command(bin, args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatalf("start anvil: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	rpcURL = fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(ready)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		c, err := ethclient.DialContext(ctx, rpcURL)
		if err == nil {
			_, err = c.ChainID(ctx)
			c.Close()
		}
		cancel()
		if err == nil {
			return rpcURL
		}
		if time.Now().After(deadline) {
			t.Fatalf("anvil did not become ready: %v\n%s", err, out.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// Auth returns transact options signing with key for ChainID. Each call
// returns fresh options (nonce management is left to the node).
func Auth(t testing.TB, key *ecdsa.PrivateKey) *bind.TransactOpts {
	t.Helper()
	auth, err := bind.NewKeyedTransactorWithChainID(key, big.NewInt(ChainID))
	if err != nil {
		t.Fatal(err)
	}
	return auth
}

// DeployAll deploys MockTUSD8 (minter = deployer), PaymentChannel, Escrow
// (arbiter = deployer, DisputeWindow) and AgentVaultFactory (default rules:
// 1000 tUSD8 daily limit, 100 auto-approve threshold, not paused) and returns
// the resulting Deployments. Every call deploys a fresh set.
func DeployAll(t testing.TB, rpcURL string, key *ecdsa.PrivateKey) chain.Deployments {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	eth, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		t.Fatal(err)
	}
	defer eth.Close()
	deployer := crypto.PubkeyToAddress(key.PublicKey)
	auth := Auth(t, key)
	auth.Context = ctx

	// deploy fails the test on a send error, then waits until the contract is mined.
	deploy := func(what string, addr common.Address, tx *types.Transaction, err error) common.Address {
		t.Helper()
		if err != nil {
			t.Fatalf("deploy %s: %v", what, err)
		}
		if _, err := bind.WaitDeployed(ctx, eth, tx); err != nil {
			t.Fatalf("deploy %s: %v", what, err)
		}
		return addr
	}

	a, tx, _, err := testbind.DeployMockTUSD8(auth, eth, deployer)
	token := deploy("MockTUSD8", a, tx, err)
	a, tx, _, err = bindings.DeployPaymentChannel(auth, eth)
	channel := deploy("PaymentChannel", a, tx, err)
	a, tx, _, err = bindings.DeployEscrow(auth, eth, token, DisputeWindow, deployer)
	escrow := deploy("Escrow", a, tx, err)
	rules := bindings.AgentVaultFactoryRules{
		DailyLimit:           big.NewInt(1_000_000_000),
		AutoApproveThreshold: big.NewInt(100_000_000),
	}
	a, tx, _, err = bindings.DeployAgentVaultFactory(auth, eth, token, channel, escrow, rules)
	factory := deploy("AgentVaultFactory", a, tx, err)

	bn, err := eth.BlockNumber(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return chain.Deployments{
		ChainID:        ChainID,
		Token:          token,
		PaymentChannel: channel,
		Escrow:         escrow,
		Factory:        factory,
		StartBlock:     bn,
		DisputeWindow:  DisputeWindow,
		Arbiter:        deployer,
		Deployer:       deployer,
	}
}

// WriteDeployments writes dep as a deployments JSON file (same keys as
// contracts/script/Deploy.s.sol) in a temp dir and returns its path.
func WriteDeployments(t testing.TB, dep chain.Deployments) string {
	t.Helper()
	raw, err := json.MarshalIndent(map[string]any{
		"chainId":        dep.ChainID,
		"token":          dep.Token,
		"paymentChannel": dep.PaymentChannel,
		"escrow":         dep.Escrow,
		"factory":        dep.Factory,
		"startBlock":     dep.StartBlock,
		"disputeWindow":  dep.DisputeWindow,
		"arbiter":        dep.Arbiter,
		"deployer":       dep.Deployer,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "deployments.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
