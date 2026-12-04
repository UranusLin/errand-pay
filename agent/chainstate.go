package agent

import (
	"context"
	"errors"
	"fmt"
	"math/big"

	"github.com/ethereum/go-ethereum/accounts/abi/bind/v2"
	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
)

// chainVaultState reads vault and escrow state through *chain.Client.
type chainVaultState struct {
	c *chain.Client
}

// NewChainVaultState adapts the chain client to VaultState.
func NewChainVaultState(c *chain.Client) VaultState { return chainVaultState{c: c} }

func (s chainVaultState) vault(addr common.Address) (*bindings.AgentVault, error) {
	return s.c.Vault(addr)
}

func (s chainVaultState) HeadTime(ctx context.Context) (uint64, error) {
	h, err := s.c.Eth.HeaderByNumber(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("head: %w", err)
	}
	return h.Time, nil
}

func (s chainVaultState) Task(ctx context.Context, vault common.Address, id common.Hash) (OnchainTask, error) {
	v, err := s.vault(vault)
	if err != nil {
		return OnchainTask{}, err
	}
	t, err := v.GetTask(&bind.CallOpts{Context: ctx}, id)
	if err != nil {
		var rev *chain.RevertError
		if errors.As(err, &rev) || isRevert(err) {
			return OnchainTask{}, nil // TaskNotFound: not created yet
		}
		return OnchainTask{}, fmt.Errorf("getTask: %w", err)
	}
	return OnchainTask{
		SessionKey: t.SessionKey, Budget: t.Budget, Spent: t.Spent, MaxPerPurchase: t.MaxPerPurchase,
		Expiry: t.Expiry, IntentHash: t.IntentHash, Closed: t.Closed,
	}, nil
}

// isRevert reports an eth_call revert (go-ethereum's JSON-RPC error carrying data).
func isRevert(err error) bool {
	var de interface{ ErrorData() any }
	return errors.As(err, &de) && de.ErrorData() != nil
}

func (s chainVaultState) Rules(ctx context.Context, vault common.Address) (VaultRules, error) {
	v, err := s.vault(vault)
	if err != nil {
		return VaultRules{}, err
	}
	r, err := v.Rules(&bind.CallOpts{Context: ctx})
	if err != nil {
		return VaultRules{}, fmt.Errorf("rules: %w", err)
	}
	return VaultRules{DailyLimit: r.DailyLimit, AutoApproveThreshold: r.AutoApproveThreshold, Paused: r.Paused}, nil
}

func (s chainVaultState) RemainingToday(ctx context.Context, vault common.Address) (*big.Int, error) {
	v, err := s.vault(vault)
	if err != nil {
		return nil, err
	}
	return v.RemainingToday(&bind.CallOpts{Context: ctx})
}

func (s chainVaultState) IsPayee(ctx context.Context, vault, who common.Address) (bool, error) {
	v, err := s.vault(vault)
	if err != nil {
		return false, err
	}
	return v.IsPayee(&bind.CallOpts{Context: ctx}, who)
}

func (s chainVaultState) Approval(ctx context.Context, vault common.Address, id uint64) (OnchainApproval, error) {
	v, err := s.vault(vault)
	if err != nil {
		return OnchainApproval{}, err
	}
	a, err := v.GetApproval(&bind.CallOpts{Context: ctx}, new(big.Int).SetUint64(id))
	if err != nil {
		return OnchainApproval{}, fmt.Errorf("getApproval: %w", err)
	}
	return OnchainApproval{TaskID: a.TaskId, OrderID: a.OrderId, Merchant: a.Merchant, Amount: a.Amount, CreatedAt: a.CreatedAt, Status: a.Status}, nil
}

func (s chainVaultState) EscrowOrder(ctx context.Context, key common.Hash, atBlock uint64) (EscrowOrderState, error) {
	opts := &bind.CallOpts{Context: ctx}
	if atBlock > 0 {
		opts.BlockNumber = new(big.Int).SetUint64(atBlock)
	}
	o, err := s.c.Escrow.GetOrder(opts, key)
	if err != nil {
		return EscrowOrderState{}, fmt.Errorf("getOrder: %w", err)
	}
	return EscrowOrderState{Buyer: o.Buyer, Merchant: o.Merchant, Amount: o.Amount, Status: o.Status}, nil
}

func (s chainVaultState) ApprovalRequested(ctx context.Context, vault common.Address, tx common.Hash) (uint64, bool, error) {
	rc, err := s.c.Eth.TransactionReceipt(ctx, tx)
	if err != nil {
		return 0, false, fmt.Errorf("receipt: %w", err)
	}
	v, err := s.vault(vault)
	if err != nil {
		return 0, false, err
	}
	for _, lg := range rc.Logs {
		if lg == nil || lg.Address != vault {
			continue
		}
		ev, err := v.ParseApprovalRequested(*lg)
		if err != nil {
			continue
		}
		if ev.Id != nil && ev.Id.IsUint64() {
			return ev.Id.Uint64(), true, nil
		}
	}
	return 0, false, nil
}
