// Package vaultops turns "an owner (or an agent's session key) signed this"
// into a relayed AgentVault transaction. It is the gate that keeps the relayer
// from being used as a free gas sponsor for arbitrary calls: only allow-listed
// vault functions are relayed, signatures are checked locally first, and the
// vault address is always derived from the factory.
package vaultops

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
)

// Errors returned by the service.
var (
	ErrSelectorNotAllowed = errors.New("vaultops: function is not an allow-listed owner op")
	ErrNestedRelay        = errors.New("vaultops: executeOwnerOp cannot be nested")
	ErrBadSigner          = errors.New("vaultops: signature does not match the expected signer")
	ErrDeadlineExpired    = errors.New("vaultops: deadline is in the past")
	ErrDeadlineTooFar     = errors.New("vaultops: deadline is more than 1 hour ahead")
	ErrVaultNotDeployed   = errors.New("vaultops: owner has no deployed vault")
	ErrUnknownVault       = errors.New("vaultops: address is not a vault created by our factory")
	ErrTaskNotFound       = errors.New("vaultops: task not found in vault")
	ErrTaskMismatch       = errors.New("vaultops: action does not belong to the request's task")
	ErrNoAction           = errors.New("vaultops: session op has no action")
	ErrTooManyMerchants   = fmt.Errorf("vaultops: createTask has more than %d merchants", MaxMerchants)
)

// MaxMerchants is the most merchants a createTask may list. It bounds the gas
// the relayer sponsors for one task (the merchant list is stored on chain).
const MaxMerchants = 64

const (
	prepareTTL  = 10 * time.Minute
	maxDeadline = time.Hour
)

var maxUint128 = new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 128), big.NewInt(1))

// OwnerOpNames lists the allow-listed owner-op vault functions (camelCase
// function names). The HTTP layer maps `op` names onto the builders below.
var OwnerOpNames = []string{
	"setRules", "setPayee", "setPaused", "withdraw", "createTask", "revokeTask",
	"closeTask", "requestCloseChannel", "approve", "reject", "confirmOrder", "disputeOrder",
}

var (
	vaultABI   = mustABI(bindings.AgentVaultMetaData.GetAbi)
	factoryABI = mustABI(bindings.AgentVaultFactoryMetaData.GetAbi)
	allowed    = buildAllowList()
	execSel    = vaultABI.Methods["executeOwnerOp"].ID
)

func mustABI(f func() (*abi.ABI, error)) *abi.ABI {
	a, err := f()
	if err != nil {
		panic(err)
	}
	return a
}

func buildAllowList() map[[4]byte]abi.Method {
	m := make(map[[4]byte]abi.Method, len(OwnerOpNames))
	for _, n := range OwnerOpNames {
		meth, ok := vaultABI.Methods[n]
		if !ok {
			panic("vaultops: allow-listed method missing from ABI: " + n)
		}
		m[[4]byte(meth.ID)] = meth
	}
	return m
}

// Submitter is the part of the relayer the service needs.
type Submitter interface {
	Submit(ctx context.Context, req relayer.Request) (relayer.Result, error)
	// Lookup returns the row stored under an idempotency key (wrapped
	// relayer.ErrNotFound when there is none).
	Lookup(ctx context.Context, idempotencyKey string) (relayer.Result, error)
}

// Reader is the on-chain read access the service needs.
type Reader interface {
	// VaultOf returns the factory's (counterfactual) vault for owner and whether it is deployed.
	VaultOf(ctx context.Context, owner common.Address) (vault common.Address, deployed bool, err error)
	// VaultOwner returns vault.owner(); it errors if vault is not a contract answering owner().
	VaultOwner(ctx context.Context, vault common.Address) (common.Address, error)
	// TaskSessionKey returns the session key of vault.getTask(taskID); zero if the task does not exist.
	TaskSessionKey(ctx context.Context, vault common.Address, taskID common.Hash) (common.Address, error)
}

// Service validates and relays vault operations.
type Service struct {
	chainID uint64
	factory common.Address
	rd      Reader
	sub     Submitter
	now     func() time.Time
}

// New builds a Service on the real chain client and relayer.
func New(c *chain.Client, r *relayer.Relayer) *Service {
	return NewWithDeps(c.Dep.ChainID, c.Dep.Factory, chainReader{c}, r, time.Now)
}

// NewWithDeps builds a Service from interfaces (for tests). A nil now means time.Now.
func NewWithDeps(chainID uint64, factory common.Address, rd Reader, sub Submitter, now func() time.Time) *Service {
	if now == nil {
		now = time.Now
	}
	return &Service{chainID: chainID, factory: factory, rd: rd, sub: sub, now: now}
}

type chainReader struct{ c *chain.Client }

func (r chainReader) VaultOf(ctx context.Context, o common.Address) (common.Address, bool, error) {
	return r.c.VaultOf(ctx, o)
}

func (r chainReader) VaultOwner(ctx context.Context, v common.Address) (common.Address, error) {
	b, err := r.c.Vault(v)
	if err != nil {
		return common.Address{}, err
	}
	return b.Owner(&bind.CallOpts{Context: ctx})
}

func (r chainReader) TaskSessionKey(ctx context.Context, v common.Address, id common.Hash) (common.Address, error) {
	b, err := r.c.Vault(v)
	if err != nil {
		return common.Address{}, err
	}
	t, err := b.GetTask(&bind.CallOpts{Context: ctx}, id)
	if err != nil {
		return common.Address{}, err
	}
	return t.SessionKey, nil
}

// OwnerOpRequest is a signed owner operation. The vault is derived from Owner.
type OwnerOpRequest struct {
	Owner          common.Address
	Data           []byte
	Nonce          *big.Int
	Deadline       uint64
	Signature      []byte
	IdempotencyKey string
}

// SessionOpRequest is a session-key operation on Vault for TaskID.
type SessionOpRequest struct {
	Vault          common.Address
	TaskID         common.Hash
	Nonce          *big.Int
	Deadline       uint64
	Signature      []byte
	Action         Action
	IdempotencyKey string
}

// EnsureVault makes sure owner has a deployed vault. When it already exists the
// address is returned with a zero Result and nothing is submitted. A VaultExists
// revert (lost race) also counts as success and yields a zero Result. A
// previous attempt that is still in flight (or mined) is returned as is; one
// that was dropped or failed is retried under a fresh idempotency key.
func (s *Service) EnsureVault(ctx context.Context, owner common.Address) (common.Address, relayer.Result, error) {
	vault, deployed, err := s.rd.VaultOf(ctx, owner)
	if err != nil {
		return common.Address{}, relayer.Result{}, err
	}
	if deployed {
		return vault, relayer.Result{}, nil
	}
	data, err := factoryABI.Pack("createVault", owner)
	if err != nil {
		return common.Address{}, relayer.Result{}, fmt.Errorf("pack createVault: %w", err)
	}
	// Attempts are keyed createVault:<owner>, then :1, :2, ... An attempt that
	// is in flight, mined or lost to VaultExists is the answer; a dropped or
	// failed one must not lock the owner out, so the next key is tried.
	var res relayer.Result
	for n := 0; ; n++ {
		if n >= maxVaultAttempts {
			return common.Address{}, relayer.Result{}, fmt.Errorf("createVault: %d failed attempts for this owner", n)
		}
		key := "createVault:" + owner.Hex()
		if n > 0 {
			key += ":" + strconv.Itoa(n)
		}
		prev, err := s.sub.Lookup(ctx, key)
		if err == nil {
			if deadAttempt(prev) {
				continue
			}
			res = prev
			break
		}
		if !errors.Is(err, relayer.ErrNotFound) {
			return common.Address{}, relayer.Result{}, err
		}
		res, err = s.sub.Submit(ctx, relayer.Request{
			Kind: "createVault", Vault: vault, To: s.factory, Data: data, IdempotencyKey: key,
		})
		if err != nil {
			return common.Address{}, relayer.Result{}, err
		}
		break
	}
	if res.Status == relayer.StatusFailed {
		if res.ErrorName == "VaultExists" {
			return vault, relayer.Result{}, nil
		}
		return common.Address{}, res, fmt.Errorf("createVault failed: %s %s", res.ErrorName, res.ErrorDetail)
	}
	return vault, res, nil
}

// maxVaultAttempts bounds the createVault retry keys walked per owner.
const maxVaultAttempts = 1000

// deadAttempt reports a createVault row that ended without deploying the vault.
func deadAttempt(r relayer.Result) bool {
	return r.Status == relayer.StatusDropped || (r.Status == relayer.StatusFailed && r.ErrorName != "VaultExists")
}

// PrepareOwnerOp returns EIP-712 typed-data JSON (eth_signTypedData_v4 shape)
// for the owner to sign over data, with a fresh random nonce and a 10 minute deadline.
func (s *Service) PrepareOwnerOp(ctx context.Context, owner common.Address, data []byte) (json.RawMessage, *big.Int, uint64, error) {
	if _, err := checkOwnerData(data); err != nil {
		return nil, nil, 0, err
	}
	vault, _, err := s.rd.VaultOf(ctx, owner)
	if err != nil {
		return nil, nil, 0, err
	}
	var nb [16]byte
	if _, err := rand.Read(nb[:]); err != nil {
		return nil, nil, 0, fmt.Errorf("nonce: %w", err)
	}
	nonce := new(big.Int).SetBytes(nb[:])
	deadline := uint64(s.now().Add(prepareTTL).Unix())
	// Validates the inputs; the wallet recomputes the digest from the typed data.
	if _, err := eip712.OwnerOpDigest(eip712.VaultDomain(s.chainID, vault), data, nonce, deadline); err != nil {
		return nil, nil, 0, err
	}
	dataHash := crypto.Keccak256Hash(data)
	td := map[string]any{
		"types": map[string]any{
			"EIP712Domain": []map[string]string{
				{"name": "name", "type": "string"},
				{"name": "version", "type": "string"},
				{"name": "chainId", "type": "uint256"},
				{"name": "verifyingContract", "type": "address"},
			},
			"OwnerOp": []map[string]string{
				{"name": "dataHash", "type": "bytes32"},
				{"name": "nonce", "type": "uint256"},
				{"name": "deadline", "type": "uint64"},
			},
		},
		"primaryType": "OwnerOp",
		"domain": map[string]any{
			"name": "AgentVault", "version": "1", "chainId": s.chainID, "verifyingContract": vault.Hex(),
		},
		"message": map[string]any{
			"dataHash": dataHash.Hex(), "nonce": nonce.String(), "deadline": fmt.Sprint(deadline),
		},
	}
	raw, err := json.Marshal(td)
	if err != nil {
		return nil, nil, 0, err
	}
	return raw, nonce, deadline, nil
}

// RelayOwnerOp verifies the owner's signature locally and relays
// vault.executeOwnerOp(data, nonce, deadline, sig).
func (s *Service) RelayOwnerOp(ctx context.Context, req OwnerOpRequest) (relayer.Result, error) {
	meth, err := checkOwnerData(req.Data)
	if err != nil {
		return relayer.Result{}, err
	}
	if err := s.checkDeadline(req.Deadline); err != nil {
		return relayer.Result{}, err
	}
	vault, deployed, err := s.rd.VaultOf(ctx, req.Owner)
	if err != nil {
		return relayer.Result{}, err
	}
	if !deployed {
		return relayer.Result{}, ErrVaultNotDeployed
	}
	digest, err := eip712.OwnerOpDigest(eip712.VaultDomain(s.chainID, vault), req.Data, req.Nonce, req.Deadline)
	if err != nil {
		return relayer.Result{}, err
	}
	signer, err := eip712.Recover(digest, req.Signature)
	if err != nil {
		return relayer.Result{}, err
	}
	if signer != req.Owner {
		return relayer.Result{}, ErrBadSigner
	}
	calldata, err := vaultABI.Pack("executeOwnerOp", req.Data, req.Nonce, req.Deadline, req.Signature)
	if err != nil {
		return relayer.Result{}, fmt.Errorf("pack executeOwnerOp: %w", err)
	}
	return s.sub.Submit(ctx, relayer.Request{
		Kind: "ownerOp:" + meth.Name, Vault: vault, To: vault, Data: calldata, IdempotencyKey: req.IdempotencyKey,
	})
}

// RelaySessionOp verifies the task's session-key signature locally and relays the action.
func (s *Service) RelaySessionOp(ctx context.Context, req SessionOpRequest) (relayer.Result, error) {
	if req.Action == nil {
		return relayer.Result{}, ErrNoAction
	}
	if err := s.checkDeadline(req.Deadline); err != nil {
		return relayer.Result{}, err
	}
	if pc, ok := req.Action.(PayCart); ok && pc.Cart.TaskID != req.TaskID {
		return relayer.Result{}, ErrTaskMismatch
	}
	if err := s.verifyVault(ctx, req.Vault); err != nil {
		return relayer.Result{}, err
	}
	key, err := s.rd.TaskSessionKey(ctx, req.Vault, req.TaskID)
	if err != nil {
		return relayer.Result{}, fmt.Errorf("read task: %w", err)
	}
	if key == (common.Address{}) {
		return relayer.Result{}, ErrTaskNotFound
	}
	signer, err := SessionSigner(s.chainID, req)
	if err != nil {
		return relayer.Result{}, err
	}
	if signer != key {
		return relayer.Result{}, ErrBadSigner
	}
	auth := bindings.AgentVaultSessionAuth{
		TaskId: req.TaskID, Nonce: req.Nonce, Deadline: req.Deadline, Signature: req.Signature,
	}
	calldata, err := req.Action.Calldata(auth)
	if err != nil {
		return relayer.Result{}, err
	}
	return s.sub.Submit(ctx, relayer.Request{
		Kind: "sessionOp:" + req.Action.Name(), Vault: req.Vault, To: req.Vault, Data: calldata,
		IdempotencyKey: req.IdempotencyKey,
	})
}

// SessionSigner recovers the key that signed req's SessionOp digest (the EIP-712
// digest over taskId, the action hash, nonce and deadline in req.Vault's
// domain). It does no chain call; RelaySessionOp compares the result with the
// task's on-chain session key, and the HTTP layer uses it to key rate limits.
func SessionSigner(chainID uint64, req SessionOpRequest) (common.Address, error) {
	if req.Action == nil {
		return common.Address{}, ErrNoAction
	}
	dom := eip712.VaultDomain(chainID, req.Vault)
	ah, err := req.Action.Hash(dom)
	if err != nil {
		return common.Address{}, err
	}
	digest, err := eip712.SessionOpDigest(dom, req.TaskID, ah, req.Nonce, req.Deadline)
	if err != nil {
		return common.Address{}, err
	}
	return eip712.Recover(digest, req.Signature)
}

// verifyVault checks that vault is the factory's vault for the owner it reports.
func (s *Service) verifyVault(ctx context.Context, vault common.Address) error {
	owner, err := s.rd.VaultOwner(ctx, vault)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnknownVault, err)
	}
	want, deployed, err := s.rd.VaultOf(ctx, owner)
	if err != nil {
		return err
	}
	if !deployed || want != vault {
		return ErrUnknownVault
	}
	return nil
}

func (s *Service) checkDeadline(deadline uint64) error {
	now := uint64(s.now().Unix())
	if deadline < now {
		return ErrDeadlineExpired
	}
	if deadline > now+uint64(maxDeadline/time.Second) {
		return ErrDeadlineTooFar
	}
	return nil
}

// checkOwnerData enforces the allow-list and that the arguments decode.
func checkOwnerData(data []byte) (abi.Method, error) {
	if len(data) >= 4 && slices.Equal(data[:4], execSel) {
		return abi.Method{}, ErrNestedRelay
	}
	if len(data) < 4 {
		return abi.Method{}, ErrSelectorNotAllowed
	}
	m, ok := allowed[[4]byte(data[:4])]
	if !ok {
		return abi.Method{}, ErrSelectorNotAllowed
	}
	args, err := m.Inputs.Unpack(data[4:])
	if err != nil {
		return abi.Method{}, fmt.Errorf("vaultops: malformed %s arguments: %w", m.Name, err)
	}
	if m.Name == "createTask" {
		in, ok := abi.ConvertType(args[0], new(bindings.VaultTypesIntent)).(*bindings.VaultTypesIntent)
		if !ok {
			return abi.Method{}, fmt.Errorf("vaultops: malformed %s arguments", m.Name)
		}
		if len(in.Merchants) > MaxMerchants {
			return abi.Method{}, ErrTooManyMerchants
		}
	}
	return m, nil
}

func checkU128(field string, v *big.Int) error {
	switch {
	case v == nil:
		return fmt.Errorf("%s: %w", field, eip712.ErrNilAmount)
	case v.Sign() < 0:
		return fmt.Errorf("%s: %w", field, eip712.ErrNegativeAmount)
	case v.Cmp(maxUint128) > 0:
		return fmt.Errorf("%s: %w", field, eip712.ErrAmountOverflow)
	}
	return nil
}

func checkU256(field string, v *big.Int) error {
	if v == nil {
		return fmt.Errorf("%s: %w", field, eip712.ErrNilAmount)
	}
	if v.Sign() < 0 {
		return fmt.Errorf("%s: %w", field, eip712.ErrNegativeAmount)
	}
	if v.BitLen() > 256 {
		return fmt.Errorf("%s: %w", field, eip712.ErrAmountOverflow)
	}
	return nil
}

func pack(name string, args ...any) ([]byte, error) {
	b, err := vaultABI.Pack(name, args...)
	if err != nil {
		return nil, fmt.Errorf("pack %s: %w", name, err)
	}
	return b, nil
}

// SetRules builds setRules calldata.
func SetRules(dailyLimit, autoApproveThreshold *big.Int, paused bool) ([]byte, error) {
	if err := checkU128("dailyLimit", dailyLimit); err != nil {
		return nil, err
	}
	if err := checkU128("autoApproveThreshold", autoApproveThreshold); err != nil {
		return nil, err
	}
	return pack("setRules", bindings.VaultTypesRules{
		DailyLimit: dailyLimit, AutoApproveThreshold: autoApproveThreshold, Paused: paused,
	})
}

// SetPayee builds setPayee calldata.
func SetPayee(payee common.Address, allowed bool) ([]byte, error) {
	return pack("setPayee", payee, allowed)
}

// SetPaused builds setPaused calldata.
func SetPaused(paused bool) ([]byte, error) { return pack("setPaused", paused) }

// Withdraw builds withdraw calldata.
func Withdraw(to common.Address, amount *big.Int) ([]byte, error) {
	if err := checkU128("amount", amount); err != nil {
		return nil, err
	}
	return pack("withdraw", to, amount)
}

// CreateTask builds createTask calldata.
func CreateTask(in eip712.Intent) ([]byte, error) {
	if _, err := eip712.IntentStructHash(in); err != nil { // validates the amounts
		return nil, err
	}
	if len(in.Merchants) > MaxMerchants {
		return nil, ErrTooManyMerchants
	}
	merchants := in.Merchants
	if merchants == nil {
		merchants = []common.Address{}
	}
	return pack("createTask", bindings.VaultTypesIntent{
		TaskId: in.TaskID, SessionKey: in.SessionKey, Budget: in.Budget, HotAllowance: in.HotAllowance,
		Expiry: in.Expiry, Merchants: merchants, MaxPerPurchase: in.MaxPerPurchase, ConstraintsHash: in.ConstraintsHash,
	})
}

// RevokeTask builds revokeTask calldata.
func RevokeTask(taskID common.Hash) ([]byte, error) { return pack("revokeTask", taskID) }

// CloseTask builds closeTask calldata.
func CloseTask(taskID common.Hash) ([]byte, error) { return pack("closeTask", taskID) }

// RequestCloseChannel builds requestCloseChannel calldata.
func RequestCloseChannel(channelID common.Hash) ([]byte, error) {
	return pack("requestCloseChannel", channelID)
}

// Approve builds approve calldata.
func Approve(id *big.Int) ([]byte, error) {
	if err := checkU256("id", id); err != nil {
		return nil, err
	}
	return pack("approve", id)
}

// Reject builds reject calldata.
func Reject(id *big.Int) ([]byte, error) {
	if err := checkU256("id", id); err != nil {
		return nil, err
	}
	return pack("reject", id)
}

// ConfirmOrder builds confirmOrder calldata.
func ConfirmOrder(orderKey common.Hash) ([]byte, error) { return pack("confirmOrder", orderKey) }

// DisputeOrder builds disputeOrder calldata.
func DisputeOrder(orderKey common.Hash) ([]byte, error) { return pack("disputeOrder", orderKey) }

// Action is a session-key vault action.
type Action interface {
	// Name is the vault function name (used in the relay Kind).
	Name() string
	// Hash is the actionHash the session key signs; dom is the vault's domain.
	Hash(dom eip712.Domain) (common.Hash, error)
	// Calldata builds the vault call carrying auth.
	Calldata(auth bindings.AgentVaultSessionAuth) ([]byte, error)
}

// OpenChannel opens a payment channel to Payee.
type OpenChannel struct {
	Payee   common.Address
	Deposit *big.Int
	Salt    common.Hash
}

// Name implements Action.
func (OpenChannel) Name() string { return "openChannel" }

// Hash implements Action.
func (a OpenChannel) Hash(eip712.Domain) (common.Hash, error) {
	return eip712.ActionOpenChannel(a.Payee, a.Deposit, a.Salt)
}

// Calldata implements Action.
func (a OpenChannel) Calldata(auth bindings.AgentVaultSessionAuth) ([]byte, error) {
	if err := checkU128("deposit", a.Deposit); err != nil {
		return nil, err
	}
	return pack("openChannel", auth, a.Payee, a.Deposit, a.Salt)
}

// TopUpChannel adds funds to a channel.
type TopUpChannel struct {
	ChannelID common.Hash
	Amount    *big.Int
}

// Name implements Action.
func (TopUpChannel) Name() string { return "topUpChannel" }

// Hash implements Action.
func (a TopUpChannel) Hash(eip712.Domain) (common.Hash, error) {
	return eip712.ActionTopUpChannel(a.ChannelID, a.Amount)
}

// Calldata implements Action.
func (a TopUpChannel) Calldata(auth bindings.AgentVaultSessionAuth) ([]byte, error) {
	if err := checkU128("amount", a.Amount); err != nil {
		return nil, err
	}
	return pack("topUpChannel", auth, a.ChannelID, a.Amount)
}

// FundHot moves funds into the task's hot allowance.
type FundHot struct{ Amount *big.Int }

// Name implements Action.
func (FundHot) Name() string { return "fundHot" }

// Hash implements Action.
func (a FundHot) Hash(eip712.Domain) (common.Hash, error) { return eip712.ActionFundHot(a.Amount) }

// Calldata implements Action.
func (a FundHot) Calldata(auth bindings.AgentVaultSessionAuth) ([]byte, error) {
	if err := checkU128("amount", a.Amount); err != nil {
		return nil, err
	}
	return pack("fundHot", auth, a.Amount)
}

// PayCart pays a merchant-signed cart.
type PayCart struct {
	Cart        eip712.Cart
	MerchantSig []byte
}

// Name implements Action.
func (PayCart) Name() string { return "payCart" }

// Hash implements Action.
func (a PayCart) Hash(dom eip712.Domain) (common.Hash, error) {
	d, err := eip712.CartDigest(dom, a.Cart)
	if err != nil {
		return common.Hash{}, err
	}
	return eip712.ActionPayCart(d), nil
}

// Calldata implements Action.
func (a PayCart) Calldata(auth bindings.AgentVaultSessionAuth) ([]byte, error) {
	if err := checkU128("cart.amount", a.Cart.Amount); err != nil {
		return nil, err
	}
	c := a.Cart
	return pack("payCart", auth, bindings.VaultTypesCart{
		TaskId: c.TaskID, IntentHash: c.IntentHash, OrderId: c.OrderID, Merchant: c.Merchant,
		Amount: c.Amount, ItemsHash: c.ItemsHash, FulfillBy: c.FulfillBy, Expiry: c.Expiry,
	}, a.MerchantSig)
}
