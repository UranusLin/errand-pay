package vaultops_test

import (
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/chain/bindings"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

const chainID = 44005

var (
	factoryAddr = common.HexToAddress("0xFac7000000000000000000000000000000000001")
	fixedNow    = time.Unix(1_800_000_000, 0)
)

// fakeRelayer answers every new Submit with res and remembers it under the
// idempotency key; a repeated key returns the remembered row (like the relayer).
type fakeRelayer struct {
	reqs  []relayer.Request
	res   relayer.Result
	byKey map[string]relayer.Result
}

func (f *fakeRelayer) Submit(_ context.Context, r relayer.Request) (relayer.Result, error) {
	f.reqs = append(f.reqs, r)
	if r.IdempotencyKey != "" {
		if f.byKey == nil {
			f.byKey = map[string]relayer.Result{}
		}
		if prev, ok := f.byKey[r.IdempotencyKey]; ok {
			return prev, nil
		}
		f.byKey[r.IdempotencyKey] = f.res
	}
	return f.res, nil
}

func (f *fakeRelayer) Lookup(_ context.Context, key string) (relayer.Result, error) {
	if res, ok := f.byKey[key]; ok {
		return res, nil
	}
	return relayer.Result{}, relayer.ErrNotFound
}

type fakeChain struct {
	vaults   map[common.Address]common.Address // owner -> vault
	deployed map[common.Address]bool           // owner -> deployed
	owners   map[common.Address]common.Address // vault -> owner() (what the vault contract claims)
	tasks    map[common.Hash]common.Address    // taskId -> session key
}

func (f *fakeChain) VaultOf(_ context.Context, o common.Address) (common.Address, bool, error) {
	return f.vaults[o], f.deployed[o], nil
}

func (f *fakeChain) VaultOwner(_ context.Context, v common.Address) (common.Address, error) {
	o, ok := f.owners[v]
	if !ok {
		return common.Address{}, errors.New("no code")
	}
	return o, nil
}

func (f *fakeChain) TaskSessionKey(_ context.Context, _ common.Address, id common.Hash) (common.Address, error) {
	return f.tasks[id], nil
}

type env struct {
	svc      *vaultops.Service
	rel      *fakeRelayer
	ch       *fakeChain
	ownerKey *ecdsa.PrivateKey
	owner    common.Address
	vault    common.Address
	sessKey  *ecdsa.PrivateKey
	taskID   common.Hash
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ownerKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	sessKey, err := crypto.GenerateKey()
	require.NoError(t, err)
	owner := crypto.PubkeyToAddress(ownerKey.PublicKey)
	vault := common.HexToAddress("0xA000000000000000000000000000000000000001")
	taskID := common.HexToHash("0x7a5c")
	ch := &fakeChain{
		vaults:   map[common.Address]common.Address{owner: vault},
		deployed: map[common.Address]bool{owner: true},
		owners:   map[common.Address]common.Address{vault: owner},
		tasks:    map[common.Hash]common.Address{taskID: crypto.PubkeyToAddress(sessKey.PublicKey)},
	}
	rel := &fakeRelayer{res: relayer.Result{Status: relayer.StatusQueued}}
	svc := vaultops.NewWithDeps(chainID, factoryAddr, ch, rel, func() time.Time { return fixedNow })
	return &env{svc, rel, ch, ownerKey, owner, vault, sessKey, taskID}
}

func (e *env) signOwner(t *testing.T, key *ecdsa.PrivateKey, data []byte, nonce *big.Int, deadline uint64) []byte {
	t.Helper()
	d, err := eip712.OwnerOpDigest(eip712.VaultDomain(chainID, e.vault), data, nonce, deadline)
	require.NoError(t, err)
	sig, err := eip712.Sign(d, key)
	require.NoError(t, err)
	return sig
}

func (e *env) ownerReq(t *testing.T, key *ecdsa.PrivateKey, data []byte, deadline uint64) vaultops.OwnerOpRequest {
	nonce := big.NewInt(77)
	return vaultops.OwnerOpRequest{
		Owner: e.owner, Data: data, Nonce: nonce, Deadline: deadline,
		Signature: e.signOwner(t, key, data, nonce, deadline), IdempotencyKey: "k1",
	}
}

func dl(d time.Duration) uint64 { return uint64(fixedNow.Add(d).Unix()) }

func TestRelayOwnerOp_ok(t *testing.T) {
	e := newEnv(t)
	data, err := vaultops.SetPaused(true)
	require.NoError(t, err)
	res, err := e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, e.ownerKey, data, dl(5*time.Minute)))
	require.NoError(t, err)
	require.Equal(t, relayer.StatusQueued, res.Status)
	require.Len(t, e.rel.reqs, 1)
	r := e.rel.reqs[0]
	require.Equal(t, "ownerOp:setPaused", r.Kind)
	require.Equal(t, e.vault, r.To)
	require.Equal(t, e.vault, r.Vault)
	require.Equal(t, "k1", r.IdempotencyKey)
	// calldata is executeOwnerOp(data, nonce, deadline, sig)
	a, err := bindings.AgentVaultMetaData.GetAbi()
	require.NoError(t, err)
	m := a.Methods["executeOwnerOp"]
	require.Equal(t, m.ID, r.Data[:4])
	args, err := m.Inputs.Unpack(r.Data[4:])
	require.NoError(t, err)
	require.Equal(t, data, args[0])
	require.Equal(t, big.NewInt(77), args[1])
}

func TestRelayOwnerOp_wrongSigner(t *testing.T) {
	e := newEnv(t)
	other, err := crypto.GenerateKey()
	require.NoError(t, err)
	data, _ := vaultops.SetPaused(true)
	_, err = e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, other, data, dl(time.Minute)))
	require.ErrorIs(t, err, vaultops.ErrBadSigner)
	require.Empty(t, e.rel.reqs)
}

func TestRelayOwnerOp_malformedSignature(t *testing.T) {
	e := newEnv(t)
	data, _ := vaultops.SetPaused(true)
	req := e.ownerReq(t, e.ownerKey, data, dl(time.Minute))
	req.Signature = req.Signature[:64]
	_, err := e.svc.RelayOwnerOp(context.Background(), req)
	require.ErrorIs(t, err, eip712.ErrSigLength)
	require.Empty(t, e.rel.reqs)
}

func TestRelayOwnerOp_selectorNotAllowed(t *testing.T) {
	e := newEnv(t)
	a, _ := bindings.AgentVaultMetaData.GetAbi()
	for _, data := range [][]byte{
		a.Methods["withdrawChannel"].ID,                           // a real vault fn, not allow-listed
		crypto.Keccak256([]byte("transfer(address,uint256)"))[:4], // foreign selector
		{0x01, 0x02}, // too short
		nil,
	} {
		_, err := e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, e.ownerKey, data, dl(time.Minute)))
		require.ErrorIs(t, err, vaultops.ErrSelectorNotAllowed)
	}
	require.Empty(t, e.rel.reqs)
}

func TestRelayOwnerOp_nestedRelayRejected(t *testing.T) {
	e := newEnv(t)
	a, _ := bindings.AgentVaultMetaData.GetAbi()
	data := append(append([]byte{}, a.Methods["executeOwnerOp"].ID...), make([]byte, 128)...)
	_, err := e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, e.ownerKey, data, dl(time.Minute)))
	require.ErrorIs(t, err, vaultops.ErrNestedRelay)
	require.Empty(t, e.rel.reqs)
}

func TestRelayOwnerOp_deadlines(t *testing.T) {
	e := newEnv(t)
	data, _ := vaultops.SetPaused(true)
	_, err := e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, e.ownerKey, data, dl(61*time.Minute)))
	require.ErrorIs(t, err, vaultops.ErrDeadlineTooFar)
	_, err = e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, e.ownerKey, data, dl(-time.Second)))
	require.ErrorIs(t, err, vaultops.ErrDeadlineExpired)
	require.Empty(t, e.rel.reqs)
	_, err = e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, e.ownerKey, data, dl(time.Hour)))
	require.NoError(t, err) // exactly 1h is allowed
}

func TestRelayOwnerOp_vaultNotDeployed(t *testing.T) {
	e := newEnv(t)
	e.ch.deployed[e.owner] = false
	data, _ := vaultops.SetPaused(true)
	_, err := e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, e.ownerKey, data, dl(time.Minute)))
	require.ErrorIs(t, err, vaultops.ErrVaultNotDeployed)
	require.Empty(t, e.rel.reqs)
}

func TestRelayOwnerOp_badNonce(t *testing.T) {
	e := newEnv(t)
	data, _ := vaultops.SetPaused(true)
	req := e.ownerReq(t, e.ownerKey, data, dl(time.Minute))
	req.Nonce = big.NewInt(-1)
	_, err := e.svc.RelayOwnerOp(context.Background(), req)
	require.ErrorIs(t, err, eip712.ErrNegativeAmount)
	req.Nonce = nil
	_, err = e.svc.RelayOwnerOp(context.Background(), req)
	require.ErrorIs(t, err, eip712.ErrNilAmount)
}

func TestPrepareOwnerOp_typedDataDigestMatches(t *testing.T) {
	e := newEnv(t)
	data, err := vaultops.Withdraw(common.HexToAddress("0xbeef"), big.NewInt(5_000_000))
	require.NoError(t, err)
	raw, nonce, deadline, err := e.svc.PrepareOwnerOp(context.Background(), e.owner, data)
	require.NoError(t, err)
	require.Equal(t, dl(10*time.Minute), deadline)
	require.Positive(t, nonce.Sign())
	require.LessOrEqual(t, nonce.BitLen(), 128)

	var td apitypes.TypedData
	require.NoError(t, json.Unmarshal(raw, &td))
	require.Equal(t, "OwnerOp", td.PrimaryType)
	require.Contains(t, td.Types, "EIP712Domain")
	got, _, err := apitypes.TypedDataAndHash(td)
	require.NoError(t, err)

	want, err := eip712.OwnerOpDigest(eip712.VaultDomain(chainID, e.vault), data, nonce, deadline)
	require.NoError(t, err)
	require.Equal(t, want[:], got)

	// chainId is a JSON number, per wallet convention
	var generic struct {
		Domain struct {
			ChainID json.Number `json:"chainId"`
		} `json:"domain"`
	}
	require.NoError(t, json.Unmarshal(raw, &generic))
	require.Equal(t, "44005", generic.Domain.ChainID.String())

	// two calls give different nonces
	_, nonce2, _, err := e.svc.PrepareOwnerOp(context.Background(), e.owner, data)
	require.NoError(t, err)
	require.NotEqual(t, nonce, nonce2)
}

func TestPrepareOwnerOp_rejectsBadData(t *testing.T) {
	e := newEnv(t)
	_, _, _, err := e.svc.PrepareOwnerOp(context.Background(), e.owner, []byte{1, 2, 3, 4})
	require.ErrorIs(t, err, vaultops.ErrSelectorNotAllowed)
}

func (e *env) sessionReq(t *testing.T, key *ecdsa.PrivateKey, act vaultops.Action, deadline uint64) vaultops.SessionOpRequest {
	t.Helper()
	nonce := big.NewInt(9)
	h, err := act.Hash(eip712.VaultDomain(chainID, e.vault))
	require.NoError(t, err)
	d, err := eip712.SessionOpDigest(eip712.VaultDomain(chainID, e.vault), e.taskID, h, nonce, deadline)
	require.NoError(t, err)
	sig, err := eip712.Sign(d, key)
	require.NoError(t, err)
	return vaultops.SessionOpRequest{
		Vault: e.vault, TaskID: e.taskID, Nonce: nonce, Deadline: deadline, Signature: sig,
		Action: act, IdempotencyKey: "s1",
	}
}

func TestRelaySessionOp_ok(t *testing.T) {
	e := newEnv(t)
	act := vaultops.FundHot{Amount: big.NewInt(1000)}
	res, err := e.svc.RelaySessionOp(context.Background(), e.sessionReq(t, e.sessKey, act, dl(time.Minute)))
	require.NoError(t, err)
	require.Equal(t, relayer.StatusQueued, res.Status)
	require.Len(t, e.rel.reqs, 1)
	r := e.rel.reqs[0]
	require.Equal(t, "sessionOp:fundHot", r.Kind)
	require.Equal(t, e.vault, r.To)
	require.Equal(t, "s1", r.IdempotencyKey)
}

func TestRelaySessionOp_wrongSigner(t *testing.T) {
	e := newEnv(t)
	other, _ := crypto.GenerateKey()
	act := vaultops.FundHot{Amount: big.NewInt(1000)}
	_, err := e.svc.RelaySessionOp(context.Background(), e.sessionReq(t, other, act, dl(time.Minute)))
	require.ErrorIs(t, err, vaultops.ErrBadSigner)
	require.Empty(t, e.rel.reqs)
}

func TestRelaySessionOp_signatureForDifferentAction(t *testing.T) {
	e := newEnv(t)
	req := e.sessionReq(t, e.sessKey, vaultops.FundHot{Amount: big.NewInt(1000)}, dl(time.Minute))
	req.Action = vaultops.FundHot{Amount: big.NewInt(999999)} // swapped after signing
	_, err := e.svc.RelaySessionOp(context.Background(), req)
	require.ErrorIs(t, err, vaultops.ErrBadSigner)
	require.Empty(t, e.rel.reqs)
}

func TestRelaySessionOp_vaultNotFromFactory(t *testing.T) {
	e := newEnv(t)
	rogue := common.HexToAddress("0xBAD0000000000000000000000000000000000001")
	// rogue contract claims our owner, but the factory maps owner -> real vault
	e.ch.owners[rogue] = e.owner
	act := vaultops.FundHot{Amount: big.NewInt(1)}
	req := e.sessionReq(t, e.sessKey, act, dl(time.Minute))
	req.Vault = rogue
	_, err := e.svc.RelaySessionOp(context.Background(), req)
	require.ErrorIs(t, err, vaultops.ErrUnknownVault)

	// address with no code at all
	req.Vault = common.HexToAddress("0xdead")
	_, err = e.svc.RelaySessionOp(context.Background(), req)
	require.ErrorIs(t, err, vaultops.ErrUnknownVault)
	require.Empty(t, e.rel.reqs)
}

func TestRelaySessionOp_unknownTask(t *testing.T) {
	e := newEnv(t)
	act := vaultops.FundHot{Amount: big.NewInt(1)}
	req := e.sessionReq(t, e.sessKey, act, dl(time.Minute))
	delete(e.ch.tasks, e.taskID)
	_, err := e.svc.RelaySessionOp(context.Background(), req)
	require.ErrorIs(t, err, vaultops.ErrTaskNotFound)
	require.Empty(t, e.rel.reqs)
}

func TestRelaySessionOp_deadlines(t *testing.T) {
	e := newEnv(t)
	act := vaultops.FundHot{Amount: big.NewInt(1)}
	_, err := e.svc.RelaySessionOp(context.Background(), e.sessionReq(t, e.sessKey, act, dl(-time.Second)))
	require.ErrorIs(t, err, vaultops.ErrDeadlineExpired)
	_, err = e.svc.RelaySessionOp(context.Background(), e.sessionReq(t, e.sessKey, act, dl(2*time.Hour)))
	require.ErrorIs(t, err, vaultops.ErrDeadlineTooFar)
	require.Empty(t, e.rel.reqs)
}

func TestRelaySessionOp_nilAction(t *testing.T) {
	e := newEnv(t)
	_, err := e.svc.RelaySessionOp(context.Background(), vaultops.SessionOpRequest{
		Vault: e.vault, TaskID: e.taskID, Nonce: big.NewInt(1), Deadline: dl(time.Minute),
	})
	require.ErrorIs(t, err, vaultops.ErrNoAction)
}

func TestRelaySessionOp_payCartTaskMismatch(t *testing.T) {
	e := newEnv(t)
	act := vaultops.PayCart{Cart: eip712.Cart{
		TaskID: common.HexToHash("0x99"), Amount: big.NewInt(1),
	}, MerchantSig: make([]byte, 65)}
	_, err := e.svc.RelaySessionOp(context.Background(), e.sessionReq(t, e.sessKey, act, dl(time.Minute)))
	require.ErrorIs(t, err, vaultops.ErrTaskMismatch)
	require.Empty(t, e.rel.reqs)
}

func TestEnsureVault(t *testing.T) {
	e := newEnv(t)
	// already deployed: no submit
	v, res, err := e.svc.EnsureVault(context.Background(), e.owner)
	require.NoError(t, err)
	require.Equal(t, e.vault, v)
	require.Equal(t, relayer.Result{}, res)
	require.Empty(t, e.rel.reqs)

	// not deployed: submit createVault(owner) to the factory
	e.ch.deployed[e.owner] = false
	e.rel.res = relayer.Result{Status: relayer.StatusQueued}
	v, res, err = e.svc.EnsureVault(context.Background(), e.owner)
	require.NoError(t, err)
	require.Equal(t, e.vault, v)
	require.Equal(t, relayer.StatusQueued, res.Status)
	require.Len(t, e.rel.reqs, 1)
	r := e.rel.reqs[0]
	require.Equal(t, "createVault", r.Kind)
	require.Equal(t, factoryAddr, r.To)
	fa, _ := bindings.AgentVaultFactoryMetaData.GetAbi()
	require.Equal(t, fa.Methods["createVault"].ID, r.Data[:4])
	args, err := fa.Methods["createVault"].Inputs.Unpack(r.Data[4:])
	require.NoError(t, err)
	require.Equal(t, e.owner, args[0])
}

func TestEnsureVault_vaultExistsRevertIsSuccess(t *testing.T) {
	e := newEnv(t)
	e.ch.deployed[e.owner] = false
	e.rel.res = relayer.Result{Status: relayer.StatusFailed, ErrorName: "VaultExists"}
	v, _, err := e.svc.EnsureVault(context.Background(), e.owner)
	require.NoError(t, err)
	require.Equal(t, e.vault, v)

	e = newEnv(t)
	e.ch.deployed[e.owner] = false
	e.rel.res = relayer.Result{Status: relayer.StatusFailed, ErrorName: "Other"}
	_, _, err = e.svc.EnsureVault(context.Background(), e.owner)
	require.Error(t, err)
}

func TestEnsureVault_deadAttemptIsRetriedUnderFreshKey(t *testing.T) {
	for _, dead := range []relayer.Result{
		{ID: uuid.New(), Status: relayer.StatusDropped},
		{ID: uuid.New(), Status: relayer.StatusFailed, ErrorName: "Other"},
	} {
		t.Run(dead.Status, func(t *testing.T) {
			e := newEnv(t)
			e.ch.deployed[e.owner] = false
			base := "createVault:" + e.owner.Hex()
			e.rel.byKey = map[string]relayer.Result{base: dead}

			fresh := relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}
			e.rel.res = fresh
			_, res, err := e.svc.EnsureVault(context.Background(), e.owner)
			require.NoError(t, err)
			require.Equal(t, fresh.ID, res.ID)
			require.Len(t, e.rel.reqs, 1)
			require.Equal(t, base+":1", e.rel.reqs[0].IdempotencyKey)

			// The fresh attempt is in flight: a repeat returns it, nothing new.
			e.rel.res = relayer.Result{ID: uuid.New(), Status: relayer.StatusQueued}
			_, res, err = e.svc.EnsureVault(context.Background(), e.owner)
			require.NoError(t, err)
			require.Equal(t, fresh.ID, res.ID)
			require.Len(t, e.rel.reqs, 1)

			// It dies too: the next call moves on to key :2.
			e.rel.byKey[base+":1"] = relayer.Result{ID: fresh.ID, Status: relayer.StatusDropped}
			_, res, err = e.svc.EnsureVault(context.Background(), e.owner)
			require.NoError(t, err)
			require.Equal(t, e.rel.res.ID, res.ID)
			require.Equal(t, base+":2", e.rel.reqs[len(e.rel.reqs)-1].IdempotencyKey)
		})
	}
}

func TestEnsureVault_inFlightAttemptIsReturned(t *testing.T) {
	e := newEnv(t)
	e.ch.deployed[e.owner] = false
	first := relayer.Result{ID: uuid.New(), Status: relayer.StatusSent}
	e.rel.byKey = map[string]relayer.Result{"createVault:" + e.owner.Hex(): first}
	_, res, err := e.svc.EnsureVault(context.Background(), e.owner)
	require.NoError(t, err)
	require.Equal(t, first.ID, res.ID)
	require.Empty(t, e.rel.reqs)
}

func unpack(t *testing.T, name string, data []byte) []any {
	t.Helper()
	a, err := bindings.AgentVaultMetaData.GetAbi()
	require.NoError(t, err)
	m, ok := a.Methods[name]
	require.True(t, ok, name)
	require.Equal(t, m.ID, data[:4])
	args, err := abi.Arguments(m.Inputs).Unpack(data[4:])
	require.NoError(t, err)
	return args
}

func TestActionHashes_matchVectors(t *testing.T) {
	dom := eip712.VaultDomain(chainID, common.HexToAddress("0xA1"))
	auth := bindings.AgentVaultSessionAuth{TaskId: common.HexToHash("0x11"), Nonce: big.NewInt(3), Deadline: 123, Signature: make([]byte, 65)}
	payee, salt, chID := common.HexToAddress("0xbee"), common.HexToHash("0x5a17"), common.HexToHash("0xc4")
	cart := eip712.Cart{
		TaskID: common.HexToHash("0x11"), IntentHash: common.HexToHash("0x22"), OrderID: common.HexToHash("0x33"),
		Merchant: common.HexToAddress("0xabc"), Amount: big.NewInt(4200), ItemsHash: common.HexToHash("0x44"), FulfillBy: 10, Expiry: 20,
	}
	msig := []byte{1, 2, 3}

	wantOpen, _ := eip712.ActionOpenChannel(payee, big.NewInt(7), salt)
	wantTop, _ := eip712.ActionTopUpChannel(chID, big.NewInt(8))
	wantHot, _ := eip712.ActionFundHot(big.NewInt(9))
	cd, _ := eip712.CartDigest(dom, cart)
	wantPay := eip712.ActionPayCart(cd)

	cases := []struct {
		act    vaultops.Action
		name   string
		want   common.Hash
		verify func(args []any)
	}{
		{vaultops.OpenChannel{Payee: payee, Deposit: big.NewInt(7), Salt: salt}, "openChannel", wantOpen, func(a []any) {
			require.Equal(t, payee, a[1])
			require.Equal(t, big.NewInt(7), a[2])
			require.Equal(t, [32]byte(salt), a[3])
		}},
		{vaultops.TopUpChannel{ChannelID: chID, Amount: big.NewInt(8)}, "topUpChannel", wantTop, func(a []any) {
			require.Equal(t, [32]byte(chID), a[1])
			require.Equal(t, big.NewInt(8), a[2])
		}},
		{vaultops.FundHot{Amount: big.NewInt(9)}, "fundHot", wantHot, func(a []any) {
			require.Equal(t, big.NewInt(9), a[1])
		}},
		{vaultops.PayCart{Cart: cart, MerchantSig: msig}, "payCart", wantPay, func(a []any) {
			c := abi.ConvertType(a[1], new(bindings.VaultTypesCart)).(*bindings.VaultTypesCart)
			require.Equal(t, [32]byte(cart.OrderID), c.OrderId)
			require.Equal(t, cart.Merchant, c.Merchant)
			require.Equal(t, big.NewInt(4200), c.Amount)
			require.Equal(t, uint64(20), c.Expiry)
			require.Equal(t, msig, a[2])
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, err := c.act.Hash(dom)
			require.NoError(t, err)
			require.Equal(t, c.want, h)
			require.Equal(t, c.name, c.act.Name())
			data, err := c.act.Calldata(auth)
			require.NoError(t, err)
			args := unpack(t, c.name, data)
			got := abi.ConvertType(args[0], new(bindings.AgentVaultSessionAuth)).(*bindings.AgentVaultSessionAuth)
			require.Equal(t, auth, *got)
			c.verify(args)
		})
	}
}

func TestActions_rejectBadAmounts(t *testing.T) {
	dom := eip712.VaultDomain(chainID, common.HexToAddress("0xA1"))
	tooBig := new(big.Int).Lsh(big.NewInt(1), 128)
	for _, a := range []vaultops.Action{
		vaultops.FundHot{},
		vaultops.FundHot{Amount: big.NewInt(-1)},
		vaultops.FundHot{Amount: tooBig},
		vaultops.OpenChannel{Deposit: tooBig},
		vaultops.TopUpChannel{Amount: tooBig},
		vaultops.PayCart{Cart: eip712.Cart{Amount: tooBig}},
	} {
		_, err := a.Hash(dom)
		require.Error(t, err)
		_, err = a.Calldata(bindings.AgentVaultSessionAuth{Nonce: big.NewInt(1)})
		require.Error(t, err)
	}
}

func TestOwnerOpBuilders_roundTripAndAllowList(t *testing.T) {
	h := common.HexToHash("0xabc123")
	to := common.HexToAddress("0xfeed")
	intent := eip712.Intent{
		TaskID: h, SessionKey: to, Budget: big.NewInt(100), HotAllowance: big.NewInt(10), Expiry: 999,
		Merchants: []common.Address{to}, MaxPerPurchase: big.NewInt(5), ConstraintsHash: h,
	}
	type tc struct {
		name  string
		build func() ([]byte, error)
		check func(a []any)
	}
	cases := []tc{
		{"setRules", func() ([]byte, error) { return vaultops.SetRules(big.NewInt(1), big.NewInt(2), true) }, func(a []any) {
			r := abi.ConvertType(a[0], new(bindings.VaultTypesRules)).(*bindings.VaultTypesRules)
			require.Equal(t, big.NewInt(1), r.DailyLimit)
			require.Equal(t, big.NewInt(2), r.AutoApproveThreshold)
			require.True(t, r.Paused)
		}},
		{"setPayee", func() ([]byte, error) { return vaultops.SetPayee(to, true) }, func(a []any) { require.Equal(t, to, a[0]); require.Equal(t, true, a[1]) }},
		{"setPaused", func() ([]byte, error) { return vaultops.SetPaused(true) }, func(a []any) { require.Equal(t, true, a[0]) }},
		{"withdraw", func() ([]byte, error) { return vaultops.Withdraw(to, big.NewInt(3)) }, func(a []any) { require.Equal(t, to, a[0]); require.Equal(t, big.NewInt(3), a[1]) }},
		{"createTask", func() ([]byte, error) { return vaultops.CreateTask(intent) }, func(a []any) {
			i := abi.ConvertType(a[0], new(bindings.VaultTypesIntent)).(*bindings.VaultTypesIntent)
			require.Equal(t, [32]byte(h), i.TaskId)
			require.Equal(t, to, i.SessionKey)
			require.Equal(t, []common.Address{to}, i.Merchants)
			require.Equal(t, uint64(999), i.Expiry)
		}},
		{"revokeTask", func() ([]byte, error) { return vaultops.RevokeTask(h) }, func(a []any) { require.Equal(t, [32]byte(h), a[0]) }},
		{"closeTask", func() ([]byte, error) { return vaultops.CloseTask(h) }, func(a []any) { require.Equal(t, [32]byte(h), a[0]) }},
		{"requestCloseChannel", func() ([]byte, error) { return vaultops.RequestCloseChannel(h) }, func(a []any) { require.Equal(t, [32]byte(h), a[0]) }},
		{"approve", func() ([]byte, error) { return vaultops.Approve(big.NewInt(4)) }, func(a []any) { require.Equal(t, big.NewInt(4), a[0]) }},
		{"reject", func() ([]byte, error) { return vaultops.Reject(big.NewInt(5)) }, func(a []any) { require.Equal(t, big.NewInt(5), a[0]) }},
		{"confirmOrder", func() ([]byte, error) { return vaultops.ConfirmOrder(h) }, func(a []any) { require.Equal(t, [32]byte(h), a[0]) }},
		{"disputeOrder", func() ([]byte, error) { return vaultops.DisputeOrder(h) }, func(a []any) { require.Equal(t, [32]byte(h), a[0]) }},
	}
	require.Len(t, vaultops.OwnerOpNames, len(cases))
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.Contains(t, vaultops.OwnerOpNames, c.name)
			data, err := c.build()
			require.NoError(t, err)
			c.check(unpack(t, c.name, data))
		})
	}
	_, err := vaultops.Withdraw(to, new(big.Int).Lsh(big.NewInt(1), 128))
	require.Error(t, err)
	_, err = vaultops.SetRules(big.NewInt(-1), big.NewInt(0), false)
	require.Error(t, err)
	_, err = vaultops.Approve(nil)
	require.Error(t, err)
}

// rawCreateTask packs createTask with n merchants directly through the ABI,
// bypassing the CreateTask builder (as an owner posting raw data would).
func rawCreateTask(t *testing.T, n int) []byte {
	t.Helper()
	a, err := bindings.AgentVaultMetaData.GetAbi()
	require.NoError(t, err)
	ms := make([]common.Address, n)
	for i := range ms {
		ms[i] = common.BigToAddress(big.NewInt(int64(i + 1)))
	}
	data, err := a.Pack("createTask", bindings.VaultTypesIntent{
		TaskId: common.HexToHash("0x01"), SessionKey: common.HexToAddress("0x02"), Budget: big.NewInt(1),
		HotAllowance: big.NewInt(0), Expiry: 1, Merchants: ms, MaxPerPurchase: big.NewInt(1),
	})
	require.NoError(t, err)
	return data
}

func TestOwnerData_createTaskMerchantCap(t *testing.T) {
	e := newEnv(t)
	ok := rawCreateTask(t, vaultops.MaxMerchants)
	_, err := e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, e.ownerKey, ok, dl(time.Minute)))
	require.NoError(t, err)
	require.Len(t, e.rel.reqs, 1)

	tooMany := rawCreateTask(t, vaultops.MaxMerchants+1)
	_, err = e.svc.RelayOwnerOp(context.Background(), e.ownerReq(t, e.ownerKey, tooMany, dl(time.Minute)))
	require.ErrorIs(t, err, vaultops.ErrTooManyMerchants)
	require.Len(t, e.rel.reqs, 1) // nothing relayed for an over-cap createTask
	_, _, _, err = e.svc.PrepareOwnerOp(context.Background(), e.owner, tooMany)
	require.ErrorIs(t, err, vaultops.ErrTooManyMerchants)

	ms := make([]common.Address, vaultops.MaxMerchants+1)
	_, err = vaultops.CreateTask(eip712.Intent{
		Budget: big.NewInt(1), HotAllowance: big.NewInt(0), MaxPerPurchase: big.NewInt(1), Merchants: ms,
	})
	require.ErrorIs(t, err, vaultops.ErrTooManyMerchants)
}
