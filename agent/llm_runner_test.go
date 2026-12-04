package agent_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/UranusLin/errand-pay/agent"
)

// The runner's requests: parallel tool use disabled without ForceTool, effort set.
func TestAnthropicModel_runnerRequestDisablesParallelToolsAndSetsEffort(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(toolUseReply))
	}))
	defer srv.Close()
	m := agent.NewAnthropicModel("sk-test-key", "claude-sonnet-5-5", agent.WithBaseURL(srv.URL))
	req := apiReq()
	req.ForceTool = ""
	req.DisableParallelTools = true
	req.Effort = "medium"
	if _, err := m.Complete(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	tc := body["tool_choice"].(map[string]any)
	if tc["type"] != "auto" || tc["disable_parallel_tool_use"] != true {
		t.Fatalf("tool_choice = %v", tc)
	}
	oc, _ := body["output_config"].(map[string]any)
	if oc["effort"] != "medium" {
		t.Fatalf("output_config = %v", body["output_config"])
	}
	sys := body["system"].([]any)[0].(map[string]any)["text"].(string)
	if strings.Contains(sys, "You must answer by calling the tool") {
		t.Fatalf("no forced-tool sentence expected: %q", sys)
	}
}

// Unknown response block types fail loudly instead of being dropped.
func TestAnthropicModel_unknownBlockTypeFails(t *testing.T) {
	reply := `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",
"content":[{"type":"text","text":"ok"},{"type":"mystery_block","data":"x"}],
"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	m := agent.NewAnthropicModel("sk-test-key", "claude-sonnet-5-5", agent.WithBaseURL(srv.URL))
	_, err := m.Complete(context.Background(), apiReq())
	if !errors.Is(err, agent.ErrUnsupportedBlock) || !strings.Contains(err.Error(), "mystery_block") {
		t.Fatalf("err = %v", err)
	}
}

// Block.Raw (thinking content) never appears in a JSON rendering of a block.
func TestBlock_rawNotSerialised(t *testing.T) {
	b := agent.Block{Type: "thinking", Raw: json.RawMessage(`{"type":"thinking","thinking":"SECRET-THOUGHT","signature":"sig"}`)}
	out, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "SECRET-THOUGHT") || strings.Contains(string(out), "sig") {
		t.Fatalf("raw leaked: %s", out)
	}
}

// A call that fails on an unknown block still reports its token usage.
func TestAnthropicModel_unknownBlockKeepsUsage(t *testing.T) {
	reply := `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",
"content":[{"type":"mystery_block"}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":321,"output_tokens":45}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	resp, err := agent.NewAnthropicModel("k", "claude-sonnet-5-5", agent.WithBaseURL(srv.URL)).Complete(context.Background(), apiReq())
	if !errors.Is(err, agent.ErrUnsupportedBlock) || resp.InputTokens != 321 || resp.OutputTokens != 45 {
		t.Fatalf("resp = %+v err = %v", resp, err)
	}
}
