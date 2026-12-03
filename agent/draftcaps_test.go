package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/agent"
)

func TestDraftCaps(t *testing.T) {
	h := newHarness(t, agent.NewScriptedModel())
	ctx := context.Background()
	other := common.HexToAddress("0x00000000000000000000000000000000000000b9")
	// The service clock is fixed; rows are stamped relative to it.
	h.setNow(time.Now())
	h.svc.SetDraftLimits(agent.DraftLimits{PerOwnerDay: 3, GlobalDay: 5})
	mk := func(owner common.Address, age time.Duration) {
		t.Helper()
		id, err := h.store.CreateDraft(ctx, owner, vaultA, "p", json.RawMessage(`{}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.store.Pool().Exec(ctx, `UPDATE agent_tasks SET created_at = $2 WHERE id = $1`, id, h.now.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	// Rows older than 24 h do not count.
	for range 4 {
		mk(h.owner, 25*time.Hour)
	}
	if err := h.svc.CheckDraftCaps(ctx, h.owner); err != nil {
		t.Fatalf("old rows counted: %v", err)
	}
	mk(h.owner, 23*time.Hour)
	mk(h.owner, time.Hour)
	if err := h.svc.CheckDraftCaps(ctx, h.owner); err != nil {
		t.Fatalf("2 of 3: %v", err)
	}
	mk(h.owner, time.Minute)
	if err := h.svc.CheckDraftCaps(ctx, h.owner); !errors.Is(err, agent.ErrDraftsDaily) {
		t.Fatalf("3 of 3: %v", err)
	}
	// Another owner is unaffected by the per-owner cap.
	if err := h.svc.CheckDraftCaps(ctx, other); err != nil {
		t.Fatalf("other owner: %v", err)
	}
	// Global: 3 so far in window; two more from another owner reach 5.
	mk(other, time.Minute)
	if err := h.svc.CheckDraftCaps(ctx, other); err != nil {
		t.Fatalf("4 global: %v", err)
	}
	mk(other, time.Minute)
	if err := h.svc.CheckDraftCaps(ctx, other); !errors.Is(err, agent.ErrDraftsGlobal) {
		t.Fatalf("5 global: %v", err)
	}
	// Moving the service clock forward drops the oldest rows out of the window.
	h.setNow(h.now.Add(23*time.Hour + 30*time.Minute))
	if err := h.svc.CheckDraftCaps(ctx, h.owner); err != nil {
		t.Fatalf("after clock advance: %v", err)
	}
}
