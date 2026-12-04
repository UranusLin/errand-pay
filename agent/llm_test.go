package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/UranusLin/errand-pay/agent"
)

const toolUseReply = `{"id":"msg_1","type":"message","role":"assistant","model":"claude-sonnet-5-5",
"content":[{"type":"text","text":"ok"},{"type":"tool_use","id":"toolu_9","name":"propose_flight_intent","input":{"origin":"TPE","missing":["date"]}}],
"stop_reason":"tool_use","stop_sequence":null,"usage":{"input_tokens":11,"output_tokens":7}}`

func apiReq() agent.ModelRequest {
	return agent.ModelRequest{
		System:    "sys",
		Messages:  []agent.Message{{Role: "user", Content: []agent.Block{{Type: "text", Text: "hi"}}}},
		Tools:     []agent.ToolDef{{Name: "propose_flight_intent", Description: "d", InputSchema: json.RawMessage(agent.DraftToolSchema)}},
		ForceTool: "propose_flight_intent",
		MaxTokens: 1234,
	}
}

func TestAnthropicModel_mapsRequestAndResponse(t *testing.T) {
	var body map[string]any
	var gotKey, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath = r.Header.Get("Authorization"), r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(toolUseReply))
	}))
	defer srv.Close()

	m := agent.NewAnthropicModel("sk-test-key", "claude-sonnet-5-5", agent.WithBaseURL(srv.URL))
	resp, err := m.Complete(context.Background(), apiReq())
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != "/v1/messages" || gotKey != "Bearer sk-test-key" {
		t.Fatalf("path %q key %q", gotPath, gotKey)
	}
	if body["model"] != "claude-sonnet-5-5" || body["max_tokens"] != float64(1234) {
		t.Fatalf("body = %v", body)
	}
	for _, k := range []string{"temperature", "top_p", "top_k", "thinking"} {
		if _, ok := body[k]; ok {
			t.Fatalf("%s must not be sent", k)
		}
	}
	// Forced tool_choice (any/tool) is a 400 on current models: sent as auto + instruction.
	tc := body["tool_choice"].(map[string]any)
	if tc["type"] != "auto" || tc["disable_parallel_tool_use"] != true {
		t.Fatalf("tool_choice = %v", tc)
	}
	tool := body["tools"].([]any)[0].(map[string]any)
	schema := tool["input_schema"].(map[string]any)
	if tool["name"] != "propose_flight_intent" || tool["strict"] != nil || schema["additionalProperties"] != false || schema["type"] != "object" {
		t.Fatalf("tool = %v", tool)
	}
	if _, ok := schema["properties"].(map[string]any)["missing"]; !ok || len(schema["required"].([]any)) != 1 {
		t.Fatalf("schema = %v", schema)
	}
	sys := body["system"].([]any)[0].(map[string]any)["text"].(string)
	if !strings.HasPrefix(sys, "sys") || !strings.Contains(sys, "calling the tool `propose_flight_intent`") {
		t.Fatalf("system = %q", sys)
	}
	msg := body["messages"].([]any)[0].(map[string]any)
	if msg["role"] != "user" {
		t.Fatalf("messages = %v", body["messages"])
	}

	if resp.StopReason != "tool_use" || resp.InputTokens != 11 || resp.OutputTokens != 7 || len(resp.Content) != 2 {
		t.Fatalf("resp = %+v", resp)
	}
	tu := resp.Content[1]
	if tu.Type != "tool_use" || tu.ToolUseID != "toolu_9" || tu.ToolName != "propose_flight_intent" || !strings.Contains(string(tu.Input), `"missing"`) {
		t.Fatalf("tool_use = %+v", tu)
	}
}

func TestAnthropicModel_strictOnlyWhenAskedFor(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(toolUseReply))
	}))
	defer srv.Close()
	req := apiReq()
	req.Tools[0].Strict = true
	if _, err := agent.NewAnthropicModel("k", "m", agent.WithBaseURL(srv.URL)).Complete(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if body["tools"].([]any)[0].(map[string]any)["strict"] != true {
		t.Fatalf("tools = %v", body["tools"])
	}
}

func TestAnthropicModel_mapsToolRoundTripBlocks(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(toolUseReply))
	}))
	defer srv.Close()
	req := agent.ModelRequest{Messages: []agent.Message{
		{Role: "user", Content: []agent.Block{{Type: "text", Text: "go"}}},
		{Role: "assistant", Content: []agent.Block{{Type: "tool_use", ToolUseID: "t1", ToolName: "search", Input: json.RawMessage(`{"q":1}`)}}},
		{Role: "user", Content: []agent.Block{{Type: "tool_result", ToolUseID: "t1", Text: "boom", IsError: true}}},
	}}
	if _, err := agent.NewAnthropicModel("k", "m", agent.WithBaseURL(srv.URL)).Complete(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["tool_choice"]; ok {
		t.Fatal("no tools, no tool_choice")
	}
	msgs := body["messages"].([]any)
	tu := msgs[1].(map[string]any)["content"].([]any)[0].(map[string]any)
	tr := msgs[2].(map[string]any)["content"].([]any)[0].(map[string]any)
	if tu["type"] != "tool_use" || tu["id"] != "t1" || tu["name"] != "search" || tr["type"] != "tool_result" || tr["tool_use_id"] != "t1" || tr["is_error"] != true {
		t.Fatalf("messages = %v", msgs)
	}
}

func TestAnthropicModel_retriesOverloaded(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After-Ms", "1")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(529)
			_, _ = w.Write([]byte(`{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(toolUseReply))
	}))
	defer srv.Close()
	resp, err := agent.NewAnthropicModel("k", "m", agent.WithBaseURL(srv.URL)).Complete(context.Background(), apiReq())
	if err != nil || len(resp.Content) != 2 || calls.Load() != 2 {
		t.Fatalf("calls %d err %v", calls.Load(), err)
	}
}

func TestAnthropicModel_givesUpAfterTwoRetries(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After-Ms", "1")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(529)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`))
	}))
	defer srv.Close()
	_, err := agent.NewAnthropicModel("k", "m", agent.WithBaseURL(srv.URL)).Complete(context.Background(), apiReq())
	if err == nil || calls.Load() != 3 {
		t.Fatalf("calls %d err %v", calls.Load(), err)
	}
}

func TestAnthropicModel_badRequestNotRetriedAndLoggedWithoutSecrets(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"tool_choice: type tool is not supported\u0007\n"}}`))
	}))
	defer srv.Close()
	var logs bytes.Buffer
	m := agent.NewAnthropicModel("sk-test-key", "m", agent.WithBaseURL(srv.URL), agent.WithLogger(slog.New(slog.NewTextHandler(&logs, nil))))
	_, err := m.Complete(context.Background(), apiReq())
	if err == nil || calls.Load() != 1 {
		t.Fatalf("calls %d err %v", calls.Load(), err)
	}
	if !strings.Contains(logs.String(), "status=400") || !strings.Contains(logs.String(), "invalid_request_error") ||
		!strings.Contains(logs.String(), "tool_choice: type tool is not supported") {
		t.Fatalf("logs lack the API error type/message: %q", logs.String())
	}
	if want := "anthropic: status 400: invalid_request_error: tool_choice: type tool is not supported"; err.Error() != want {
		t.Fatalf("err = %q", err)
	}
	if strings.Contains(logs.String(), "sk-test-key") || strings.Contains(err.Error(), "sk-test-key") ||
		strings.Contains(logs.String(), "Bearer") || strings.ContainsAny(err.Error(), "\x07\n") {
		t.Fatalf("secret or control characters leaked: logs %q err %q", logs.String(), err)
	}
}

func TestAnthropicModel_contextCancelStopsRetries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(529) }))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := agent.NewAnthropicModel("k", "m", agent.WithBaseURL(srv.URL)).Complete(ctx, apiReq()); err == nil {
		t.Fatal("expected an error")
	}
}

func TestAnthropicModel_thinkingBlocksRoundTripVerbatim(t *testing.T) {
	const reply = `{"id":"msg_2","type":"message","role":"assistant","model":"claude-sonnet-5-5",
"content":[{"type":"thinking","thinking":"hmm","signature":"sig-abc"},{"type":"redacted_thinking","data":"ENC=="},
{"type":"tool_use","id":"toolu_1","name":"search","input":{"q":"x"}}],
"stop_reason":"tool_use","stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":1}}`
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		bodies = append(bodies, m)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reply))
	}))
	defer srv.Close()
	m := agent.NewAnthropicModel("k", "m", agent.WithBaseURL(srv.URL))
	first := agent.ModelRequest{Messages: []agent.Message{{Role: "user", Content: []agent.Block{{Type: "text", Text: "go"}}}}}
	resp, err := m.Complete(context.Background(), first)
	if err != nil || len(resp.Content) != 3 || resp.Content[0].Type != "thinking" || resp.Content[1].Type != "redacted_thinking" {
		t.Fatalf("resp %+v err %v", resp, err)
	}
	if !strings.Contains(string(resp.Content[0].Raw), "sig-abc") {
		t.Fatalf("raw = %s", resp.Content[0].Raw)
	}
	second := agent.ModelRequest{Messages: append(first.Messages,
		agent.Message{Role: "assistant", Content: resp.Content},
		agent.Message{Role: "user", Content: []agent.Block{{Type: "tool_result", ToolUseID: "toolu_1", Text: "ok"}}})}
	if _, err := m.Complete(context.Background(), second); err != nil {
		t.Fatal(err)
	}
	sent := bodies[1]["messages"].([]any)[1].(map[string]any)["content"].([]any)
	th, rd, tu := sent[0].(map[string]any), sent[1].(map[string]any), sent[2].(map[string]any)
	if th["type"] != "thinking" || th["thinking"] != "hmm" || th["signature"] != "sig-abc" ||
		rd["type"] != "redacted_thinking" || rd["data"] != "ENC==" || tu["type"] != "tool_use" {
		t.Fatalf("assistant turn not replayed verbatim and in order: %v", sent)
	}
	bad := agent.ModelRequest{Messages: []agent.Message{{Role: "assistant", Content: []agent.Block{{Type: "thinking", Raw: json.RawMessage(`{}`)}}}}}
	if _, err := m.Complete(context.Background(), bad); err == nil {
		t.Fatal("a thinking block without signature must be rejected locally")
	}
}

func TestAnthropicModel_errorMessageIsCappedAndNeverEchoesTheKey(t *testing.T) {
	long := strings.Repeat("x", 500)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"invalid_request_error","message":"` + long + `"}}`))
	}))
	defer srv.Close()
	_, err := agent.NewAnthropicModel("sk-test-key", "m", agent.WithBaseURL(srv.URL)).Complete(context.Background(), apiReq())
	if err == nil || len(err.Error()) > 300 || strings.Contains(err.Error(), "sk-test-key") {
		t.Fatalf("err = %v", err)
	}
}
