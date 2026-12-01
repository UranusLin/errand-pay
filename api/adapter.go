package api

import (
	"context"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/core/chain"
)

// ChainReader implements Chain over a real chain.Client.
type ChainReader struct{ C *chain.Client }

// Head returns the node's latest block number.
func (c ChainReader) Head(ctx context.Context) (uint64, error) {
	n, err := c.C.Eth.BlockNumber(ctx)
	if err != nil {
		return 0, fmt.Errorf("eth_blockNumber: %w", err)
	}
	return n, nil
}

// VaultOf returns owner's deterministic vault address and whether it is deployed.
func (c ChainReader) VaultOf(ctx context.Context, owner common.Address) (common.Address, bool, error) {
	return c.C.VaultOf(ctx, owner)
}

// VaultBalances returns the vault's payment-token balance and remainingToday.
func (c ChainReader) VaultBalances(ctx context.Context, vault common.Address) (*big.Int, *big.Int, error) {
	opts := &bind.CallOpts{Context: ctx}
	bal, err := c.C.Token.BalanceOf(opts, vault)
	if err != nil {
		return nil, nil, fmt.Errorf("token balanceOf: %w", err)
	}
	v, err := c.C.Vault(vault)
	if err != nil {
		return nil, nil, err
	}
	rem, err := v.RemainingToday(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("remainingToday: %w", err)
	}
	return bal, rem, nil
}
