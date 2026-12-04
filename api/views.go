package api

import (
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
)

// Wire shapes: amounts are decimal strings, addresses are checksummed.

type txView struct {
	ID        string  `json:"id"`
	Status    string  `json:"status"`
	TxHash    *string `json:"txHash"`
	Kind      string  `json:"kind,omitempty"`
	ErrorName string  `json:"errorName,omitempty"`
	Reason    string  `json:"reason,omitempty"` // failed Error(string)/Panic reverts only; sanitised
}

func hashPtr(h common.Hash) *string {
	if h == (common.Hash{}) {
		return nil
	}
	s := h.Hex()
	return &s
}

func newTxView(res relayer.Result) *txView {
	if res.ID == uuid.Nil {
		return nil
	}
	return &txView{
		ID: res.ID.String(), Status: res.Status, TxHash: hashPtr(res.TxHash), ErrorName: res.ErrorName,
		Reason: revertReason(res.Status, res.ErrorName, res.ErrorDetail),
	}
}

func relayTxView(t store.RelayTx) *txView {
	v := &txView{
		ID: t.ID.String(), Status: t.Status, Kind: t.Kind, ErrorName: t.ErrorName,
		Reason: revertReason(t.Status, t.ErrorName, t.ErrorDetail),
	}
	if t.TxHash != nil {
		v.TxHash = hashPtr(*t.TxHash)
	}
	return v
}

type vaultView struct {
	Vault                string `json:"vault"`
	Owner                string `json:"owner"`
	Paused               bool   `json:"paused"`
	DailyLimit           string `json:"dailyLimit"`
	AutoApproveThreshold string `json:"autoApproveThreshold"`
	CreatedBlock         uint64 `json:"createdBlock"`
	Balance              string `json:"balance"`
	RemainingToday       string `json:"remainingToday"`
}

func dec(n *big.Int) string {
	if n == nil {
		return "0"
	}
	return n.String()
}

type taskView struct {
	TaskID     string `json:"taskId"`
	SessionKey string `json:"sessionKey"`
	Budget     string `json:"budget"`
	Spent      string `json:"spent"`
	Expiry     uint64 `json:"expiry"`
	IntentHash string `json:"intentHash"`
	Status     string `json:"status"`
}

func newTaskView(t store.Task) taskView {
	return taskView{
		TaskID: t.TaskID.Hex(), SessionKey: t.SessionKey.Hex(), Budget: dec(t.Budget), Spent: dec(t.Spent),
		Expiry: t.Expiry, IntentHash: t.IntentHash.Hex(), Status: t.Status,
	}
}

var approvalStatus = []string{"none", "pending", "approved", "rejected", "expired"}

func approvalStatusName(s uint8) string {
	if int(s) < len(approvalStatus) {
		return approvalStatus[s]
	}
	return fmt.Sprintf("unknown(%d)", s)
}

type approvalView struct {
	ID       uint64 `json:"id"`
	TaskID   string `json:"taskId"`
	OrderID  string `json:"orderId"`
	Merchant string `json:"merchant"`
	Amount   string `json:"amount"`
	Status   string `json:"status"`
	// CreatedAt is the approval's createdAt (unix seconds; block time of
	// ApprovalRequested) and ExpiresAt is createdAt + the vault's 24 h
	// APPROVAL_TTL. Both are left out when the event is not indexed.
	CreatedAt *uint64 `json:"createdAt,omitempty"`
	ExpiresAt *uint64 `json:"expiresAt,omitempty"`
}

// approvalTTLSeconds is AgentVault.APPROVAL_TTL, from the one constant the
// agent runner also uses.
const approvalTTLSeconds = uint64(agent.ApprovalTTL / time.Second)

type orderView struct {
	OrderKey  string  `json:"orderKey"`
	OrderID   string  `json:"orderId"`
	TaskID    string  `json:"taskId"`
	Merchant  string  `json:"merchant"`
	Amount    string  `json:"amount"`
	FulfillBy uint64  `json:"fulfillBy"`
	Status    string  `json:"status"`
	ProofHash *string `json:"proofHash"`
	// FulfilledAt is the escrow's fulfilledAt (unix seconds; block time of
	// OrderFulfilled) and DisputeWindowEndsAt is fulfilledAt + the escrow's
	// dispute window. Left out until the order is fulfilled.
	FulfilledAt         *uint64 `json:"fulfilledAt,omitempty"`
	DisputeWindowEndsAt *uint64 `json:"disputeWindowEndsAt,omitempty"`
}

type payeeView struct {
	Payee   string `json:"payee"`
	Allowed bool   `json:"allowed"`
}

type eventView struct {
	ID        string          `json:"id"`
	Block     uint64          `json:"block"`
	LogIndex  uint            `json:"logIndex"`
	TxHash    string          `json:"txHash"`
	BlockTime time.Time       `json:"blockTime"`
	Address   string          `json:"address"`
	Vault     *string         `json:"vault"`
	Name      string          `json:"name"`
	Payload   json.RawMessage `json:"payload"`
}

func eventID(p store.EventPos) string { return fmt.Sprintf("%d:%d", p.Block, p.LogIndex) }

func newEventView(e store.Event) eventView {
	v := eventView{
		ID: eventID(e.Pos()), Block: e.Block, LogIndex: e.LogIndex, TxHash: e.TxHash.Hex(), BlockTime: e.BlockTime,
		Address: e.Address.Hex(), Name: e.Name, Payload: e.Payload,
	}
	if len(v.Payload) == 0 {
		v.Payload = json.RawMessage("null")
	}
	if e.Vault != nil {
		s := e.Vault.Hex()
		v.Vault = &s
	}
	return v
}
