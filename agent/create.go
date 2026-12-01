package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

// Confirm input limits.
const (
	MinExpiryMinutes = 15
	MaxExpiryMinutes = 120
	// minReuseLife is the least remaining life an identical re-confirm needs;
	// below it the owner is asked for a fresh task (the owner-op deadline alone is 10 minutes).
	minReuseLife     = 3 * time.Minute
	MaxTaskMerchants = 8
)

// ConfirmInput is what the owner submits from the reviewed form. The server
// recomputes everything else from it.
type ConfirmInput struct {
	Constraints       commerce.Constraints `json:"constraints"`
	BudgetUSD         string               `json:"budgetUsd"`
	MaxPerPurchaseUSD string               `json:"maxPerPurchaseUsd"`
	Merchants         []common.Address     `json:"merchants"`
	ExpiryMinutes     int                  `json:"expiryMinutes"` // 15..120
	// AllowBlockedDemo lets the request include merchants that are not on the
	// vault allowlist (the blocked-attempt demo; the UI labels it).
	AllowBlockedDemo bool `json:"allowBlockedDemo"`
}

// PreparedCreate is the result of Confirm.
type PreparedCreate struct {
	TaskID     common.Hash    `json:"taskId"`
	SessionKey common.Address `json:"sessionKey"`
	Intent     eip712.Intent  `json:"intent"`
	IntentHash common.Hash    `json:"intentHash"`
	// Prepared has the same shape as the POST /v1/vault/ops/prepare response:
	// typedData, nonce, deadline, data.
	Prepared json.RawMessage `json:"prepared"`
}

// preparedView mirrors the response of POST /v1/vault/ops/prepare in package
// api (an unexported inline map there; duplicated here to avoid importing api).
type preparedView struct {
	TypedData json.RawMessage `json:"typedData"`
	Nonce     string          `json:"nonce"`
	Deadline  string          `json:"deadline"`
	Data      string          `json:"data"`
}

// IntentRecord is what Confirm stores in agent_tasks.intent. It carries the
// confirmed input because agent_tasks.constraints keeps the model's unreviewed
// draft: the runner must read the constraints from Input.Constraints, which is
// what ConstraintsHash on chain covers.
type IntentRecord struct {
	Intent IntentFields `json:"intent"`
	Input  ConfirmInput `json:"input"`
	Rate   string       `json:"rate"`
}

// IntentFields is the on-chain Intent with decimal strings for amounts.
type IntentFields struct {
	TaskID          common.Hash      `json:"taskId"`
	SessionKey      common.Address   `json:"sessionKey"`
	Budget          string           `json:"budget"`
	HotAllowance    string           `json:"hotAllowance"`
	Expiry          uint64           `json:"expiry"`
	Merchants       []common.Address `json:"merchants"`
	MaxPerPurchase  string           `json:"maxPerPurchase"`
	ConstraintsHash common.Hash      `json:"constraintsHash"`
}

// ParseIntentRecord decodes agent_tasks.intent.
func ParseIntentRecord(raw json.RawMessage) (IntentRecord, error) {
	var r IntentRecord
	if err := json.Unmarshal(raw, &r); err != nil {
		return IntentRecord{}, fmt.Errorf("agent: intent record: %w", err)
	}
	return r, nil
}

// EIP712 converts the stored fields into the typed Intent.
func (f IntentFields) EIP712() (eip712.Intent, error) {
	b, ok1 := new(big.Int).SetString(f.Budget, 10)
	h, ok2 := new(big.Int).SetString(f.HotAllowance, 10)
	m, ok3 := new(big.Int).SetString(f.MaxPerPurchase, 10)
	if !ok1 || !ok2 || !ok3 {
		return eip712.Intent{}, errors.New("agent: intent record has a malformed amount")
	}
	return eip712.Intent{
		TaskID: f.TaskID, SessionKey: f.SessionKey, Budget: b, HotAllowance: h, Expiry: f.Expiry,
		Merchants: f.Merchants, MaxPerPurchase: m, ConstraintsHash: f.ConstraintsHash,
	}, nil
}

func fieldsOf(in eip712.Intent) IntentFields {
	return IntentFields{
		TaskID: in.TaskID, SessionKey: in.SessionKey, Budget: in.Budget.String(), HotAllowance: in.HotAllowance.String(),
		Expiry: in.Expiry, Merchants: in.Merchants, MaxPerPurchase: in.MaxPerPurchase.String(), ConstraintsHash: in.ConstraintsHash,
	}
}

// Confirm turns the reviewed draft into the intent the owner signs on chain.
//
// First confirm: a fresh session key and on-chain task id are generated, the
// intent is stored (status awaiting_signature) and the owner-op typed data is
// returned. A repeated confirm with identical input returns a fresh owner-op
// (new nonce and deadline) for the SAME intent: same task id, session key and
// expiry. A repeated confirm with different input rebuilds the intent and
// rotates the session key (and the task id): nothing was signed on chain yet,
// so the old ciphertext is simply replaced. An identical re-confirm whose
// intent has expired or has less than 3 minutes left fails with ErrIntentExpired
// instead of silently rotating (a task that would lapse mid-run is not worth signing); change the input (for example the expiry) to start over.
func (s *Service) Confirm(ctx context.Context, owner common.Address, id uuid.UUID, in ConfirmInput) (PreparedCreate, error) {
	task, err := s.d.Tasks.TaskByID(ctx, owner, id)
	if err != nil {
		return PreparedCreate{}, err
	}
	if task.Status != StatusDraft && task.Status != StatusAwaitingSignature {
		return PreparedCreate{}, &StatusError{Status: task.Status}
	}
	in.Constraints = commerce.NormalizeConstraints(in.Constraints)
	budget, maxPer, verr := s.validateInput(in)
	if verr != nil {
		return PreparedCreate{}, verr
	}
	in = canonicalInput(in) // stored form; also what an identical re-confirm is compared on
	vault, deployed, err := s.d.Chain.VaultOf(ctx, owner)
	if err != nil {
		return PreparedCreate{}, fmt.Errorf("agent: resolve vault: %w", err)
	}
	if !deployed {
		return PreparedCreate{}, ErrNoVault
	}
	if err := s.checkMerchants(ctx, vault, in); err != nil {
		return PreparedCreate{}, err
	}

	now := s.d.Now()
	if task.Status == StatusAwaitingSignature {
		if pc, ok, err := s.reuse(ctx, owner, task, in, now); err != nil || ok {
			return pc, err
		}
	}

	addr, enc, err := s.d.Keys.Generate(id)
	if err != nil {
		return PreparedCreate{}, fmt.Errorf("agent: session key: %w", err)
	}
	var tid common.Hash
	if _, err := rand.Read(tid[:]); err != nil {
		return PreparedCreate{}, fmt.Errorf("agent: task id: %w", err)
	}
	expiry := uint64(now.Unix()) + uint64(in.ExpiryMinutes)*60
	intent := eip712.Intent{
		TaskID: tid, SessionKey: addr, Budget: budget, HotAllowance: new(big.Int), Expiry: expiry,
		Merchants: append([]common.Address(nil), in.Merchants...), MaxPerPurchase: maxPer,
		ConstraintsHash: in.Constraints.Hash(),
	}
	hash, err := eip712.IntentStructHash(intent)
	if err != nil {
		return PreparedCreate{}, fmt.Errorf("agent: intent hash: %w", err)
	}
	data, err := vaultops.CreateTask(intent)
	if err != nil {
		return PreparedCreate{}, fmt.Errorf("agent: build createTask: %w", err)
	}
	rec, err := json.Marshal(IntentRecord{Intent: fieldsOf(intent), Input: in, Rate: s.d.Rate})
	if err != nil {
		return PreparedCreate{}, err
	}
	canon, err := in.Constraints.CanonicalJSON()
	if err != nil {
		return PreparedCreate{}, fmt.Errorf("agent: canonical constraints: %w", err)
	}
	if err := s.d.Tasks.MarkAwaitingSignature(ctx, id, Awaiting{
		Constraints: canon, ChainTaskID: tid, Intent: rec, IntentHash: hash, SessionAddress: addr, SessionKeyEnc: enc,
		ExpiresAt: time.Unix(int64(expiry), 0),
	}); err != nil {
		return PreparedCreate{}, err
	}
	// A concurrent confirm may have won the row after us; never hand out a
	// session key address that is not the stored one.
	cur, err := s.d.Tasks.TaskByID(ctx, owner, id)
	if err != nil {
		return PreparedCreate{}, err
	}
	if cur.SessionAddress == nil || *cur.SessionAddress != addr || cur.IntentHash == nil || *cur.IntentHash != hash {
		return PreparedCreate{}, ErrConflict
	}
	return s.prepare(ctx, owner, intent, hash, data)
}

// reuse handles a re-confirm of an awaiting_signature task. ok is true when
// the stored intent is reused (identical input).
func (s *Service) reuse(ctx context.Context, owner common.Address, task Task, in ConfirmInput, now time.Time) (PreparedCreate, bool, error) {
	rec, err := ParseIntentRecord(task.Intent)
	if err != nil || rec.Rate != s.d.Rate || !reflect.DeepEqual(rec.Input, in) {
		return PreparedCreate{}, false, nil
	}
	intent, err := rec.Intent.EIP712()
	if err != nil {
		return PreparedCreate{}, false, nil
	}
	hash, err := eip712.IntentStructHash(intent)
	if err != nil || task.IntentHash == nil || *task.IntentHash != hash ||
		task.SessionAddress == nil || *task.SessionAddress != intent.SessionKey {
		return PreparedCreate{}, false, nil // inconsistent record: rebuild
	}
	if intent.Expiry < uint64(now.Add(minReuseLife).Unix()) {
		return PreparedCreate{}, false, ErrIntentExpired
	}
	data, err := vaultops.CreateTask(intent)
	if err != nil {
		return PreparedCreate{}, false, fmt.Errorf("agent: build createTask: %w", err)
	}
	pc, err := s.prepare(ctx, owner, intent, hash, data)
	return pc, err == nil, err
}

func (s *Service) prepare(ctx context.Context, owner common.Address, intent eip712.Intent, hash common.Hash, data []byte) (PreparedCreate, error) {
	td, nonce, deadline, err := s.d.Ops.PrepareOwnerOp(ctx, owner, data)
	if err != nil {
		return PreparedCreate{}, err
	}
	prepared, err := json.Marshal(preparedView{
		TypedData: td, Nonce: nonce.String(), Deadline: strconv.FormatUint(deadline, 10), Data: "0x" + hex.EncodeToString(data),
	})
	if err != nil {
		return PreparedCreate{}, err
	}
	return PreparedCreate{
		TaskID: intent.TaskID, SessionKey: intent.SessionKey, Intent: intent, IntentHash: hash, Prepared: prepared,
	}, nil
}

// canonicalInput puts the input in the form that is stored and compared:
// normalised constraints, amounts as canonical cents ("300" -> "300.00") and
// merchants sorted. Call it only on input validateInput accepted.
func canonicalInput(in ConfirmInput) ConfirmInput {
	in.Constraints = commerce.NormalizeConstraints(in.Constraints)
	b, _ := parseCents(in.BudgetUSD)
	m, _ := parseCents(in.MaxPerPurchaseUSD)
	in.BudgetUSD = fmt.Sprintf("%d.%02d", b/100, b%100)
	in.MaxPerPurchaseUSD = fmt.Sprintf("%d.%02d", m/100, m%100)
	in.Merchants = slices.Clone(in.Merchants)
	slices.SortFunc(in.Merchants, func(a, b common.Address) int { return bytes.Compare(a[:], b[:]) })
	return in
}

// validateInput checks everything that needs no I/O and converts the amounts.
func (s *Service) validateInput(in ConfirmInput) (budget, maxPer *big.Int, err error) {
	var fields []FieldError
	bad := func(f, m string) { fields = append(fields, FieldError{f, m}) }

	if err := in.Constraints.Validate(); err != nil {
		bad("constraints", err.Error())
	}
	bc, bok := parseCents(in.BudgetUSD)
	if !bok || !validBudget(in.BudgetUSD) {
		bad("budgetUsd", "must be a positive decimal with at most 2 decimals, up to "+maxBudgetUSD)
	}
	mc, mok := parseCents(in.MaxPerPurchaseUSD)
	if !mok || !validBudget(in.MaxPerPurchaseUSD) {
		bad("maxPerPurchaseUsd", "must be a positive decimal with at most 2 decimals, up to "+maxBudgetUSD)
	}
	if bok && mok && mc > bc {
		bad("maxPerPurchaseUsd", "must not exceed budgetUsd")
	}
	if in.ExpiryMinutes < MinExpiryMinutes || in.ExpiryMinutes > MaxExpiryMinutes {
		bad("expiryMinutes", fmt.Sprintf("must be %d to %d", MinExpiryMinutes, MaxExpiryMinutes))
	}
	if n := len(in.Merchants); n < 1 || n > MaxTaskMerchants {
		bad("merchants", fmt.Sprintf("choose 1 to %d merchants", MaxTaskMerchants))
	}
	seen := map[common.Address]bool{}
	for _, m := range in.Merchants {
		if seen[m] {
			bad("merchants", "duplicate merchant "+m.Hex())
			break
		}
		seen[m] = true
	}
	if len(fields) == 0 {
		var e1, e2 error
		budget, e1 = commerce.ToBaseUnits(in.BudgetUSD, s.d.Rate)
		maxPer, e2 = commerce.ToBaseUnits(in.MaxPerPurchaseUSD, s.d.Rate)
		if e1 != nil {
			bad("budgetUsd", e1.Error())
		}
		if e2 != nil {
			bad("maxPerPurchaseUsd", e2.Error())
		}
		if e1 == nil && budget.Sign() == 0 {
			bad("budgetUsd", "is zero at the current demo rate")
		}
		if e2 == nil && maxPer.Sign() == 0 {
			bad("maxPerPurchaseUsd", "is zero at the current demo rate")
		}
	}
	if len(fields) > 0 {
		return nil, nil, &ValidationError{Fields: fields}
	}
	return budget, maxPer, nil
}

// checkMerchants requires every chosen merchant to be one the directory
// offers right now and, unless AllowBlockedDemo, allowlisted on the vault.
func (s *Service) checkMerchants(ctx context.Context, vault common.Address, in ConfirmInput) error {
	offered, _ := s.d.Merchants.List(ctx)
	known := map[common.Address]bool{}
	for _, m := range offered {
		known[m.Address] = true
	}
	var unknown []string
	for _, m := range in.Merchants {
		if !known[m] {
			unknown = append(unknown, m.Hex())
		}
	}
	if len(unknown) > 0 {
		return &ValidationError{Fields: []FieldError{{"merchants", fmt.Sprintf("not offered by any configured merchant: %v", unknown)}}}
	}
	if in.AllowBlockedDemo {
		return nil
	}
	payees, err := s.d.Payees.ListPayees(ctx, vault)
	if err != nil {
		return fmt.Errorf("agent: read payees: %w", err)
	}
	allowed := map[common.Address]bool{}
	for _, p := range payees {
		if p.Allowed {
			allowed[p.Payee] = true
		}
	}
	var blocked []common.Address
	for _, m := range in.Merchants {
		if !allowed[m] {
			blocked = append(blocked, m)
		}
	}
	if len(blocked) > 0 {
		return &NotAllowlistedError{Merchants: blocked}
	}
	return nil
}
