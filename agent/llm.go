package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// Message is one conversation turn.
type Message struct {
	Role    string // "user" | "assistant"
	Content []Block
}

// Block is one content block: text, a tool call or a tool result.
//
// Thinking blocks ("thinking", "redacted_thinking") are opaque: Raw holds the
// block exactly as the API returned it and must be passed back unmodified, in
// order, in the assistant turn of a multi-turn tool loop (a modified block is
// a 400). Raw is never logged and must never be put in step payloads or the
// store; keep it in the in-memory conversation only.
type Block struct {
	Type      string // "text" | "tool_use" | "tool_result" | "thinking" | "redacted_thinking"
	Text      string
	ToolUseID string
	ToolName  string
	Input     json.RawMessage
	IsError   bool
	// Raw holds thinking / redacted_thinking blocks verbatim. The json:"-" tag
	// keeps it out of any accidental serialisation (steps, logs, API responses).
	Raw json.RawMessage `json:"-"`
}

// ToolDef describes a tool the model may call.
type ToolDef struct {
	Name        string
	Description string
	InputSchema json.RawMessage // JSON schema object
	// Strict asks the API to enforce the schema exactly (needs
	// additionalProperties:false). Default false: strict mode made the model
	// drop fields it was given, and callers validate tool input anyway.
	Strict bool
}

// ModelRequest is one model call.
type ModelRequest struct {
	System    string
	Messages  []Message
	Tools     []ToolDef
	ForceTool string // the model must answer by calling this tool
	MaxTokens int
	// DisableParallelTools asks for at most one tool call per response
	// (tool_choice auto with disable_parallel_tool_use). ForceTool implies it.
	DisableParallelTools bool
	// Effort is output_config.effort ("low".."max"); empty leaves the model default.
	Effort string
}

// ModelResponse is the model's answer.
type ModelResponse struct {
	Content      []Block
	StopReason   string
	InputTokens  int
	OutputTokens int
}

// ErrUnsupportedBlock is returned by the Anthropic adapter when a response
// contains a content block type it cannot pass back on the next turn.
var ErrUnsupportedBlock = errors.New("agent: unsupported response block type")

// Model is the thin seam over the LLM so tests script it.
type Model interface {
	Complete(ctx context.Context, req ModelRequest) (ModelResponse, error)
}

const (
	defaultMaxTokens = 4096
	requestTimeout   = 60 * time.Second
	modelRetries     = 2
)

// AnthropicOption tweaks NewAnthropicModel (mainly for tests).
type AnthropicOption func(*anthropicModel)

// WithBaseURL points the SDK at another API host.
func WithBaseURL(u string) AnthropicOption { return func(m *anthropicModel) { m.baseURL = u } }

// WithLogger sets the logger for non-retryable request failures.
func WithLogger(l *slog.Logger) AnthropicOption { return func(m *anthropicModel) { m.log = l } }

type anthropicModel struct {
	client  anthropic.Client
	model   string
	baseURL string
	log     *slog.Logger
}

// NewAnthropicModel returns a Model backed by the Anthropic Messages API. The
// SDK retries 408/409/429/5xx (including 529 overloaded) and connection
// errors at most twice, honouring Retry-After and the context; each attempt
// has a 60 s timeout. The key is never logged.
//
// Forced tool use (tool_choice any/tool) is rejected with a 400 by the current
// Sonnet/Opus models, so ForceTool is sent as tool_choice "auto" with parallel
// calls disabled, strict tool schemas and an explicit instruction to call the
// tool. Callers must still check that the tool was actually called.
func NewAnthropicModel(apiKey, model string, opts ...AnthropicOption) Model {
	m := &anthropicModel{model: model, log: slog.Default()}
	for _, o := range opts {
		o(m)
	}
	ro := []option.RequestOption{
		option.WithAPIKey(apiKey),
		option.WithMaxRetries(modelRetries),
		option.WithRequestTimeout(requestTimeout),
	}
	if m.baseURL != "" {
		ro = append(ro, option.WithBaseURL(m.baseURL))
	}
	m.client = anthropic.NewClient(ro...)
	return m
}

func (m *anthropicModel) Complete(ctx context.Context, req ModelRequest) (ModelResponse, error) {
	params, err := m.params(req)
	if err != nil {
		return ModelResponse{}, err
	}
	resp, err := m.client.Messages.New(ctx, params)
	if err != nil {
		var apierr *anthropic.Error
		if errors.As(err, &apierr) {
			if apierr.StatusCode >= 400 && apierr.StatusCode < 500 && apierr.StatusCode != http.StatusTooManyRequests {
				// A 4xx other than rate limiting means our request is wrong (schema, params,
				// model id) or the key is: make that loud. Status, error type and a
				// capped message only; never the request, headers or key.
				m.log.Warn("anthropic request rejected", "status", apierr.StatusCode, "model", m.model,
					"type", string(apierr.Type()), "message", sanitizeAPIMessage(apierr.Message))
			}
			return ModelResponse{}, fmt.Errorf("anthropic: status %d: %s", apierr.StatusCode, errorSummary(apierr))
		}
		if ctx.Err() != nil {
			return ModelResponse{}, ctx.Err()
		}
		return ModelResponse{}, fmt.Errorf("anthropic: request failed: %w", err)
	}
	out := ModelResponse{
		StopReason:   string(resp.StopReason),
		InputTokens:  int(resp.Usage.InputTokens),
		OutputTokens: int(resp.Usage.OutputTokens),
	}
	for _, b := range resp.Content {
		switch b.Type {
		case "text":
			out.Content = append(out.Content, Block{Type: "text", Text: b.Text})
		case "tool_use":
			out.Content = append(out.Content, Block{Type: "tool_use", ToolUseID: b.ID, ToolName: b.Name, Input: b.Input})
		case "thinking", "redacted_thinking":
			out.Content = append(out.Content, Block{Type: b.Type, Raw: json.RawMessage(b.RawJSON())})
		default:
			// A block we cannot replay would make the next request of a
			// multi-turn conversation invalid (or silently change it), so an
			// unknown type fails the call instead of being dropped.
			// Usage is still returned so the caller's token caps count the call.
			return ModelResponse{StopReason: out.StopReason, InputTokens: out.InputTokens, OutputTokens: out.OutputTokens},
				fmt.Errorf("%w: %q", ErrUnsupportedBlock, sanitizeAPIMessage(b.Type))
		}
	}
	return out, nil
}

func (m *anthropicModel) params(req ModelRequest) (anthropic.MessageNewParams, error) {
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = defaultMaxTokens
	}
	p := anthropic.MessageNewParams{Model: anthropic.Model(m.model), MaxTokens: int64(maxTokens)}
	system := req.System
	if req.ForceTool != "" {
		system += "\n\nYou must answer by calling the tool `" + req.ForceTool + "` exactly once. Do not reply with plain text."
	}
	if system != "" {
		p.System = []anthropic.TextBlockParam{{Text: system}}
	}
	for _, msg := range req.Messages {
		var blocks []anthropic.ContentBlockParamUnion
		for _, b := range msg.Content {
			switch b.Type {
			case "text":
				blocks = append(blocks, anthropic.NewTextBlock(b.Text))
			case "tool_use":
				in := b.Input
				if len(in) == 0 {
					in = json.RawMessage(`{}`)
				}
				blocks = append(blocks, anthropic.NewToolUseBlock(b.ToolUseID, in, b.ToolName))
			case "tool_result":
				blocks = append(blocks, anthropic.NewToolResultBlock(b.ToolUseID, b.Text, b.IsError))
			case "thinking":
				var tb anthropic.ThinkingBlockParam
				if err := json.Unmarshal(b.Raw, &tb); err != nil || tb.Signature == "" {
					return p, errors.New("agent: malformed thinking block")
				}
				blocks = append(blocks, anthropic.ContentBlockParamUnion{OfThinking: &tb})
			case "redacted_thinking":
				var rb anthropic.RedactedThinkingBlockParam
				if err := json.Unmarshal(b.Raw, &rb); err != nil || rb.Data == "" {
					return p, errors.New("agent: malformed redacted thinking block")
				}
				blocks = append(blocks, anthropic.ContentBlockParamUnion{OfRedactedThinking: &rb})
			default:
				return p, fmt.Errorf("agent: unknown block type %q", b.Type)
			}
		}
		switch msg.Role {
		case "user":
			p.Messages = append(p.Messages, anthropic.NewUserMessage(blocks...))
		case "assistant":
			p.Messages = append(p.Messages, anthropic.NewAssistantMessage(blocks...))
		default:
			return p, fmt.Errorf("agent: unknown message role %q", msg.Role)
		}
	}
	for _, t := range req.Tools {
		tp, err := toolParam(t)
		if err != nil {
			return p, err
		}
		p.Tools = append(p.Tools, anthropic.ToolUnionParam{OfTool: &tp})
	}
	if len(req.Tools) > 0 {
		p.ToolChoice = anthropic.ToolChoiceUnionParam{OfAuto: &anthropic.ToolChoiceAutoParam{
			DisableParallelToolUse: anthropic.Bool(req.ForceTool != "" || req.DisableParallelTools),
		}}
	}
	if req.Effort != "" {
		p.OutputConfig = anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffort(req.Effort)}
	}
	return p, nil
}

func toolParam(t ToolDef) (anthropic.ToolParam, error) {
	var schema map[string]json.RawMessage
	if err := json.Unmarshal(t.InputSchema, &schema); err != nil {
		return anthropic.ToolParam{}, fmt.Errorf("agent: tool %s schema: %w", t.Name, err)
	}
	in := anthropic.ToolInputSchemaParam{ExtraFields: map[string]any{}}
	for k, v := range schema {
		switch k {
		case "type":
		case "properties":
			var props any
			if err := json.Unmarshal(v, &props); err != nil {
				return anthropic.ToolParam{}, fmt.Errorf("agent: tool %s schema: %w", t.Name, err)
			}
			in.Properties = props
		case "required":
			if err := json.Unmarshal(v, &in.Required); err != nil {
				return anthropic.ToolParam{}, fmt.Errorf("agent: tool %s schema: %w", t.Name, err)
			}
		default:
			var x any
			if err := json.Unmarshal(v, &x); err != nil {
				return anthropic.ToolParam{}, fmt.Errorf("agent: tool %s schema: %w", t.Name, err)
			}
			in.ExtraFields[k] = x
		}
	}
	tp := anthropic.ToolParam{Name: t.Name, InputSchema: in}
	if t.Description != "" {
		tp.Description = anthropic.String(t.Description)
	}
	if t.Strict {
		tp.Strict = anthropic.Bool(true)
	}
	return tp, nil
}

const maxAPIMessage = 200

// sanitizeAPIMessage strips control characters and caps the length.
func sanitizeAPIMessage(m string) string {
	var b strings.Builder
	n := 0
	for _, r := range m {
		if unicode.IsControl(r) {
			continue
		}
		if n++; n > maxAPIMessage {
			break
		}
		b.WriteRune(r)
	}
	return b.String()
}

func errorSummary(e *anthropic.Error) string {
	t := sanitizeAPIMessage(string(e.Type()))
	if t == "" {
		t = "unknown_error"
	}
	return t + ": " + sanitizeAPIMessage(e.Message)
}
