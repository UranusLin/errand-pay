package wire_test

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/agent"
	"github.com/UranusLin/errand-pay/agent/wire"
	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/indexer"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store/storetest"
)

func testConfig() config.Config {
	return config.Config{
		ChainID: 44005, AgentEnabled: true, AgentKeySecret: base64.StdEncoding.EncodeToString(make([]byte, 32)),
		AgentModel: "m", AnthropicAPIKey: "k", AgentMaxRunsPerDay: 200, AgentRunsPerHour: 5,
		AgentDraftsPerOwnerDay: 2, AgentDraftsGlobalDay: 500, AirURLs: []string{"http://localhost:1"}, DemoRate: "0.02",
	}
}

func TestBuild_wiresConfigAndModelOverride(t *testing.T) {
	st := storetest.New(t)
	model := &agent.ScriptedModel{}
	rt, err := wire.Build(context.Background(), wire.Deps{
		Config: testConfig(), Chain: &chain.Client{}, Store: st, Relayer: &relayer.Relayer{}, Indexer: &indexer.Indexer{}, Model: model,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rt.Model != model {
		t.Fatal("the injected model is not the one the service uses")
	}
	// One rate for drafting, confirm and the API.
	if rt.API.DemoRate() != "0.02" || rt.Service.Rate() != "0.02" {
		t.Fatalf("rate: api %q service %q", rt.API.DemoRate(), rt.Service.Rate())
	}
	// The configured draft cap (2 per owner) is in force.
	owner := common.HexToAddress("0xa1")
	for i := range 2 {
		if _, err := rt.Store.CreateDraft(context.Background(), owner, common.HexToAddress("0xb1"), "p", nil); err != nil {
			t.Fatal(i, err)
		}
	}
	if err := rt.Service.CheckDraftCaps(context.Background(), owner); !errors.Is(err, agent.ErrDraftsDaily) {
		t.Fatalf("draft cap from config: %v", err)
	}
	// The hourly run cap comes from config; with no runs the owner may start one.
	if err := rt.Service.CheckRunCaps(context.Background(), owner); err != nil {
		t.Fatal(err)
	}
}

func TestBuild_overridesAndErrors(t *testing.T) {
	st := storetest.New(t)
	deps := wire.Deps{Config: testConfig(), Chain: &chain.Client{}, Store: st, Relayer: &relayer.Relayer{}, Indexer: &indexer.Indexer{}}
	deps.DraftLimits = agent.DraftLimits{PerOwnerDay: 1}
	deps.Timing = agent.Timing{OrderPollEvery: time.Millisecond}
	rt, err := wire.Build(context.Background(), deps)
	if err != nil {
		t.Fatal(err)
	}
	owner := common.HexToAddress("0xa2")
	if _, err := rt.Store.CreateDraft(context.Background(), owner, common.HexToAddress("0xb2"), "p", nil); err != nil {
		t.Fatal(err)
	}
	if err := rt.Service.CheckDraftCaps(context.Background(), owner); !errors.Is(err, agent.ErrDraftsDaily) {
		t.Fatalf("draft override: %v", err)
	}

	bad := deps
	bad.Config.AgentKeySecret = "short"
	if _, err := wire.Build(context.Background(), bad); err == nil || !strings.Contains(err.Error(), "ERRAND_AGENT_KEY_SECRET") || strings.Contains(err.Error(), "short") {
		t.Fatalf("bad secret: %v", err)
	}
	missing := deps
	missing.Indexer = nil
	if _, err := wire.Build(context.Background(), missing); err == nil {
		t.Fatal("missing indexer accepted")
	}
}
