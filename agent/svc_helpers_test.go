package agent_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"math/big"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/store"
)

var (
	fixedNow = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	merchA   = common.HexToAddress("0x1111111111111111111111111111111111111111")
	merchB   = common.HexToAddress("0x2222222222222222222222222222222222222222")
	merchX   = common.HexToAddress("0x3333333333333333333333333333333333333333")
)

type fakeChain struct {
	vault    common.Address
	deployed bool
}

func (f fakeChain) VaultOf(context.Context, common.Address) (common.Address, bool, error) {
	return f.vault, f.deployed, nil
}

type fakePayees struct{ rows []store.Payee }

func (f fakePayees) ListPayees(context.Context, common.Address) ([]store.Payee, error) {
	return f.rows, nil
}

type fakeOps struct {
	fail  error
	mu    sync.Mutex
	n     int64
	datas [][]byte
}

func (f *fakeOps) PrepareOwnerOp(_ context.Context, _ common.Address, data []byte) (json.RawMessage, *big.Int, uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nil, nil, 0, f.fail
	}
	f.n++
	f.datas = append(f.datas, data)
	return json.RawMessage(`{"primaryType":"OwnerOp"}`), big.NewInt(1000 + f.n), uint64(fixedNow.Unix()) + 600, nil
}

type fakeDir struct {
	list  []agent.MerchantInfo
	warns []string
}

func (f fakeDir) List(context.Context) ([]agent.MerchantInfo, []string) {
	return append([]agent.MerchantInfo(nil), f.list...), f.warns
}

type harness struct {
	svc    *agent.Service
	store  *agent.Store
	keys   *agent.KeyVault
	ops    *fakeOps
	owner  common.Address
	now    *time.Time
	deps   agent.Deps
	setNow func(time.Time)
}

type harnessOpt func(*agent.Deps, *harness)

func newKeyVault(t *testing.T) *agent.KeyVault {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	kv, err := agent.NewKeyVault(b64Of(b))
	if err != nil {
		t.Fatal(err)
	}
	return kv
}

func newHarness(t *testing.T, m agent.Model, opts ...harnessOpt) *harness {
	t.Helper()
	st := newStore(t)
	now := fixedNow
	h := &harness{store: st, keys: newKeyVault(t), ops: &fakeOps{}, owner: ownerA, now: &now}
	h.setNow = func(x time.Time) { now = x }
	h.deps = agent.Deps{
		Tasks: st, Keys: h.keys, Model: m, Ops: h.ops,
		Merchants: fakeDir{list: []agent.MerchantInfo{
			{Name: "Air A", Address: merchA, BaseURL: "http://a", Rate: "0.01"},
			{Name: "Air B", Address: merchB, BaseURL: "http://b", Rate: "0.01"},
		}},
		Chain:  fakeChain{vault: vaultA, deployed: true},
		Payees: fakePayees{rows: []store.Payee{{Vault: vaultA, Payee: merchA, Allowed: true}}},
		Now:    func() time.Time { return now },
	}
	for _, o := range opts {
		o(&h.deps, h)
	}
	svc, err := agent.NewService(h.deps)
	if err != nil {
		t.Fatal(err)
	}
	h.svc = svc
	return h
}

var _ = uuid.Nil
