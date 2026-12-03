package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

func goodInput() agent.ConfirmInput {
	return agent.ConfirmInput{
		Constraints:       commerce.Constraints{Kind: "flight", Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1, MaxStops: 1},
		BudgetUSD:         "300.00",
		MaxPerPurchaseUSD: "150",
		Merchants:         []common.Address{merchA},
		ExpiryMinutes:     30,
	}
}

func draftID(t *testing.T, h *harness) uuid.UUID {
	t.Helper()
	id, err := h.store.CreateDraft(context.Background(), h.owner, vaultA, sentence, json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func confirmH(t *testing.T) (*harness, uuid.UUID) {
	h := newHarness(t, agent.NewScriptedModel())
	return h, draftID(t, h)
}

func TestConfirm_intentHashEqualsEip712(t *testing.T) {
	h, id := confirmH(t)
	in := goodInput()
	pc, err := h.svc.Confirm(context.Background(), h.owner, id, in)
	if err != nil {
		t.Fatal(err)
	}
	want, err := eip712.IntentStructHash(pc.Intent)
	if err != nil || want != pc.IntentHash {
		t.Fatalf("intent hash %s != %s (%v)", pc.IntentHash, want, err)
	}
	if pc.Intent.ConstraintsHash != in.Constraints.Hash() {
		t.Fatal("constraintsHash must be Constraints.Hash()")
	}
	if pc.Intent.HotAllowance.Sign() != 0 || pc.Intent.TaskID != pc.TaskID || pc.Intent.SessionKey != pc.SessionKey {
		t.Fatalf("intent = %+v", pc.Intent)
	}
	if pc.TaskID == (common.Hash{}) || pc.SessionKey == (common.Address{}) {
		t.Fatal("task id and session key must be set")
	}
	if want := uint64(fixedNow.Add(30 * time.Minute).Unix()); pc.Intent.Expiry != want {
		t.Fatalf("expiry %d want %d", pc.Intent.Expiry, want)
	}
	if !reflect.DeepEqual(pc.Intent.Merchants, in.Merchants) {
		t.Fatalf("merchants = %v", pc.Intent.Merchants)
	}

	// The owner-op payload wraps exactly createTask(intent).
	calldata, err := vaultops.CreateTask(pc.Intent)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.ops.datas) != 1 || !bytes.Equal(h.ops.datas[0], calldata) {
		t.Fatal("PrepareOwnerOp must be called with the createTask calldata")
	}
	var view map[string]json.RawMessage
	if err := json.Unmarshal(pc.Prepared, &view); err != nil {
		t.Fatal(err)
	}
	if len(view) != 4 {
		t.Fatalf("prepared keys = %v", view)
	}
	var nonce, deadline, data string
	for k, dst := range map[string]*string{"nonce": &nonce, "deadline": &deadline, "data": &data} {
		if err := json.Unmarshal(view[k], dst); err != nil {
			t.Fatalf("%s: %v", k, err)
		}
	}
	if _, ok := view["typedData"]; !ok || nonce != "1001" || deadline != strconv.FormatInt(fixedNow.Unix()+600, 10) || data != "0x"+common.Bytes2Hex(calldata) {
		t.Fatalf("prepared = %s", pc.Prepared)
	}

	// Stored state.
	task, err := h.store.TaskByID(context.Background(), h.owner, id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != agent.StatusAwaitingSignature || *task.ChainTaskID != pc.TaskID || *task.IntentHash != pc.IntentHash ||
		*task.SessionAddress != pc.SessionKey || !task.HasSessionKey {
		t.Fatalf("task = %+v", task)
	}
	rec, err := agent.ParseIntentRecord(task.Intent)
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := rec.Intent.EIP712()
	if sh, _ := eip712.IntentStructHash(stored); sh != pc.IntentHash || !reflect.DeepEqual(rec.Input.Constraints, in.Constraints) {
		t.Fatal("stored record must reproduce the intent and carry the confirmed constraints")
	}
	enc, err := h.store.SessionKeyEnc(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	k, err := h.keys.Open(id, enc)
	if err != nil || crypto.PubkeyToAddress(k.PublicKey) != pc.SessionKey {
		t.Fatal("stored ciphertext must open to the returned session key")
	}
	if bytes.Contains(pc.Prepared, enc) || task.ExpiresAt == nil || task.ExpiresAt.Unix() != int64(pc.Intent.Expiry) {
		t.Fatal("expiry/ciphertext handling")
	}
}

func TestConfirm_budgetConversion(t *testing.T) {
	h, id := confirmH(t)
	in := goodInput()
	in.BudgetUSD, in.MaxPerPurchaseUSD = "268.00", "99.99"
	pc, err := h.svc.Confirm(context.Background(), h.owner, id, in)
	if err != nil {
		t.Fatal(err)
	}
	if pc.Intent.Budget.Cmp(big.NewInt(2_680_000)) != 0 || pc.Intent.MaxPerPurchase.Cmp(big.NewInt(999_900)) != 0 {
		t.Fatalf("budget %s maxPer %s", pc.Intent.Budget, pc.Intent.MaxPerPurchase)
	}
}

func TestConfirm_rejectsNonAllowlistedUnlessDemoFlag(t *testing.T) {
	h, id := confirmH(t)
	in := goodInput()
	in.Merchants = []common.Address{merchA, merchB}
	_, err := h.svc.Confirm(context.Background(), h.owner, id, in)
	var na *agent.NotAllowlistedError
	if !errors.As(err, &na) || len(na.Merchants) != 1 || na.Merchants[0] != merchB {
		t.Fatalf("err = %v", err)
	}
	task, _ := h.store.TaskByID(context.Background(), h.owner, id)
	if task.Status != agent.StatusDraft {
		t.Fatal("a rejected confirm must not change the task")
	}
	in.AllowBlockedDemo = true
	pc, err := h.svc.Confirm(context.Background(), h.owner, id, in)
	if err != nil || len(pc.Intent.Merchants) != 2 {
		t.Fatalf("demo flag: %v %+v", err, pc.Intent)
	}
	// The owner's choice is stored with the task: the runner's prompt reads it.
	task, _ = h.store.TaskByID(context.Background(), h.owner, id)
	rec, err := agent.ParseIntentRecord(task.Intent)
	if err != nil || !rec.Input.AllowBlockedDemo {
		t.Fatalf("allowBlockedDemo not persisted: %v %+v", err, rec.Input)
	}
}

func TestConfirm_merchantNotInDirectoryRejected(t *testing.T) {
	h, id := confirmH(t)
	in := goodInput()
	in.Merchants = []common.Address{merchX}
	in.AllowBlockedDemo = true // the demo flag does not open the directory check
	_, err := h.svc.Confirm(context.Background(), h.owner, id, in)
	var ve *agent.ValidationError
	if !errors.As(err, &ve) || ve.Fields[0].Field != "merchants" {
		t.Fatalf("err = %v", err)
	}
	if !errors.Is(err, agent.ErrUnknownMerchant) {
		t.Fatalf("an unknown merchant must be the typed ErrUnknownMerchant: %v", err)
	}
	// Other merchants-field validation errors are not ErrUnknownMerchant.
	in.Merchants = nil
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, in); errors.Is(err, agent.ErrUnknownMerchant) || !errors.As(err, &ve) {
		t.Fatalf("empty merchants: %v", err)
	}
}

func TestConfirm_validation(t *testing.T) {
	mut := func(f func(*agent.ConfirmInput)) agent.ConfirmInput { in := goodInput(); f(&in); return in }
	cases := map[string]struct {
		in    agent.ConfirmInput
		field string
	}{
		"maxPer above budget":  {mut(func(i *agent.ConfirmInput) { i.MaxPerPurchaseUSD = "300.01" }), "maxPerPurchaseUsd"},
		"budget 3 decimals":    {mut(func(i *agent.ConfirmInput) { i.BudgetUSD = "300.001" }), "budgetUsd"},
		"budget zero":          {mut(func(i *agent.ConfirmInput) { i.BudgetUSD = "0" }), "budgetUsd"},
		"budget over cap":      {mut(func(i *agent.ConfirmInput) { i.BudgetUSD = "100000.01" }), "budgetUsd"},
		"budget float exp":     {mut(func(i *agent.ConfirmInput) { i.BudgetUSD = "3e2" }), "budgetUsd"},
		"maxPer empty":         {mut(func(i *agent.ConfirmInput) { i.MaxPerPurchaseUSD = "" }), "maxPerPurchaseUsd"},
		"expiry 14":            {mut(func(i *agent.ConfirmInput) { i.ExpiryMinutes = 14 }), "expiryMinutes"},
		"expiry 121":           {mut(func(i *agent.ConfirmInput) { i.ExpiryMinutes = 121 }), "expiryMinutes"},
		"no merchants":         {mut(func(i *agent.ConfirmInput) { i.Merchants = nil }), "merchants"},
		"nine merchants":       {mut(func(i *agent.ConfirmInput) { i.Merchants = make([]common.Address, 9) }), "merchants"},
		"duplicate merchants":  {mut(func(i *agent.ConfirmInput) { i.Merchants = []common.Address{merchA, merchA} }), "merchants"},
		"constraints invalid":  {mut(func(i *agent.ConfirmInput) { i.Constraints.Origin = "" }), "constraints"},
		"constraints bad date": {mut(func(i *agent.ConfirmInput) { i.Constraints.Date = "12/20" }), "constraints"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h, id := confirmH(t)
			_, err := h.svc.Confirm(context.Background(), h.owner, id, c.in)
			var ve *agent.ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("err = %v", err)
			}
			found := false
			for _, f := range ve.Fields {
				found = found || f.Field == c.field
			}
			if !found {
				t.Fatalf("want field %s in %v", c.field, ve)
			}
		})
	}
}

func TestConfirm_normalizesConstraints(t *testing.T) {
	h, id := confirmH(t)
	in := goodInput()
	in.Constraints.Origin, in.Constraints.Cabin = " tpe ", "Economy"
	pc, err := h.svc.Confirm(context.Background(), h.owner, id, in)
	if err != nil {
		t.Fatal(err)
	}
	if pc.Intent.ConstraintsHash != goodInput().Constraints.Hash() {
		t.Fatal("hash must cover the normalised constraints")
	}
}

func TestConfirm_noVault(t *testing.T) {
	h := newHarness(t, agent.NewScriptedModel(), func(d *agent.Deps, _ *harness) { d.Chain = fakeChain{vault: vaultA} })
	id := draftID(t, h)
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput()); !errors.Is(err, agent.ErrNoVault) {
		t.Fatalf("err = %v", err)
	}
}

func TestConfirm_scopingAndStatus(t *testing.T) {
	h, id := confirmH(t)
	if _, err := h.svc.Confirm(context.Background(), ownerB, id, goodInput()); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("other owner: %v", err)
	}
	if _, err := h.svc.Confirm(context.Background(), h.owner, uuid.New(), goodInput()); !errors.Is(err, agent.ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
	first, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput())
	if err != nil {
		t.Fatal(err)
	}
	if err := h.store.MarkRunning(context.Background(), id, first.TaskID, first.SessionKey); err != nil {
		t.Fatal(err)
	}
	var se *agent.StatusError
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput()); !errors.As(err, &se) || se.Status != agent.StatusRunning {
		t.Fatalf("running task: %v", err)
	}
}

func TestConfirm_secondConfirmDoesNotRotateKeySilently(t *testing.T) {
	h, id := confirmH(t)
	first, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput())
	if err != nil {
		t.Fatal(err)
	}
	encBefore, _ := h.store.SessionKeyEnc(context.Background(), id)
	h.setNow(fixedNow.Add(2 * time.Minute)) // time moves; the intent must not
	second, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput())
	if err != nil {
		t.Fatal(err)
	}
	if second.TaskID != first.TaskID || second.SessionKey != first.SessionKey || second.Intent.Expiry != first.Intent.Expiry || second.IntentHash != first.IntentHash {
		t.Fatalf("identical re-confirm changed the intent:\n%+v\n%+v", first, second)
	}
	if bytes.Equal(first.Prepared, second.Prepared) {
		t.Fatal("a fresh owner-op nonce is expected")
	}
	encAfter, _ := h.store.SessionKeyEnc(context.Background(), id)
	if !bytes.Equal(encBefore, encAfter) {
		t.Fatal("ciphertext must be untouched")
	}
}

func TestConfirm_differentInputRotatesKey(t *testing.T) {
	h, id := confirmH(t)
	first, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput())
	if err != nil {
		t.Fatal(err)
	}
	in := goodInput()
	in.BudgetUSD = "250.00"
	second, err := h.svc.Confirm(context.Background(), h.owner, id, in)
	if err != nil {
		t.Fatal(err)
	}
	if second.SessionKey == first.SessionKey || second.TaskID == first.TaskID || second.Intent.Budget.Cmp(first.Intent.Budget) == 0 {
		t.Fatal("different input must rebuild the intent and rotate the key")
	}
	task, _ := h.store.TaskByID(context.Background(), h.owner, id)
	if *task.SessionAddress != second.SessionKey || *task.ChainTaskID != second.TaskID || *task.IntentHash != second.IntentHash {
		t.Fatal("stored task must match the returned intent")
	}
	enc, _ := h.store.SessionKeyEnc(context.Background(), id)
	k, err := h.keys.Open(id, enc)
	if err != nil || crypto.PubkeyToAddress(k.PublicKey) != second.SessionKey {
		t.Fatal("stored ciphertext must open to the returned (new) session key")
	}
}

func TestConfirm_identicalButExpiredIsATypedError(t *testing.T) {
	h, id := confirmH(t)
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput()); err != nil {
		t.Fatal(err)
	}
	h.setNow(fixedNow.Add(31 * time.Minute))
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput()); !errors.Is(err, agent.ErrIntentExpired) {
		t.Fatalf("err = %v", err)
	}
	h.setNow(fixedNow.Add(27*time.Minute + time.Second)) // under 3 minutes of life left
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput()); !errors.Is(err, agent.ErrIntentExpired) {
		t.Fatalf("near expiry: %v", err)
	}
	h.setNow(fixedNow.Add(27 * time.Minute)) // exactly 3 minutes left is still reusable
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput()); err != nil {
		t.Fatalf("3 minutes left: %v", err)
	}
	h.setNow(fixedNow.Add(31 * time.Minute))
	in := goodInput()
	in.ExpiryMinutes = 45 // changing the input starts over
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, in); err != nil {
		t.Fatal(err)
	}
}

// racer wraps the real store and lets a "concurrent confirm" write after ours.
type racer struct {
	agent.Tasks
	after func()
}

func (r racer) MarkAwaitingSignature(ctx context.Context, id uuid.UUID, a agent.Awaiting) error {
	if err := r.Tasks.MarkAwaitingSignature(ctx, id, a); err != nil {
		return err
	}
	r.after()
	return nil
}

func TestConfirm_concurrentConfirmIsAConflict(t *testing.T) {
	var h *harness
	var id uuid.UUID
	h = newHarness(t, agent.NewScriptedModel(), func(d *agent.Deps, hh *harness) {
		d.Tasks = racer{Tasks: d.Tasks, after: func() {
			addr, enc, _ := hh.keys.Generate(id)
			_ = hh.store.MarkAwaitingSignature(context.Background(), id, agent.Awaiting{
				Constraints: json.RawMessage(`{}`), ChainTaskID: common.Hash{7}, Intent: json.RawMessage(`{}`), IntentHash: common.Hash{8},
				SessionAddress: addr, SessionKeyEnc: enc, ExpiresAt: fixedNow.Add(time.Hour),
			})
		}}
	})
	id = draftID(t, h)
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput()); !errors.Is(err, agent.ErrConflict) {
		t.Fatalf("err = %v", err)
	}
}

func storedHash(t *testing.T, h *harness, id uuid.UUID) (stored, inIntent common.Hash) {
	t.Helper()
	task, err := h.store.TaskByID(context.Background(), h.owner, id)
	if err != nil {
		t.Fatal(err)
	}
	c, err := commerce.ParseConstraints(task.Constraints)
	if err != nil {
		t.Fatalf("stored constraints %s: %v", task.Constraints, err)
	}
	rec, err := agent.ParseIntentRecord(task.Intent)
	if err != nil {
		t.Fatal(err)
	}
	return c.Hash(), rec.Intent.ConstraintsHash
}

func TestConfirm_storedConstraintsAreTheConfirmedOnes(t *testing.T) {
	h := newHarness(t, agent.NewScriptedModel())
	id, err := h.store.CreateDraft(context.Background(), h.owner, vaultA, sentence,
		json.RawMessage(`{"constraints":{"origin":"SFO"},"budgetUsd":"1"}`)) // the model's unreviewed draft
	if err != nil {
		t.Fatal(err)
	}
	in := goodInput()
	in.Constraints.Origin = " tpe "
	pc, err := h.svc.Confirm(context.Background(), h.owner, id, in)
	if err != nil {
		t.Fatal(err)
	}
	got, inIntent := storedHash(t, h, id)
	if got != inIntent || got != pc.Intent.ConstraintsHash || got != goodInput().Constraints.Hash() {
		t.Fatalf("column hash %s, intent record %s, returned %s", got, inIntent, pc.Intent.ConstraintsHash)
	}
	in2 := goodInput()
	in2.Constraints.Destination, in2.Constraints.Note = "KIX", "window seat"
	pc2, err := h.svc.Confirm(context.Background(), h.owner, id, in2)
	if err != nil {
		t.Fatal(err)
	}
	got, inIntent = storedHash(t, h, id)
	if got != inIntent || got != pc2.Intent.ConstraintsHash || got == pc.Intent.ConstraintsHash {
		t.Fatalf("after re-confirm: column %s, intent %s, returned %s", got, inIntent, pc2.Intent.ConstraintsHash)
	}
}

func TestConfirm_cosmeticResubmissionKeepsKey(t *testing.T) {
	h, id := confirmH(t)
	in := goodInput()
	in.Merchants = []common.Address{merchB, merchA}
	in.AllowBlockedDemo = true
	first, err := h.svc.Confirm(context.Background(), h.owner, id, in)
	if err != nil {
		t.Fatal(err)
	}
	cosmetic := in
	cosmetic.BudgetUSD, cosmetic.MaxPerPurchaseUSD = "300", "150.0"
	cosmetic.Merchants = []common.Address{merchA, merchB}
	cosmetic.Constraints.Cabin, cosmetic.Constraints.Origin = "ECONOMY", " tpe"
	second, err := h.svc.Confirm(context.Background(), h.owner, id, cosmetic)
	if err != nil {
		t.Fatal(err)
	}
	if second.SessionKey != first.SessionKey || second.TaskID != first.TaskID || second.IntentHash != first.IntentHash {
		t.Fatal("cosmetic re-submission must not rotate the key")
	}
	changed := cosmetic
	changed.MaxPerPurchaseUSD = "149.99"
	third, err := h.svc.Confirm(context.Background(), h.owner, id, changed)
	if err != nil {
		t.Fatal(err)
	}
	if third.SessionKey == first.SessionKey {
		t.Fatal("a real change must rotate the key")
	}
}

func TestConfirm_prepareFailureThenIdenticalRetryRecovers(t *testing.T) {
	h, id := confirmH(t)
	h.ops.fail = errors.New("rpc down")
	if _, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput()); err == nil {
		t.Fatal("expected the prepare error")
	}
	task, _ := h.store.TaskByID(context.Background(), h.owner, id)
	if task.Status != agent.StatusAwaitingSignature || task.SessionAddress == nil {
		t.Fatalf("intent should be stored already: %+v", task)
	}
	h.ops.fail = nil
	pc, err := h.svc.Confirm(context.Background(), h.owner, id, goodInput())
	if err != nil {
		t.Fatal(err)
	}
	if pc.SessionKey != *task.SessionAddress || pc.TaskID != *task.ChainTaskID || pc.IntentHash != *task.IntentHash {
		t.Fatal("retry must return the stored intent and key")
	}
}
