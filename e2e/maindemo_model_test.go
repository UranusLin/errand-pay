//go:build e2e

package e2e_test

// The scripted model of the main demo. One agent.Model serves every scenario:
// it routes each request by a tag the scenario puts into the prompt
// ("[e2e:<tag>]", drafting) and into the confirmed constraints' note
// ("e2e:<tag>", which the runner's system prompt carries). Each scenario's
// policy is a pure function of the request (the conversation so far or the
// resume summary), because offer, quote and order ids are minted at run time
// and a restarted run starts a fresh conversation.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/UranusLin/errand-pay/agent"
)

var (
	tagRE      = regexp.MustCompile(`e2e:([a-z0-9_]+)`)
	orderKeyRE = regexp.MustCompile(`orderKey (0x[0-9a-fA-F]{64})`)
	pendingRE  = regexp.MustCompile(`Quote "([^"]+)"[^\n]*payment status: (submitted|submitting|unknown)`)
)

// routerModel dispatches requests to the registered scenario policies.
type routerModel struct {
	mu       sync.Mutex
	policies map[string]*scenarioModel
	calls    int // every Complete, routed or not
}

// total is the number of model calls so far (all scenarios).
func (m *routerModel) total() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

func newRouterModel() *routerModel { return &routerModel{policies: map[string]*scenarioModel{}} }

func (m *routerModel) register(p *scenarioModel) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.policies[p.tag] = p
}

func (m *routerModel) policy(tag string) *scenarioModel {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.policies[tag]
}

// Complete implements agent.Model.
func (m *routerModel) Complete(_ context.Context, req agent.ModelRequest) (agent.ModelResponse, error) {
	m.mu.Lock()
	m.calls++
	m.mu.Unlock()
	drafting := req.ForceTool == agent.ToolProposeFlight
	hay := req.System
	if drafting && len(req.Messages) > 0 {
		hay = blockText(req.Messages[0])
	}
	tm := tagRE.FindStringSubmatch(hay)
	if tm == nil {
		return agent.ModelResponse{}, fmt.Errorf("scripted model: no e2e tag in the request")
	}
	m.mu.Lock()
	p := m.policies[tm[1]]
	m.mu.Unlock()
	if p == nil {
		return agent.ModelResponse{}, fmt.Errorf("scripted model: no policy for tag %q", tm[1])
	}
	p.mu.Lock()
	p.calls++
	if !drafting {
		p.reqs = append(p.reqs, req)
	}
	p.mu.Unlock()
	if drafting {
		return p.draft(), nil
	}
	return p.next(parseConv(req)), nil
}

func blockText(msg agent.Message) string {
	var b strings.Builder
	for _, bl := range msg.Content {
		b.WriteString(bl.Text)
	}
	return b.String()
}

// turn is one executed tool call of the conversation and its result.
type turn struct {
	name   string
	input  map[string]any
	result string
	isErr  bool
}

func (t turn) code() string {
	var e struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = json.Unmarshal([]byte(t.result), &e)
	return e.Error.Code
}

func (t turn) data(v any) bool { return !t.isErr && json.Unmarshal([]byte(t.result), v) == nil }

type conv struct {
	first string
	turns []turn
}

func parseConv(req agent.ModelRequest) conv {
	var c conv
	if len(req.Messages) > 0 {
		c.first = blockText(req.Messages[0])
	}
	pending := map[string]int{}
	for _, msg := range req.Messages {
		for _, b := range msg.Content {
			switch b.Type {
			case "tool_use":
				var in map[string]any
				_ = json.Unmarshal(b.Input, &in)
				pending[b.ToolUseID] = len(c.turns)
				c.turns = append(c.turns, turn{name: b.ToolName, input: in})
			case "tool_result":
				if i, ok := pending[b.ToolUseID]; ok {
					c.turns[i].result, c.turns[i].isErr = b.Text, b.IsError
					delete(pending, b.ToolUseID)
				}
			}
		}
	}
	return c
}

// scenarioModel is one scenario's policy. The default policy books the
// cheapest offer of the first merchant in merchants that works, like a
// competent model would; hooks and custom override it for the odd scenarios.
type scenarioModel struct {
	tag       string
	date      string
	budgetUSD string
	merchants []string
	// beforePay runs just before the model asks for pay (test-side effects
	// such as pausing mining). It gets the quote id.
	beforePay func(quoteID string)
	// custom, when it returns ok, replaces the default decision.
	custom func(c conv) (agent.ModelResponse, bool)

	// beforeSearch runs just before the model asks for search_flights.
	beforeSearch func(merchant string)

	mu    sync.Mutex
	calls int
	reqs  []agent.ModelRequest // runner requests received
}

// runnerRequests returns the runner requests this policy answered.
func (p *scenarioModel) runnerRequests() []agent.ModelRequest {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]agent.ModelRequest(nil), p.reqs...)
}

func (p *scenarioModel) search(merchant string) agent.ModelResponse {
	if p.beforeSearch != nil {
		p.beforeSearch(merchant)
	}
	return call(agent.ToolSearchFlights, map[string]any{"merchant": merchant})
}

func (p *scenarioModel) draft() agent.ModelResponse {
	r, _ := agent.ScriptToolCall(agent.ToolProposeFlight, map[string]any{
		"origin": "TPE", "destination": "NRT", "date": p.date, "cabin": "economy", "adults": 1, "maxStops": 1,
		"budgetUsd": p.budgetUSD, "note": "e2e:" + p.tag, "missing": []string{},
	})(agent.ModelRequest{})
	return r
}

var callSeq struct {
	sync.Mutex
	n int
}

// call is a tool_use response with a unique id.
func call(tool string, input any) agent.ModelResponse {
	callSeq.Lock()
	callSeq.n++
	id := fmt.Sprintf("toolu_e2e_%d", callSeq.n)
	callSeq.Unlock()
	b, _ := json.Marshal(input)
	return agent.ModelResponse{
		Content:    []agent.Block{{Type: "text", Text: "Calling " + tool + "."}, {Type: "tool_use", ToolUseID: id, ToolName: tool, Input: b}},
		StopReason: "tool_use", InputTokens: 1000, OutputTokens: 50,
	}
}

func finish(outcome, summary string) agent.ModelResponse {
	return call(agent.ToolFinish, map[string]string{"outcome": outcome, "summary": summary})
}

func (p *scenarioModel) pay(quoteID string) agent.ModelResponse {
	if p.beforePay != nil {
		p.beforePay(quoteID)
	}
	return call(agent.ToolPay, map[string]string{"quoteId": quoteID})
}

type offersResult struct {
	Merchant string `json:"merchant"`
	Offers   []struct {
		OfferID string `json:"offerId"`
	} `json:"offers"`
}

type quoteRes struct {
	QuoteID  string `json:"quoteId"`
	Merchant string `json:"merchant"`
}

type payRes struct {
	Status    string `json:"status"`
	OrderKey  string `json:"orderKey"`
	ErrorName string `json:"errorName"`
}

type orderRes struct {
	OrderKey         string `json:"orderKey"`
	Status           string `json:"status"`
	BookingReference string `json:"bookingReference"`
	Failure          string `json:"failure"`
	FailureText      string `json:"failureText"`
}

func (p *scenarioModel) nextMerchant(after string) (string, bool) {
	for i, m := range p.merchants {
		if m == after && i+1 < len(p.merchants) {
			return p.merchants[i+1], true
		}
	}
	return "", false
}

// paidOrder is the order key of the last paid pay result (or the resume summary's).
func paidOrder(c conv) string {
	for i := len(c.turns) - 1; i >= 0; i-- {
		var r payRes
		if c.turns[i].name == agent.ToolPay && c.turns[i].data(&r) && r.Status == "paid" {
			return r.OrderKey
		}
	}
	if m := orderKeyRE.FindStringSubmatch(c.first); m != nil {
		return m[1]
	}
	return ""
}

func (p *scenarioModel) next(c conv) agent.ModelResponse {
	if p.custom != nil {
		if r, ok := p.custom(c); ok {
			return r
		}
	}
	if len(c.turns) == 0 {
		if strings.HasPrefix(c.first, "Resuming") {
			if k := paidOrder(c); k != "" {
				return call(agent.ToolOrderStatus, map[string]string{"orderKey": k})
			}
			if m := pendingRE.FindStringSubmatch(c.first); m != nil {
				return call(agent.ToolPay, map[string]string{"quoteId": m[1]})
			}
		}
		return p.search(p.merchants[0])
	}
	last := c.turns[len(c.turns)-1]
	switch last.name {
	case agent.ToolSearchFlights:
		var r offersResult
		if !last.data(&r) || len(r.Offers) == 0 {
			cur, _ := last.input["merchant"].(string)
			if m, ok := p.nextMerchant(cur); ok {
				return p.search(m)
			}
			return finish("gave_up", "No merchant had a matching flight.")
		}
		return call(agent.ToolGetQuote, map[string]string{"merchant": r.Merchant, "offerId": r.Offers[0].OfferID})
	case agent.ToolGetQuote:
		var q quoteRes
		if !last.data(&q) {
			return finish("gave_up", "The quote could not be used ("+last.code()+"); the fare does not fit the task's budget.")
		}
		return p.pay(q.QuoteID)
	case agent.ToolPay:
		var r payRes
		if !last.data(&r) {
			return finish("gave_up", "The payment did not go through ("+last.code()+").")
		}
		switch r.Status {
		case "paid":
			return call(agent.ToolOrderStatus, map[string]string{"orderKey": r.OrderKey})
		case "pending":
			q, _ := last.input["quoteId"].(string)
			return call(agent.ToolPay, map[string]string{"quoteId": q})
		case "rejected":
			// Blocked by the vault: move on to the next merchant.
			var lastMerchant string
			for i := len(c.turns) - 1; i >= 0; i-- {
				var q quoteRes
				if c.turns[i].name == agent.ToolGetQuote && c.turns[i].data(&q) {
					lastMerchant = q.Merchant
					break
				}
			}
			if m, ok := p.nextMerchant(lastMerchant); ok {
				return p.search(m)
			}
			return finish("gave_up", "The vault blocked the payment ("+r.ErrorName+").")
		default:
			return finish("gave_up", "The owner declined the purchase.")
		}
	case agent.ToolOrderStatus:
		var o orderRes
		if !last.data(&o) {
			return finish("gave_up", "The order status could not be read ("+last.code()+").")
		}
		switch o.Status {
		case "fulfilled", "released":
			if o.BookingReference != "" {
				return finish("booked", "Booked the cheapest economy flight TPE to NRT; booking reference "+o.BookingReference+".")
			}
			return call(agent.ToolOrderStatus, map[string]string{"orderKey": o.OrderKey})
		case "funded", "booking", "quoted":
			return call(agent.ToolOrderStatus, map[string]string{"orderKey": o.OrderKey})
		case "cancelling":
			time.Sleep(time.Second) // a real model takes a while too; keeps merchant polling low
			return call(agent.ToolOrderStatus, map[string]string{"orderKey": o.OrderKey})
		default:
			return finish("gave_up", fmt.Sprintf("The booking failed (%s: %s); the payment was refunded to the vault.", o.Failure, o.FailureText))
		}
	case agent.ToolFinish:
		if k := paidOrder(c); k != "" {
			return call(agent.ToolOrderStatus, map[string]string{"orderKey": k})
		}
		return finish("gave_up", "Nothing could be booked.")
	}
	return call(agent.ToolCheckBudget, map[string]any{})
}
