package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/store"
)

// DefaultRate is the demo rate (tUSD8 per USD) used when Deps.Rate is empty.
const DefaultRate = "0.01"

// Tasks is the part of Store that drafting and confirming use. *Store implements it.
type Tasks interface {
	CreateDraft(ctx context.Context, owner, vault common.Address, prompt string, constraints json.RawMessage) (uuid.UUID, error)
	MarkAwaitingSignature(ctx context.Context, id uuid.UUID, a Awaiting) error
	TaskByID(ctx context.Context, owner common.Address, id uuid.UUID) (Task, error)
}

// SessionKeys creates a task's session key. *KeyVault implements it. Only the
// address and the ciphertext cross this interface; the private key never does.
type SessionKeys interface {
	Generate(task uuid.UUID) (addr common.Address, enc []byte, err error)
}

// ChainReader resolves an owner's vault. *chain.Client implements it.
type ChainReader interface {
	VaultOf(ctx context.Context, owner common.Address) (vault common.Address, deployed bool, err error)
}

// PayeeReader reads a vault's payee allowlist from the index. *store.Store implements it.
type PayeeReader interface {
	ListPayees(ctx context.Context, vault common.Address) ([]store.Payee, error)
}

// OwnerOps builds the typed data an owner signs for a vault operation.
// *vaultops.Service implements it.
type OwnerOps interface {
	PrepareOwnerOp(ctx context.Context, owner common.Address, data []byte) (json.RawMessage, *big.Int, uint64, error)
}

// Deps are the Service's collaborators.
type Deps struct {
	Tasks     Tasks
	Keys      SessionKeys
	Model     Model
	Merchants MerchantDirectory
	Ops       OwnerOps
	Chain     ChainReader
	Payees    PayeeReader
	Now       func() time.Time // default time.Now
	Rate      string           // demo rate tUSD8 per USD; default DefaultRate
	Log       *slog.Logger     // default slog.Default()
	// DraftLimits are the rolling-24h draft caps (zero fields: defaults);
	// SetDraftLimits replaces them.
	DraftLimits DraftLimits
	// Runner enables Start/Watch/Resume/Cancel/CheckRunCaps (nil: drafting only).
	Runner *RunnerDeps
}

// Service drafts and creates agent tasks.
type Service struct {
	d Deps
	r *runnerState // nil without Deps.Runner

	limMu    sync.Mutex
	draftLim DraftLimits
}

// Rate is the demo rate (tUSD8 per USD) the Service converts budgets with.
func (s *Service) Rate() string { return s.d.Rate }

// NewService validates deps and builds a Service.
func NewService(d Deps) (*Service, error) {
	var missing []string
	if d.Tasks == nil {
		missing = append(missing, "Tasks")
	}
	if d.Keys == nil {
		missing = append(missing, "Keys")
	}
	if d.Model == nil {
		missing = append(missing, "Model")
	}
	if d.Merchants == nil {
		missing = append(missing, "Merchants")
	}
	if d.Ops == nil {
		missing = append(missing, "Ops")
	}
	if d.Chain == nil {
		missing = append(missing, "Chain")
	}
	if d.Payees == nil {
		missing = append(missing, "Payees")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("agent: service deps missing: %s", strings.Join(missing, ", "))
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Rate == "" {
		d.Rate = DefaultRate
	}
	if d.Log == nil {
		d.Log = slog.Default()
	}
	svc := &Service{d: d, draftLim: d.DraftLimits}
	if d.Runner != nil {
		r, err := newRunnerState(*d.Runner)
		if err != nil {
			return nil, err
		}
		svc.r = r
	}
	return svc, nil
}

// Typed errors. The HTTP layer maps PromptError and ValidationError to 400,
// ErrNoVault and StatusError and ConflictError to 409.
var (
	// ErrNoVault means the owner has no deployed vault yet.
	ErrNoVault = errors.New("agent: owner has no deployed vault")
	// ErrIntentExpired means an identical re-confirm found the stored intent already expired.
	ErrIntentExpired = errors.New("agent: the prepared intent has expired; change the expiry or re-submit with different input to start over")
	// ErrConflict means a concurrent confirm changed the stored intent underneath us.
	ErrConflict = errors.New("agent: task was changed by a concurrent confirm; retry")
	// ErrUnknownMerchant means Confirm named a merchant the directory does not
	// offer. Confirm wraps it together with a *ValidationError for the field
	// "merchants", so errors.Is and errors.As both work.
	ErrUnknownMerchant = errors.New("agent: merchant not offered by any configured merchant")
)

// PromptError is returned by DraftIntent for an unacceptable prompt.
type PromptError struct{ Reason string }

func (e *PromptError) Error() string { return "agent: invalid prompt: " + e.Reason }

// FieldError names one invalid input field.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ValidationError lists every invalid field of a ConfirmInput.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = f.Field + ": " + f.Message
	}
	return "agent: invalid confirm input: " + strings.Join(parts, "; ")
}

// NotAllowlistedError names merchants that are not payees of the owner's vault.
type NotAllowlistedError struct{ Merchants []common.Address }

func (e *NotAllowlistedError) Error() string {
	hs := make([]string, len(e.Merchants))
	for i, m := range e.Merchants {
		hs[i] = m.Hex()
	}
	return "agent: merchants are not allowlisted on the vault: " + strings.Join(hs, ", ")
}

// StatusError means the task is not in a status that allows the operation.
type StatusError struct{ Status Status }

func (e *StatusError) Error() string {
	return fmt.Sprintf("agent: task is %s; only draft or awaiting_signature tasks can be confirmed", e.Status)
}
