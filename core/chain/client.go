package chain

import (
	"context"
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"

	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/eip712"
)

const tokenDecimals = 6

// Client bundles an RPC connection, the deployments and typed contract handles.
type Client struct {
	Eth     *ethclient.Client
	Dep     Deployments
	Vaults  *bindings.AgentVaultFactory
	Escrow  *bindings.Escrow
	Channel *bindings.PaymentChannel
	Token   *bindings.IERC20Metadata
}

// Dial connects to cfg.RPCURL, loads cfg.DeploymentsPath and verifies that the
// chain matches: eth_chainId == cfg.ChainID == deployments.chainId; code exists
// at token, paymentChannel, escrow and factory; token.decimals() == 6; the
// token's DOMAIN_SEPARATOR equals the tUSD8 EIP-712 domain; and the factory's
// token/channel/escrow getters match the deployments file. The returned error
// names whatever failed. The connection is closed on failure.
func Dial(ctx context.Context, cfg config.Config) (*Client, error) {
	dep, err := LoadDeployments(cfg.DeploymentsPath)
	if err != nil {
		return nil, err
	}
	eth, err := ethclient.DialContext(ctx, cfg.RPCURL)
	if err != nil {
		return nil, fmt.Errorf("dial rpc: %w", err)
	}
	c, err := newClient(ctx, eth, cfg.ChainID, dep)
	if err != nil {
		eth.Close()
		return nil, err
	}
	return c, nil
}

func newClient(ctx context.Context, eth *ethclient.Client, wantChainID uint64, dep Deployments) (*Client, error) {
	id, err := eth.ChainID(ctx)
	if err != nil {
		return nil, fmt.Errorf("eth_chainId: %w", err)
	}
	if !id.IsUint64() || id.Uint64() != wantChainID || dep.ChainID != wantChainID {
		return nil, fmt.Errorf("chain id mismatch: rpc=%s config=%d deployments=%d", id, wantChainID, dep.ChainID)
	}

	for _, a := range []struct {
		name string
		addr common.Address
	}{
		{"token", dep.Token},
		{"paymentChannel", dep.PaymentChannel},
		{"escrow", dep.Escrow},
		{"factory", dep.Factory},
	} {
		code, err := eth.CodeAt(ctx, a.addr, nil)
		if err != nil {
			return nil, fmt.Errorf("eth_getCode %s %s: %w", a.name, a.addr, err)
		}
		if len(code) == 0 {
			return nil, fmt.Errorf("no code at %s %s", a.name, a.addr)
		}
	}

	c := &Client{Eth: eth, Dep: dep}
	if c.Vaults, err = bindings.NewAgentVaultFactory(dep.Factory, eth); err != nil {
		return nil, err
	}
	if c.Escrow, err = bindings.NewEscrow(dep.Escrow, eth); err != nil {
		return nil, err
	}
	if c.Channel, err = bindings.NewPaymentChannel(dep.PaymentChannel, eth); err != nil {
		return nil, err
	}
	if c.Token, err = bindings.NewIERC20Metadata(dep.Token, eth); err != nil {
		return nil, err
	}

	opts := &bind.CallOpts{Context: ctx}
	dec, err := c.Token.Decimals(opts)
	if err != nil {
		return nil, fmt.Errorf("token decimals(): %w", err)
	}
	if dec != tokenDecimals {
		return nil, fmt.Errorf("token decimals = %d, want %d", dec, tokenDecimals)
	}
	sep, err := c.Token.DOMAINSEPARATOR(opts)
	if err != nil {
		return nil, fmt.Errorf("token DOMAIN_SEPARATOR(): %w", err)
	}
	if want := eip712.TokenDomain(wantChainID, dep.Token).Separator(); common.Hash(sep) != want {
		return nil, fmt.Errorf("token DOMAIN_SEPARATOR %s != expected tUSD8 domain separator %s", common.Hash(sep), want)
	}

	var errs []error
	check := func(name string, got common.Address, err error, want common.Address) {
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("factory %s(): %w", name, err))
		case got != want:
			errs = append(errs, fmt.Errorf("factory %s = %s, deployments say %s", name, got, want))
		}
	}
	tok, err := c.Vaults.Token(opts)
	check("token", tok, err, dep.Token)
	ch, err := c.Vaults.Channel(opts)
	check("channel", ch, err, dep.PaymentChannel)
	esc, err := c.Vaults.Escrow(opts)
	check("escrow", esc, err, dep.Escrow)
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return c, nil
}

// Vault returns a typed handle for the AgentVault at addr.
func (c *Client) Vault(addr common.Address) (*bindings.AgentVault, error) {
	return bindings.NewAgentVault(addr, c.Eth)
}

// VaultOf returns the (counterfactual) vault address for owner and whether it
// has been deployed yet.
func (c *Client) VaultOf(ctx context.Context, owner common.Address) (addr common.Address, deployed bool, err error) {
	opts := &bind.CallOpts{Context: ctx}
	if addr, err = c.Vaults.VaultOf(opts, owner); err != nil {
		return common.Address{}, false, fmt.Errorf("factory vaultOf: %w", err)
	}
	if deployed, err = c.Vaults.IsDeployed(opts, owner); err != nil {
		return common.Address{}, false, fmt.Errorf("factory isDeployed: %w", err)
	}
	return addr, deployed, nil
}
