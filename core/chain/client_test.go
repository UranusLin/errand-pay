package chain_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/config"
)

func writeDeployments(t *testing.T, dep chain.Deployments) string {
	t.Helper()
	return chaintest.WriteDeployments(t, dep)
}

func cfgFor(rpc, path string, chainID uint64) config.Config {
	return config.Config{RPCURL: rpc, ChainID: chainID, DeploymentsPath: path}
}

func TestDial_OK_VaultOf(t *testing.T) {
	rpc, key := chaintest.StartAnvil(t)
	dep := chaintest.DeployAll(t, rpc, key)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	c, err := chain.Dial(ctx, cfgFor(rpc, writeDeployments(t, dep), 44005))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Eth.Close()

	owner := common.HexToAddress("0x1234")
	addr, deployed, err := c.VaultOf(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if deployed {
		t.Fatal("vault reported deployed before createVault")
	}
	if addr == (common.Address{}) {
		t.Fatal("counterfactual address is zero")
	}

	auth := chaintest.Auth(t, key)
	tx, err := c.Vaults.CreateVault(auth, owner)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bind.WaitMined(ctx, c.Eth, tx); err != nil {
		t.Fatal(err)
	}

	addr2, deployed, err := c.VaultOf(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	if !deployed || addr2 != addr {
		t.Fatalf("after createVault: deployed=%v addr=%s want %s", deployed, addr2, addr)
	}
	v, err := c.Vault(addr2)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := v.Owner(nil); err != nil || got != owner {
		t.Fatalf("vault owner = %s, %v; want %s", got, err, owner)
	}
}

func TestDial_WrongChainIDInFile(t *testing.T) {
	rpc, key := chaintest.StartAnvil(t)
	dep := chaintest.DeployAll(t, rpc, key)
	dep.ChainID = 1
	_, err := chain.Dial(context.Background(), cfgFor(rpc, writeDeployments(t, dep), 44005))
	if err == nil || !strings.Contains(err.Error(), "chain id") {
		t.Fatalf("want chain id error, got %v", err)
	}
}

func TestDial_WrongChainIDInConfig(t *testing.T) {
	rpc, key := chaintest.StartAnvil(t)
	dep := chaintest.DeployAll(t, rpc, key)
	_, err := chain.Dial(context.Background(), cfgFor(rpc, writeDeployments(t, dep), 1))
	if err == nil || !strings.Contains(err.Error(), "chain id") {
		t.Fatalf("want chain id error, got %v", err)
	}
}

func TestDial_NoCode(t *testing.T) {
	rpc, key := chaintest.StartAnvil(t)
	base := chaintest.DeployAll(t, rpc, key)
	ghost := common.HexToAddress("0xdeadbeef00000000000000000000000000000001")
	cases := map[string]func(*chain.Deployments){
		"token":          func(d *chain.Deployments) { d.Token = ghost },
		"paymentChannel": func(d *chain.Deployments) { d.PaymentChannel = ghost },
		"escrow":         func(d *chain.Deployments) { d.Escrow = ghost },
		"factory":        func(d *chain.Deployments) { d.Factory = ghost },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			dep := base
			mutate(&dep)
			_, err := chain.Dial(context.Background(), cfgFor(rpc, writeDeployments(t, dep), 44005))
			if err == nil || !strings.Contains(err.Error(), "no code") || !strings.Contains(err.Error(), name) {
				t.Fatalf("want 'no code' error naming %q, got %v", name, err)
			}
		})
	}
}

func TestDial_FactoryMismatch(t *testing.T) {
	rpc, key := chaintest.StartAnvil(t)
	dep := chaintest.DeployAll(t, rpc, key)
	// A different, real contract in the channel slot: has code, but the factory disagrees.
	other := chaintest.DeployAll(t, rpc, key)
	dep.PaymentChannel = other.PaymentChannel
	_, err := chain.Dial(context.Background(), cfgFor(rpc, writeDeployments(t, dep), 44005))
	if err == nil || !strings.Contains(err.Error(), "channel") {
		t.Fatalf("want factory channel mismatch error, got %v", err)
	}
}

func TestDial_BadDecimals(t *testing.T) {
	rpc, key := chaintest.StartAnvil(t)
	dep := chaintest.DeployAll(t, rpc, key)
	// The PaymentChannel contract has code but no decimals(): token checks must fail.
	dep.Token = dep.PaymentChannel
	_, err := chain.Dial(context.Background(), cfgFor(rpc, writeDeployments(t, dep), 44005))
	if err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("want token error, got %v", err)
	}
}
