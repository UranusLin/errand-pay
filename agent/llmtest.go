package agent

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
)

// ScriptedModel is a TEST DOUBLE for Model: it answers calls from a fixed list
// of steps, in order, and records every request it received. It is exported
// (and lives in a non-test file) so other packages' tests and the e2e suite
// can script the model. Never use it in production wiring.
type ScriptedModel struct {
	mu    sync.Mutex
	steps []func(ModelRequest) (ModelResponse, error)
	reqs  []ModelRequest
}

// NewScriptedModel returns a model that calls steps[0] on the first Complete,
// steps[1] on the second and so on; it errors once the script is exhausted.
func NewScriptedModel(steps ...func(ModelRequest) (ModelResponse, error)) *ScriptedModel {
	return &ScriptedModel{steps: steps}
}

// Complete implements Model.
func (m *ScriptedModel) Complete(_ context.Context, req ModelRequest) (ModelResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reqs = append(m.reqs, req)
	if len(m.reqs) > len(m.steps) {
		return ModelResponse{}, errors.New("scripted model: script exhausted")
	}
	return m.steps[len(m.reqs)-1](req)
}

// Requests returns the requests received so far.
func (m *ScriptedModel) Requests() []ModelRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]ModelRequest(nil), m.reqs...)
}

// ScriptToolCall is a step that calls tool with input (marshalled to JSON).
func ScriptToolCall(tool string, input any) func(ModelRequest) (ModelResponse, error) {
	return func(ModelRequest) (ModelResponse, error) {
		b, err := json.Marshal(input)
		if err != nil {
			return ModelResponse{}, err
		}
		return ModelResponse{
			Content:    []Block{{Type: "tool_use", ToolUseID: "toolu_script", ToolName: tool, Input: b}},
			StopReason: "tool_use",
		}, nil
	}
}

// ScriptRawToolCall is like ScriptToolCall with a ready JSON body (may be garbage).
func ScriptRawToolCall(tool string, raw string) func(ModelRequest) (ModelResponse, error) {
	return func(ModelRequest) (ModelResponse, error) {
		return ModelResponse{
			Content:    []Block{{Type: "tool_use", ToolUseID: "toolu_script", ToolName: tool, Input: json.RawMessage(raw)}},
			StopReason: "tool_use",
		}, nil
	}
}

// ScriptError is a step that fails.
func ScriptError(err error) func(ModelRequest) (ModelResponse, error) {
	return func(ModelRequest) (ModelResponse, error) { return ModelResponse{}, err }
}

// ScriptText is a step that answers with plain text.
func ScriptText(text string) func(ModelRequest) (ModelResponse, error) {
	return func(ModelRequest) (ModelResponse, error) {
		return ModelResponse{Content: []Block{{Type: "text", Text: text}}, StopReason: "end_turn"}, nil
	}
}
