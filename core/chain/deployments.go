// Package chain gives the Go services typed access to the Errand contracts on
// QDay Aevum: a validated client, the deployments file, and revert decoding.
package chain

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/ethereum/go-ethereum/common"
)

// Deployments mirrors the JSON written by contracts/script/Deploy.s.sol.
type Deployments struct {
	ChainID        uint64
	Token          common.Address
	PaymentChannel common.Address
	Escrow         common.Address
	Factory        common.Address
	StartBlock     uint64
	DisputeWindow  uint64
	Arbiter        common.Address // informational
	Deployer       common.Address // informational
}

type deploymentsFile struct {
	ChainID        *uint64         `json:"chainId"`
	Token          *common.Address `json:"token"`
	PaymentChannel *common.Address `json:"paymentChannel"`
	Escrow         *common.Address `json:"escrow"`
	Factory        *common.Address `json:"factory"`
	StartBlock     *uint64         `json:"startBlock"`
	DisputeWindow  *uint64         `json:"disputeWindow"`
	Arbiter        common.Address  `json:"arbiter"`
	Deployer       common.Address  `json:"deployer"`
}

// LoadDeployments reads and validates a deployments file. Every required key
// (chainId, token, paymentChannel, escrow, factory, startBlock, disputeWindow)
// must be present; a missing one is reported by name.
func LoadDeployments(path string) (Deployments, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Deployments{}, fmt.Errorf("read deployments: %w", err)
	}
	var f deploymentsFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return Deployments{}, fmt.Errorf("parse deployments %s: %w", path, err)
	}
	var missing []error
	need := func(ok bool, key string) {
		if !ok {
			missing = append(missing, fmt.Errorf("deployments %s: missing key %q", path, key))
		}
	}
	need(f.ChainID != nil, "chainId")
	need(f.Token != nil, "token")
	need(f.PaymentChannel != nil, "paymentChannel")
	need(f.Escrow != nil, "escrow")
	need(f.Factory != nil, "factory")
	need(f.StartBlock != nil, "startBlock")
	need(f.DisputeWindow != nil, "disputeWindow")
	if len(missing) > 0 {
		return Deployments{}, errors.Join(missing...)
	}
	return Deployments{
		ChainID:        *f.ChainID,
		Token:          *f.Token,
		PaymentChannel: *f.PaymentChannel,
		Escrow:         *f.Escrow,
		Factory:        *f.Factory,
		StartBlock:     *f.StartBlock,
		DisputeWindow:  *f.DisputeWindow,
		Arbiter:        f.Arbiter,
		Deployer:       f.Deployer,
	}, nil
}
