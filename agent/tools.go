package agent

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/vaultops"
	"github.com/UranusLin/errand-pay/merchants/aevumair"
)

const (
	maxRunnerInput   = 4 << 10
	maxMerchantText  = 120
	maxSearchResult  = 8 << 10
	maxOffersIn      = 50
	defaultResults   = 5
	payDeadlineAhead = 5 * 60
	maxPayAttempts   = 2
	maxFinishSummary = 1000
	// maxMerchantArg fits a 64-rune display name plus the short-address
	// suffix that tells duplicate names apart.
	maxMerchantArg = 96
	// A quote's expiry and fulfilment deadline may be at most this far past
	// the chain head (seconds; inclusive).
	maxQuoteAhead  = 60 * 60
	maxFulfilAhead = 24 * 60 * 60
)

var idRE = regexp.MustCompile(`^[A-Za-z0-9_\-:.]{1,120}$`)

// nonRetryable are the vault errors after which a quote is never paid again.
var nonRetryable = map[string]string{
	"NotAllowedPayee":    "the merchant is not on the vault's payee allowlist or not in this task",
	"OverIntentMax":      "the amount is above the task's maximum per purchase",
	"BudgetExceeded":     "the amount is above the task's remaining budget",
	"DailyLimitExceeded": "the amount is above the vault's remaining daily limit",
	"IntentMismatch":     "the quote is not for this task's intent",
	"TaskExpired":        "the task has expired",
	"TaskIsClosed":       "the task was closed by the owner",
	"VaultPaused":        "the owner paused the vault",
	"CartUsed":           "this quote was already used",
	"CartExpired":        "the quote expired",
	"InvalidSignature":   "a signature was not accepted",
	"NonceUsed":          "the payment authorisation was already used",
}

// ---- tool plumbing -------------------------------------------------------------

type toolError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// toolOutcome is a tool's result: data (sent as JSON), a tool error, or the end of the run.
type toolOutcome struct {
	data    any
	err     *toolError
	end     error
	summary string
}

func terr(code, format string, args ...any) toolOutcome {
	return toolOutcome{err: &toolError{Code: code, Message: fmt.Sprintf(format, args...)}}
}

func (o toolOutcome) block(id string) Block {
	if o.err != nil {
		return toolErrorBlock(id, o.err.Code, o.err.Message)
	}
	b, err := json.Marshal(o.data)
	if err != nil {
		return toolErrorBlock(id, "internal", "the result could not be encoded")
	}
	return Block{Type: "tool_result", ToolUseID: id, Text: string(b)}
}

func toolErrorBlock(id, code, msg string) Block {
	b, _ := json.Marshal(map[string]toolError{"error": {Code: code, Message: msg}})
	return Block{Type: "tool_result", ToolUseID: id, Text: string(b), IsError: true}
}

// decodeInput parses untrusted tool input into an object of raw fields.
func decodeInput(raw json.RawMessage) (map[string]json.RawMessage, *toolError) {
	if len(raw) > maxRunnerInput {
		return nil, &toolError{"invalid_input", "the tool input is too large"}
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		raw = json.RawMessage(`{}`)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, &toolError{"invalid_input", "the tool input must be a JSON object"}
	}
	return m, nil
}

func strField(m map[string]json.RawMessage, name string, required bool) (string, *toolError) {
	raw, ok := m[name]
	if !ok {
		if required {
			return "", &toolError{"invalid_input", fmt.Sprintf("%s is required", name)}
		}
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", &toolError{"invalid_input", fmt.Sprintf("%s must be a string", name)}
	}
	return s, nil
}

// execTool validates and runs one tool call, recording tool_call and tool_result steps.
func (rn *run) execTool(ctx context.Context, use Block) toolOutcome {
	if err := rn.capCheck(counters.beforeTool); err != nil {
		return toolOutcome{end: err}
	}
	rn.st.c.ToolCalls++
	name := use.ToolName
	in, ierr := decodeInput(use.Input)
	args, out := rn.validate(name, in, ierr)
	if name == ToolSearchFlights && out.err == nil {
		rn.st.c.Searches++
	}
	call := stepToolCall{Turn: rn.st.c.Turns, ID: clip(use.ToolUseID, 80), Name: clip(name, 40), Args: args, Invalid: out.err != nil}
	if err := rn.step(ctx, StepToolCall, call); err != nil {
		return toolOutcome{end: err}
	}
	if out.err == nil && out.end == nil {
		out = rn.safeDispatch(ctx, name, args)
	}
	if out.end != nil {
		var re *runEnd
		var ce *capError
		if !errors.As(out.end, &re) && !errors.As(out.end, &ce) {
			return out // store failure or cancellation: nothing more to record
		}
	}
	rn.tick()
	res := stepToolResult{ID: clip(use.ToolUseID, 80), Name: clip(name, 40), OK: out.err == nil && out.end == nil, ActiveMs: rn.st.c.ActiveMs}
	switch {
	case out.err != nil:
		res.Code, res.Summary = out.err.Code, clip(out.err.Message, maxSummaryRunes)
	case out.end != nil && finishedOK(name, out.end):
		res.OK, res.Summary = true, "booked"
	case out.end != nil:
		res.Code, res.Summary = "run_ended", clip(out.end.Error(), maxSummaryRunes)
	default:
		res.Summary = clip(out.summary, maxSummaryRunes)
		if b, err := json.Marshal(out.data); err == nil {
			res.Data = b
		}
	}
	if err := rn.step(ctx, StepToolResult, res); err != nil {
		return toolOutcome{end: err}
	}
	return out
}

// finishedOK reports a finish call that ended the run as succeeded: the tool
// worked, so its result step reads ok (not "run_ended").
func finishedOK(name string, end error) bool {
	var re *runEnd
	return name == ToolFinish && errors.As(end, &re) && re.status == StatusSucceeded
}

// Validated tool arguments (what tool_call steps record).
type (
	searchArgs struct {
		Merchant      string   `json:"merchant"`
		MaxResults    int      `json:"maxResults"`
		IgnoredFields []string `json:"ignoredFields,omitempty"`
	}
	quoteArgs struct {
		Merchant string `json:"merchant"`
		OfferID  string `json:"offerId"`
	}
	payArgs struct {
		QuoteID string `json:"quoteId"`
	}
	orderArgs struct {
		OrderKey string `json:"orderKey"`
	}
	finishArgs struct {
		Outcome string `json:"outcome"`
		Summary string `json:"summary"`
	}
)

// validate turns untrusted input into typed arguments or a tool error.
func (rn *run) validate(name string, in map[string]json.RawMessage, ierr *toolError) (any, toolOutcome) {
	if ierr != nil {
		return map[string]any{"invalid": true}, toolOutcome{err: ierr}
	}
	bad := func(e *toolError) (any, toolOutcome) { return map[string]any{"invalid": true}, toolOutcome{err: e} }
	switch name {
	case ToolSearchFlights:
		m, e := strField(in, "merchant", true)
		if e != nil {
			return bad(e)
		}
		a := searchArgs{Merchant: clip(m, maxMerchantArg), MaxResults: defaultResults}
		if raw, ok := in["maxResults"]; ok {
			var n int
			if json.Unmarshal(raw, &n) != nil || n < 1 || n > 10 {
				return bad(&toolError{"invalid_input", "maxResults must be an integer from 1 to 10"})
			}
			a.MaxResults = n
		}
		for _, f := range []string{"origin", "destination", "date", "cabin", "adults", "maxStops", "stops", "passengers"} {
			if _, ok := in[f]; ok {
				a.IgnoredFields = append(a.IgnoredFields, f)
			}
		}
		return a, toolOutcome{}
	case ToolGetQuote:
		m, e := strField(in, "merchant", true)
		if e != nil {
			return bad(e)
		}
		o, e := strField(in, "offerId", true)
		if e != nil {
			return bad(e)
		}
		if !idRE.MatchString(o) {
			return bad(&toolError{"invalid_input", "offerId is not a valid offer id"})
		}
		return quoteArgs{Merchant: clip(m, maxMerchantArg), OfferID: o}, toolOutcome{}
	case ToolCheckBudget:
		return map[string]any{}, toolOutcome{}
	case ToolPay:
		q, e := strField(in, "quoteId", true)
		if e != nil {
			return bad(e)
		}
		if !idRE.MatchString(q) {
			return bad(&toolError{"unknown_quote", "that quoteId does not exist in this task"})
		}
		return payArgs{QuoteID: q}, toolOutcome{}
	case ToolOrderStatus:
		k, e := strField(in, "orderKey", true)
		if e != nil {
			return bad(e)
		}
		if b, err := hexutil.Decode(k); err != nil || len(b) != 32 {
			return bad(&toolError{"invalid_input", "orderKey must be a 0x-prefixed 32-byte hex string"})
		}
		return orderArgs{OrderKey: common.HexToHash(k).Hex()}, toolOutcome{}
	case ToolFinish:
		o, e := strField(in, "outcome", true)
		if e != nil {
			return bad(e)
		}
		if o != "booked" && o != "gave_up" {
			return bad(&toolError{"invalid_input", `outcome must be "booked" or "gave_up"`})
		}
		s, e := strField(in, "summary", true)
		if e != nil {
			return bad(e)
		}
		return finishArgs{Outcome: o, Summary: clip(strings.TrimSpace(s), maxFinishSummary)}, toolOutcome{}
	}
	return map[string]any{"unknown": true}, terr("unknown_tool", "there is no tool named %q", clip(name, 40))
}

// safeDispatch runs a tool; a panic becomes the tool error internal_error,
// an error step with a constant message and one server-side log with the stack.
func (rn *run) safeDispatch(ctx context.Context, name string, args any) (out toolOutcome) {
	defer func() {
		if p := recover(); p != nil {
			rn.log.Error("agent tool panicked", "tool", name, "panicType", fmt.Sprintf("%T", p), "stack", sanitizeStack(debug.Stack()))
			if err := rn.step(ctx, StepError, stepError{Code: "internal_error", Message: "a tool failed with an internal error"}); err != nil {
				out = toolOutcome{end: err}
				return
			}
			out = terr("internal_error", "the tool failed with an internal error")
		}
	}()
	return rn.dispatch(ctx, name, args)
}

func (rn *run) dispatch(ctx context.Context, name string, args any) toolOutcome {
	if rn.inGrace() && (name == ToolPay || name == ToolGetQuote || name == ToolSearchFlights) {
		return terr("concluding_only", "the run is past its limits and may only conclude: use order_status, check_budget or finish")
	}
	switch a := args.(type) {
	case searchArgs:
		return rn.searchFlights(ctx, a)
	case quoteArgs:
		return rn.getQuote(ctx, a)
	case payArgs:
		return rn.pay(ctx, a.QuoteID)
	case orderArgs:
		return rn.orderStatus(ctx, common.HexToHash(a.OrderKey))
	case finishArgs:
		return rn.finishTool(ctx, a)
	}
	if name == ToolCheckBudget {
		return rn.checkBudget(ctx)
	}
	return terr("unknown_tool", "there is no tool named %q", clip(name, 40))
}

// problemSentences are our own words for the merchant's problem types; the
// merchant's free-text detail never reaches the model.
var problemSentences = map[string]string{
	"validation":         "the merchant rejected the request as invalid",
	"invalid-json":       "the merchant could not read the request",
	"body-too-large":     "the merchant rejected the request size",
	"not-found":          "the merchant does not know that item",
	"offer-not-found":    "the merchant no longer has that offer; search again",
	"offer-expired":      "the offer has expired; search again",
	"offer-unusable":     "the merchant cannot sell that offer; choose another",
	"offer-not-bookable": "the merchant cannot book that offer; choose another",
	"unknown-vault":      "the merchant does not recognise the vault",
	"too-many-quotes":    "the merchant has too many open quotes for this vault; use an existing quote or wait",
	"rate-limited":       "the merchant is rate limiting requests; wait and try again",
	"upstream":           "the merchant's airline or chain connection failed; try again later",
	"internal":           "the merchant had an internal error; try again later",
}

// merchantError turns a merchant failure into a tool error made only of our
// own sentences; the merchant's detail is logged (bounded, redacted) only.
func (rn *run) merchantError(err error) toolOutcome {
	var ae *AirError
	if errors.As(err, &ae) {
		if ae.Reason == "busy" {
			return terr("merchant_busy", "the merchant is busy right now (too many requests); wait a little, then try again")
		}
		if ae.Reason == "problem" {
			if ae.Detail != "" {
				rn.log.Info("merchant problem", "status", ae.Status, "type", ae.Type, "detail", RedactString(clip(ae.Detail, 200), rn.secret))
			}
			msg, ok := problemSentences[ae.Type]
			slug := ae.Type
			if !ok {
				msg, slug = "the merchant reported a problem", "other"
			}
			return toolOutcome{err: &toolError{Code: "merchant_error", Message: fmt.Sprintf("%s (%d %s)", msg, ae.Status, slug)}}
		}
		return terr("merchant_unavailable", "the merchant could not be used (%s)", ae.Reason)
	}
	return terr("merchant_unavailable", "the merchant could not be reached")
}

func (rn *run) names() string {
	ns := make([]string, len(rn.merchants))
	for i, m := range rn.merchants {
		b, _ := json.Marshal(m.Name)
		ns[i] = string(b)
	}
	return strings.Join(ns, ", ")
}

// ---- search_flights -------------------------------------------------------------

type offerSummary struct {
	OfferID      string `json:"offerId"`
	Carrier      string `json:"carrier"`
	FlightNumber string `json:"flightNumber"`
	DepartLocal  string `json:"departLocal"`
	ArriveLocal  string `json:"arriveLocal"`
	Stops        int    `json:"stops"`
	PriceUSD     string `json:"priceUsd"`
	Amount       string `json:"amount"` // tUSD8
	AmountBase   string `json:"amountBaseUnits"`
	Display      string `json:"display"`
}

// note is what the run remembers of an offer shown to the model.
func (o offerSummary) note(merchant string) offerNote {
	n := offerNote{Merchant: merchant, OfferID: o.OfferID, Flight: flightLabel(o.Carrier, o.FlightNumber), PriceUSD: o.PriceUSD, Display: o.Display}
	if v, ok := new(big.Int).SetString(o.AmountBase, 10); ok {
		n.Amount = v
	}
	return n
}

type searchResult struct {
	Merchant      string         `json:"merchant"`
	Offers        []offerSummary `json:"offers"`
	Dropped       int            `json:"droppedInvalid,omitempty"`
	Truncated     int            `json:"truncated,omitempty"`
	IgnoredFields []string       `json:"ignoredFields,omitempty"`
	Note          string         `json:"note"`
}

func (rn *run) searchFlights(ctx context.Context, a searchArgs) toolOutcome {
	m, ok := rn.merchantByName(a.Merchant)
	if !ok {
		return terr("unknown_merchant", "no merchant named %q in this task; use one of: %s", a.Merchant, rn.names())
	}
	if over := rn.st.c.Searches - rn.s.r.lim.MaxSearches; over > 0 {
		// Searches 7, 8 and 9 get search_limit; the 10th ends the run.
		if over > maxOverSearches {
			return toolOutcome{end: rn.capEnd(capErr("stopped: the run reached its limit of %d flight searches", rn.s.r.lim.MaxSearches))}
		}
		return terr("search_limit", "no more searches in this task; choose from what you have or finish")
	}
	if m.BaseURL == "" {
		return terr("merchant_unavailable", "the merchant is not reachable right now")
	}
	c := rn.cons
	resp, err := rn.s.r.d.Air.Search(ctx, m.BaseURL, AirSearchRequest{
		Origin: c.Origin, Destination: c.Destination, Date: c.Date, Cabin: c.Cabin, Adults: c.Adults, MaxStops: c.MaxStops,
	})
	if err != nil {
		if ctx.Err() != nil {
			return toolOutcome{end: ctx.Err()}
		}
		return rn.merchantError(err)
	}
	offers := resp.Offers
	if len(offers) > maxOffersIn {
		offers = offers[:maxOffersIn]
	}
	type ranked struct {
		s   offerSummary
		amt *big.Int
	}
	var good []ranked
	dropped := 0
	seen := map[string]bool{}
	for _, o := range offers {
		it := o.Item
		if o.OfferID != it.OfferID || seen[o.OfferID] || it.Validate() != nil || it.Satisfies(c) != nil || !sameRate(it.Rate, rn.rate) {
			dropped++
			continue
		}
		amt, err := commerce.ToBaseUnits(it.PriceUSD, it.Rate)
		if err != nil {
			dropped++
			continue
		}
		seen[o.OfferID] = true
		good = append(good, ranked{offerSummary{
			OfferID: it.OfferID, Carrier: it.Carrier, FlightNumber: it.FlightNumber,
			DepartLocal: localTime(it.DepartAt), ArriveLocal: localTime(it.ArriveAt), Stops: it.Stops,
			PriceUSD: it.PriceUSD, Amount: formatTUSD8(amt), AmountBase: amt.String(), Display: commerce.FormatDual(it.PriceUSD, amt, it.Rate),
		}, amt})
	}
	sort.SliceStable(good, func(i, j int) bool {
		if d := good[i].amt.Cmp(good[j].amt); d != 0 {
			return d < 0
		}
		return good[i].s.OfferID < good[j].s.OfferID
	})
	if len(good) > a.MaxResults {
		good = good[:a.MaxResults]
	}
	res := searchResult{
		Merchant: m.Name, Dropped: dropped, IgnoredFields: a.IgnoredFields,
		Note: "Route, date, cabin, passengers and stops come from the owner's confirmed constraints. Times are local at each airport.",
	}
	if len(a.IgnoredFields) > 0 {
		res.Note += " The fields you sent for those were ignored."
	}
	for _, g := range good {
		res.Offers = append(res.Offers, g.s)
	}
	for {
		b, _ := json.Marshal(res)
		if len(b) <= maxSearchResult || len(res.Offers) == 0 {
			break
		}
		res.Offers = res.Offers[:len(res.Offers)-1]
		res.Truncated++
	}
	for _, o := range res.Offers {
		rn.st.addOffer(m.Name, o.note(m.Name))
	}
	return toolOutcome{data: res, summary: fmt.Sprintf("%s: %d offers", m.Name, len(res.Offers))}
}

// flightLabel is the flight as shown to people: the merchant's flight number,
// which already starts with the carrier code ("ZZ0166", validated by
// commerce.FlightItem), so the carrier is not repeated; a number without its
// carrier prefix gets it ("ZZ 0166").
func flightLabel(carrier, number string) string {
	if strings.HasPrefix(number, carrier) {
		return number
	}
	return carrier + " " + number
}

// localTime renders an RFC 3339 time labelled Z (merchant convention: local
// airport time) as "2006-01-02 15:04".
func localTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return clip(s, 40)
	}
	return t.Format("2006-01-02 15:04")
}

// sameRate compares two rate strings by value.
func sameRate(a, b string) bool {
	x, err1 := commerce.ToBaseUnits("1", a)
	y, err2 := commerce.ToBaseUnits("1", b)
	return err1 == nil && err2 == nil && x.Cmp(y) == 0
}

// ---- quotes: get_quote and the shared verification -----------------------------

type quoteResult struct {
	QuoteID       string `json:"quoteId"`
	Merchant      string `json:"merchant"`
	PriceUSD      string `json:"priceUsd"`
	Amount        string `json:"amount"`
	Display       string `json:"display"`
	ExpiresAt     string `json:"expiresAt"`
	NeedsApproval bool   `json:"needsApproval"`
}

// verifiedQuote is a quote that passed every check.
type verifiedQuote struct {
	cart          eip712.Cart
	sig           []byte
	item          commerce.FlightItem
	merchant      runMerchant
	display       string
	needsApproval bool
}

// verifyQuote checks a merchant quote against the task, the constraints and
// the live vault state; a failure names the check. get_quote runs it before
// saving and pay re-runs it on the stored copy.
func (rn *run) verifyQuote(ctx context.Context, m runMerchant, quoteID string, cart eip712.Cart, sig []byte, item commerce.FlightItem) (verifiedQuote, *toolError) {
	fail := func(code, msg string) (verifiedQuote, *toolError) {
		return verifiedQuote{}, &toolError{Code: code, Message: "the quote failed verification: " + msg}
	}
	if !idRE.MatchString(quoteID) {
		return fail("bad_quote_id", "the quote id is malformed")
	}
	if cart.Amount == nil || cart.Amount.Sign() <= 0 {
		return fail("amount_mismatch", "the cart amount is not positive")
	}
	digest, err := eip712.CartDigest(eip712.VaultDomain(rn.s.r.d.ChainID, rn.task.Vault), cart)
	if err != nil {
		return fail("bad_cart", "the cart cannot be encoded")
	}
	if signer, err := eip712.Recover(digest, sig); err != nil || signer != m.Address {
		return fail("bad_signature", "the merchant signature does not match the merchant's address")
	}
	if cart.Merchant != m.Address {
		return fail("merchant_mismatch", "the cart names another merchant")
	}
	if cart.TaskID != rn.chainTask {
		return fail("task_mismatch", "the cart is for another task")
	}
	if cart.IntentHash != rn.intentHash {
		return fail("intent_mismatch", "the cart is for another intent")
	}
	if cart.OrderID != commerce.OrderID(m.Address, quoteID) {
		return fail("order_id_mismatch", "the cart's order id does not belong to this quote")
	}
	if err := item.Validate(); err != nil {
		return fail("item_invalid", "the flight item is malformed")
	}
	if err := item.Satisfies(rn.cons); err != nil {
		var me *commerce.MismatchError
		if errors.As(err, &me) {
			return fail("constraints_mismatch", fmt.Sprintf("the flight does not match the owner's constraints (%s)", me.Field))
		}
		return fail("constraints_mismatch", "the flight does not match the owner's constraints")
	}
	if cart.ItemsHash != item.Hash() {
		return fail("items_hash_mismatch", "the cart does not commit to this flight")
	}
	if !sameRate(item.Rate, rn.rate) {
		return fail("rate_mismatch", "the quote uses another demo rate")
	}
	want, err := commerce.ToBaseUnits(item.PriceUSD, item.Rate)
	if err != nil || want.Cmp(cart.Amount) != 0 {
		return fail("amount_mismatch", "the cart amount does not equal the flight price at the demo rate")
	}
	vs := rn.s.r.d.Vault
	t, err := vs.Task(ctx, rn.task.Vault, rn.chainTask)
	if err != nil {
		return verifiedQuote{}, &toolError{"chain_unavailable", "the vault could not be read; try again"}
	}
	if t.MaxPerPurchase == nil || cart.Amount.Cmp(t.MaxPerPurchase) > 0 {
		return fail("over_max_per_purchase", "the price is above the task's maximum per purchase")
	}
	remaining := new(big.Int).Sub(t.Budget, t.Spent)
	if cart.Amount.Cmp(remaining) > 0 {
		return fail("over_budget", "the price is above the task's remaining budget")
	}
	head, err := vs.HeadTime(ctx)
	if err != nil {
		return verifiedQuote{}, &toolError{"chain_unavailable", "the chain time could not be read; try again"}
	}
	if cart.Expiry <= head {
		return fail("quote_expired", "the quote has expired; get a new quote")
	}
	if cart.FulfillBy <= cart.Expiry {
		return fail("bad_fulfil_window", "the merchant's fulfilment deadline is not after the quote expiry")
	}
	// The escrow does not bound these: a far deadline would let an
	// allowlisted merchant hold the payment in escrow for that long.
	if cart.Expiry > head+maxQuoteAhead {
		return fail("bad_fulfil_window", "the quote expires too far in the future; choose another offer")
	}
	if cart.FulfillBy > head+maxFulfilAhead {
		return fail("bad_fulfil_window", "the merchant's fulfilment deadline is too far in the future; choose another offer")
	}
	rules, err := vs.Rules(ctx, rn.task.Vault)
	if err != nil {
		return verifiedQuote{}, &toolError{"chain_unavailable", "the vault rules could not be read; try again"}
	}
	return verifiedQuote{
		cart: cart, sig: sig, item: item, merchant: m,
		display:       commerce.FormatDual(item.PriceUSD, cart.Amount, item.Rate),
		needsApproval: rules.AutoApproveThreshold != nil && cart.Amount.Cmp(rules.AutoApproveThreshold) > 0,
	}, nil
}

func (rn *run) getQuote(ctx context.Context, a quoteArgs) toolOutcome {
	m, ok := rn.merchantByName(a.Merchant)
	if !ok {
		return terr("unknown_merchant", "no merchant named %q in this task; use one of: %s", a.Merchant, rn.names())
	}
	shown, ok := rn.st.offers[m.Name][a.OfferID]
	if !ok {
		return terr("unknown_offer", "offer %q was not returned by search_flights for %q in this task", a.OfferID, m.Name)
	}
	if m.BaseURL == "" {
		return terr("merchant_unavailable", "the merchant is not reachable right now")
	}
	q, err := rn.s.r.d.Air.Quote(ctx, m.BaseURL, AirQuoteRequest{
		OfferID: a.OfferID, Vault: rn.task.Vault, TaskID: rn.chainTask, IntentHash: rn.intentHash,
	})
	if err != nil {
		if ctx.Err() != nil {
			return toolOutcome{end: ctx.Err()}
		}
		return rn.merchantError(err)
	}
	cart, err := q.Cart.EIP712()
	if err != nil {
		return terr("amount_mismatch", "the quote failed verification: the cart amount is malformed")
	}
	if q.Item.OfferID != a.OfferID {
		return terr("offer_mismatch", "the quote failed verification: the quote is for another offer")
	}
	if shown.Amount == nil || cart.Amount.Cmp(shown.Amount) > 0 {
		// The price must not rise between the offer shown and the signed quote.
		quoted := commerce.FormatDual(q.Item.PriceUSD, cart.Amount, q.Item.Rate)
		return terr("price_changed", "the quoted price %s is higher than the offer shown in search (%s); the quote was not saved; search again for current prices", quoted, shown.Display)
	}
	vq, terr2 := rn.verifyQuote(ctx, m, q.QuoteID, cart, q.MerchantSig, q.Item)
	if terr2 != nil {
		return toolOutcome{err: terr2}
	}
	cartJSON, _ := json.Marshal(q.Cart)
	itemJSON, _ := json.Marshal(q.Item)
	err = rn.s.r.d.Store.SaveQuote(ctx, rn.task.ID, Quote{
		QuoteID: q.QuoteID, Merchant: m.Address, BaseURL: m.BaseURL, Cart: cartJSON, MerchantSig: q.MerchantSig, Item: itemJSON,
	})
	if err != nil && !errors.Is(err, ErrQuoteExists) {
		return toolOutcome{end: &errStore{err}}
	}
	if errors.Is(err, ErrQuoteExists) {
		// Never overwrite: the stored copy is what pay uses.
		return terr("quote_exists", "this quote id was already received; use it with pay")
	}
	res := quoteResult{
		QuoteID: q.QuoteID, Merchant: m.Name, PriceUSD: q.Item.PriceUSD, Amount: formatTUSD8(cart.Amount),
		Display: vq.display, ExpiresAt: time.Unix(int64(cart.Expiry), 0).UTC().Format(time.RFC3339), NeedsApproval: vq.needsApproval,
	}
	rn.st.addQuote(q.QuoteID, quoteNote{Merchant: m.Name, Display: vq.display})
	return toolOutcome{data: res, summary: fmt.Sprintf("quote %s: %s", q.QuoteID, vq.display)}
}

// loadQuote reads a stored quote of this task and re-verifies it.
func (rn *run) loadQuote(ctx context.Context, quoteID string) (verifiedQuote, *toolError, error) {
	q, err := rn.s.r.d.Store.GetQuote(ctx, rn.task.ID, quoteID)
	if errors.Is(err, ErrNotFound) {
		return verifiedQuote{}, &toolError{"unknown_quote", "that quoteId does not exist in this task; use a quoteId returned by get_quote"}, nil
	}
	if err != nil {
		return verifiedQuote{}, nil, &errStore{err}
	}
	m, ok := rn.merchantByAddr(q.Merchant)
	if !ok {
		return verifiedQuote{}, &toolError{"unknown_merchant", "the quote's merchant is not part of this task"}, nil
	}
	var cv aevumair.CartView
	var item commerce.FlightItem
	if json.Unmarshal(q.Cart, &cv) != nil || json.Unmarshal(q.Item, &item) != nil {
		return verifiedQuote{}, &toolError{"bad_quote", "the stored quote is unreadable"}, nil
	}
	cart, err := cv.EIP712()
	if err != nil {
		return verifiedQuote{}, &toolError{"bad_quote", "the stored quote is unreadable"}, nil
	}
	vq, te := rn.verifyQuote(ctx, m, q.QuoteID, cart, q.MerchantSig, item)
	return vq, te, nil
}

// ---- check_budget ---------------------------------------------------------------

type amountView struct {
	TUSD8 string `json:"tusd8"`
	Base  string `json:"baseUnits"`
}

func amountOf(v *big.Int) amountView {
	if v == nil {
		v = new(big.Int)
	}
	return amountView{TUSD8: formatTUSD8(v), Base: v.String()}
}

func (rn *run) checkBudget(ctx context.Context) toolOutcome {
	vs := rn.s.r.d.Vault
	t, err := vs.Task(ctx, rn.task.Vault, rn.chainTask)
	if err != nil {
		return terr("chain_unavailable", "the vault could not be read; try again")
	}
	rules, err1 := vs.Rules(ctx, rn.task.Vault)
	today, err2 := vs.RemainingToday(ctx, rn.task.Vault)
	if err1 != nil || err2 != nil {
		return terr("chain_unavailable", "the vault could not be read; try again")
	}
	remaining := new(big.Int).Sub(t.Budget, t.Spent)
	res := map[string]any{
		"budget": amountOf(t.Budget), "committed": amountOf(t.Spent), "remaining": amountOf(remaining),
		"maxPerPurchase": amountOf(t.MaxPerPurchase), "vaultRemainingToday": amountOf(today),
		"autoApproveThreshold": amountOf(rules.AutoApproveThreshold),
		"expiresAt":            time.Unix(int64(t.Expiry), 0).UTC().Format(time.RFC3339),
		"taskClosed":           t.Closed, "vaultPaused": rules.Paused,
	}
	return toolOutcome{data: res, summary: "remaining " + formatTUSD8(remaining) + " tUSD8"}
}

// ---- pay --------------------------------------------------------------------------

type payResult struct {
	Status     string `json:"status"` // paid | needs_approval | declined | rejected | pending
	OrderKey   string `json:"orderKey,omitempty"`
	ApprovalID uint64 `json:"approvalId,omitempty"`
	ErrorName  string `json:"errorName,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Message    string `json:"message,omitempty"`
}

// PayIdempotencyKey is the relayer key of a payment attempt. It is derived
// from the task and quote, so a restart re-attaches to the same submission.
func PayIdempotencyKey(task uuid.UUID, quoteID string, attempt int) string {
	return fmt.Sprintf("agent:%s:pay:%s:%d", task, quoteID, attempt)
}

func (rn *run) pay(ctx context.Context, quoteID string) toolOutcome {
	// At most one unresolved payment per run: while one is in flight only a
	// pay on that same quote is allowed, and it re-attaches.
	if q := rn.st.unresolvedQuote(); q != "" && q != quoteID {
		return terr("payment_in_flight", "the payment for quote %q is not resolved yet; call pay on that quote to check it; no other quote can be paid until it is", q)
	}
	if rn.st.paid != nil && rn.st.paid.QuoteID != quoteID {
		return terr("already_paid", "a payment already succeeded in this task; use order_status and finish")
	}
	ps := rn.st.pays[quoteID]
	attempt := 1
	if ps != nil {
		attempt = ps.Attempt + 1
		switch {
		case ps.Blocked:
			return terr("quote_blocked", "the vault rejected this quote (%s); do not retry it, consider another merchant", ps.ErrorName)
		case ps.Status == "paid":
			return terr("already_paid", "this quote is already paid; use order_status and finish")
		case ps.Status == "declined":
			return terr("quote_declined", "the owner declined this purchase; choose another offer")
		case ps.Status == "needs_approval":
			// Never signs: the payment waits for the owner (parks again).
			if rn.st.pending != nil {
				return rn.park(ctx)
			}
			return terr("payment_in_flight", "this payment waits for the owner's approval")
		case ps.Status == "submitted" && ps.RelayID != uuid.Nil:
			return rn.payAttach(ctx, quoteID)
		case ps.Status == "submitting" || ps.Status == "unknown":
			out, notReceived := rn.resolveSubmission(ctx, quoteID)
			if !notReceived {
				return out
			}
			attempt = ps.Attempt // confirmed never received: the same key may be submitted
		case ps.Attempt >= maxPayAttempts:
			return terr("retry_exhausted", "this quote could not be paid after %d attempts; consider another offer", maxPayAttempts)
		}
	}
	vq, te, err := rn.loadQuote(ctx, quoteID)
	if err != nil {
		return toolOutcome{end: err}
	}
	if te != nil {
		return toolOutcome{err: te}
	}
	key := PayIdempotencyKey(rn.task.ID, quoteID, attempt)
	// Write-ahead: the intent is persisted before anything is signed, so a
	// crash between the relayer accepting the op and our next write still
	// leaves this payment unresolved (resolved later by an idempotency lookup).
	// Live-only: a task cancelled or closed meanwhile gets no payment.
	if live, e := rn.recordPaymentIfLive(ctx, vq, quoteID, stepPayment{Attempt: attempt, Status: "submitting", IdempotencyKey: key}); e != nil {
		rn.log.Warn("agent payment intent not recorded", "quote", quoteID)
		return terr("payment_unavailable", "the payment could not be recorded; nothing was signed; try again")
	} else if !live {
		return toolOutcome{end: errNotLiveTask}
	}
	res, err := rn.s.r.d.Relayer.Lookup(ctx, key)
	switch {
	case err == nil:
		// Submitted before an interruption: re-attach, never re-sign.
	case errors.Is(err, relayer.ErrNotFound):
		res, err = rn.submit(ctx, vq, key)
		if err != nil {
			if ctx.Err() != nil {
				return toolOutcome{end: ctx.Err()}
			}
			rn.log.Warn("agent payment not submitted", "quote", quoteID, "err", err)
			if !preSubmit(err) {
				// The error came from inside the relayer submit: a row may
				// still be committing. Unknown until a later lookup settles it.
				return rn.resolveInsideSubmitError(ctx, vq, quoteID, key)
			}
			// Did the relayer keep a row anyway? Only a confirmed absence resolves the attempt.
			return rn.resolveAfterSubmitError(ctx, vq, quoteID, key)
		}
	default:
		if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{Status: "unknown", IdempotencyKey: key}); e != nil {
			return toolOutcome{end: e}
		}
		return terr("payment_unavailable", "the payment state is unknown; call pay again with the same quoteId to check it")
	}
	// Persist the relay id before waiting, so a restart re-attaches to it.
	if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{RelayTxID: res.ID.String(), Status: "submitted", IdempotencyKey: key}); e != nil {
		return toolOutcome{end: e}
	}
	return rn.settle(ctx, vq, quoteID, res)
}

func (rn *run) resolveAfterSubmitError(ctx context.Context, vq verifiedQuote, quoteID, key string) toolOutcome {
	found, err := rn.s.r.d.Relayer.Lookup(ctx, key)
	switch {
	case err == nil:
		if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{RelayTxID: found.ID.String(), Status: "submitted", IdempotencyKey: key}); e != nil {
			return toolOutcome{end: e}
		}
		return rn.settle(ctx, vq, quoteID, found)
	case errors.Is(err, relayer.ErrNotFound):
		if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{Status: "not_submitted", IdempotencyKey: key}); e != nil {
			return toolOutcome{end: e}
		}
		return rn.infraFailure(quoteID)
	default:
		if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{Status: "unknown", IdempotencyKey: key}); e != nil {
			return toolOutcome{end: e}
		}
		return terr("payment_unavailable", "the payment state is unknown; call pay again with the same quoteId to check it")
	}
}

// resolveInsideSubmitError handles an error from inside the relayer submit
// (after signing). The attempt is recorded "unknown" with the time, then
// resolved like any unknown payment: a "no row" lookup counts only once a
// second lookup at least Timing.SubmitRecheck later agrees.
func (rn *run) resolveInsideSubmitError(ctx context.Context, vq verifiedQuote, quoteID, key string) toolOutcome {
	p := stepPayment{Status: "unknown", IdempotencyKey: key, UncertainAt: rn.s.d.Now().UnixMilli()}
	if e := rn.recordPayment(ctx, vq, quoteID, p); e != nil {
		return toolOutcome{end: e}
	}
	out, notReceived := rn.resolveSubmission(ctx, quoteID)
	if notReceived {
		return rn.infraFailure(quoteID)
	}
	return out
}

// preSubmitError is a submit failure before anything reached the relayer
// (head time, nonce, hashing, signing): nothing can have been stored.
type preSubmitError struct{ err error }

func (e *preSubmitError) Error() string { return e.err.Error() }
func (e *preSubmitError) Unwrap() error { return e.err }

// preSubmit reports whether a submit error is known to precede the relayer
// insert: our own pre-relay steps, or vaultops' validation before it calls the
// relayer. Anything else may have left a row behind.
func preSubmit(err error) bool {
	var pe *preSubmitError
	if errors.As(err, &pe) {
		return true
	}
	for _, v := range []error{
		vaultops.ErrNoAction, vaultops.ErrDeadlineExpired, vaultops.ErrDeadlineTooFar, vaultops.ErrTaskMismatch,
		vaultops.ErrUnknownVault, vaultops.ErrVaultNotDeployed, vaultops.ErrTaskNotFound, vaultops.ErrBadSigner,
		vaultops.ErrSelectorNotAllowed, vaultops.ErrNestedRelay,
	} {
		if errors.Is(err, v) {
			return true
		}
	}
	return false
}

// resolveSubmission settles a "submitting" or "unknown" payment from the
// relayer: a row under its idempotency key is adopted (then waited for and
// classified); a confirmed absence makes it not_submitted (notReceived true:
// the same key may be submitted again); a failed lookup leaves it unresolved.
func (rn *run) resolveSubmission(ctx context.Context, quoteID string) (out toolOutcome, notReceived bool) {
	ps := rn.st.pays[quoteID]
	key := ps.Key
	if key == "" {
		key = PayIdempotencyKey(rn.task.ID, quoteID, ps.Attempt)
	}
	vq, te, err := rn.loadQuoteForSettle(ctx, quoteID)
	if err != nil {
		return toolOutcome{end: err}, false
	}
	if te != nil {
		return toolOutcome{err: te}, false
	}
	res, err := rn.s.r.d.Relayer.Lookup(ctx, key)
	switch {
	case err == nil:
		if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{RelayTxID: res.ID.String(), Status: "submitted", IdempotencyKey: key}); e != nil {
			return toolOutcome{end: e}, false
		}
		return rn.settle(ctx, vq, quoteID, res), false
	case errors.Is(err, relayer.ErrNotFound) && ps.UncertainAt != 0:
		// The submit failed inside the relayer: ask again once the recheck
		// time has passed since that failure.
		wait := time.Duration(ps.UncertainAt)*time.Millisecond + rn.s.r.tm.SubmitRecheck - time.Duration(rn.s.d.Now().UnixMilli())*time.Millisecond
		// Never longer than the recheck itself (a clock stepping back must not
		// stretch it), never negative.
		wait = min(max(wait, 0), rn.s.r.tm.SubmitRecheck)
		if wait > 0 {
			if err := rn.s.r.d.Sleep(ctx, wait); err != nil {
				return toolOutcome{end: ctx.Err()}, false
			}
		}
		res, err = rn.s.r.d.Relayer.Lookup(ctx, key)
		switch {
		case err == nil:
			if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{RelayTxID: res.ID.String(), Status: "submitted", IdempotencyKey: key}); e != nil {
				return toolOutcome{end: e}, false
			}
			return rn.settle(ctx, vq, quoteID, res), false
		case errors.Is(err, relayer.ErrNotFound):
			if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{Status: "not_submitted", IdempotencyKey: key}); e != nil {
				return toolOutcome{end: e}, false
			}
			return toolOutcome{}, true
		}
		if ctx.Err() != nil {
			return toolOutcome{end: ctx.Err()}, false
		}
		return terr("payment_unavailable", "the payment state is still unknown; call pay again with the same quoteId later"), false
	case errors.Is(err, relayer.ErrNotFound):
		if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{Status: "not_submitted", IdempotencyKey: key}); e != nil {
			return toolOutcome{end: e}, false
		}
		return toolOutcome{}, true
	default:
		if ctx.Err() != nil {
			return toolOutcome{end: ctx.Err()}, false
		}
		if ps.Status != "unknown" {
			if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{Status: "unknown", IdempotencyKey: key}); e != nil {
				return toolOutcome{end: e}, false
			}
		}
		return terr("payment_unavailable", "the payment state is still unknown; call pay again with the same quoteId later"), false
	}
}

func (rn *run) infraFailure(quoteID string) toolOutcome {
	if p := rn.st.pays[quoteID]; p != nil && p.Attempt >= maxPayAttempts {
		return terr("payment_unavailable", "payment could not be submitted and no retry is left for this quote")
	}
	return terr("payment_unavailable", "payment could not be submitted; you may try once more")
}

// submit signs the SessionOp for payCart with the session key and relays it in-process.
func (rn *run) submit(ctx context.Context, vq verifiedQuote, key string) (relayer.Result, error) {
	head, err := rn.s.r.d.Vault.HeadTime(ctx)
	if err != nil {
		return relayer.Result{}, &preSubmitError{err}
	}
	var nb [16]byte
	if _, err := rand.Read(nb[:]); err != nil {
		return relayer.Result{}, &preSubmitError{err}
	}
	req := vaultops.SessionOpRequest{
		Vault: rn.task.Vault, TaskID: rn.chainTask, Nonce: new(big.Int).SetBytes(nb[:]),
		Deadline: head + payDeadlineAhead, Action: vaultops.PayCart{Cart: vq.cart, MerchantSig: vq.sig}, IdempotencyKey: key,
	}
	dom := eip712.VaultDomain(rn.s.r.d.ChainID, rn.task.Vault)
	ah, err := req.Action.Hash(dom)
	if err != nil {
		return relayer.Result{}, &preSubmitError{err}
	}
	digest, err := eip712.SessionOpDigest(dom, rn.chainTask, ah, req.Nonce, req.Deadline)
	if err != nil {
		return relayer.Result{}, &preSubmitError{err}
	}
	if rn.sign == nil {
		return relayer.Result{}, &preSubmitError{errors.New("no session key")}
	}
	if req.Signature, err = rn.sign(digest); err != nil {
		return relayer.Result{}, &preSubmitError{errors.New("signing failed")}
	}
	return rn.s.r.d.Relay.RelaySessionOp(ctx, req)
}

func (rn *run) recordPayment(ctx context.Context, vq verifiedQuote, quoteID string, p stepPayment) error {
	rn.fillPayment(vq, quoteID, &p)
	if err := rn.step(ctx, StepPayment, p); err != nil {
		return err
	}
	rn.st.applyPayment(p)
	return nil
}

// recordPaymentIfLive is recordPayment for the write-ahead step: it is
// written (and applied to the run state) only while the task is running or
// waiting_approval; live is false otherwise.
func (rn *run) recordPaymentIfLive(ctx context.Context, vq verifiedQuote, quoteID string, p stepPayment) (live bool, err error) {
	rn.fillPayment(vq, quoteID, &p)
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	ok, err := rn.s.r.d.Store.AppendStepIfLive(wctx, rn.task.ID, StepPayment, p, rn.secret)
	if err != nil {
		return false, &errStore{err}
	}
	if ok {
		rn.st.applyPayment(p)
	}
	return ok, nil
}

func (rn *run) fillPayment(vq verifiedQuote, quoteID string, p *stepPayment) {
	p.QuoteID = quoteID
	p.Merchant = vq.merchant.Name
	p.Display = vq.display
	if vq.cart.Merchant != (common.Address{}) {
		p.MerchantAddress = vq.cart.Merchant.Hex()
	}
	if vq.cart.Amount != nil {
		p.AmountBaseUnits = vq.cart.Amount.String()
	}
	if p.Attempt == 0 {
		if ps := rn.st.pays[quoteID]; ps != nil {
			p.Attempt = ps.Attempt
		}
	}
}

// payAttach re-attaches to the persisted relay submission of quoteID.
func (rn *run) payAttach(ctx context.Context, quoteID string) toolOutcome {
	ps := rn.st.pays[quoteID]
	vq, te, err := rn.loadQuoteForSettle(ctx, quoteID)
	if err != nil {
		return toolOutcome{end: err}
	}
	if te != nil {
		return toolOutcome{err: te}
	}
	return rn.settle(ctx, vq, quoteID, relayer.Result{ID: ps.RelayID, Status: relayer.StatusSent})
}

// loadQuoteForSettle reads a stored quote without the live checks (the
// payment is already submitted; only its outcome is pending).
func (rn *run) loadQuoteForSettle(ctx context.Context, quoteID string) (verifiedQuote, *toolError, error) {
	q, err := rn.s.r.d.Store.GetQuote(ctx, rn.task.ID, quoteID)
	if errors.Is(err, ErrNotFound) {
		return verifiedQuote{}, &toolError{"unknown_quote", "that quoteId does not exist in this task"}, nil
	}
	if err != nil {
		return verifiedQuote{}, nil, &errStore{err}
	}
	m, _ := rn.merchantByAddr(q.Merchant)
	var cv aevumair.CartView
	var item commerce.FlightItem
	if json.Unmarshal(q.Cart, &cv) != nil || json.Unmarshal(q.Item, &item) != nil {
		return verifiedQuote{}, &toolError{"bad_quote", "the stored quote is unreadable"}, nil
	}
	cart, err := cv.EIP712()
	if err != nil {
		return verifiedQuote{}, &toolError{"bad_quote", "the stored quote is unreadable"}, nil
	}
	return verifiedQuote{
		cart: cart, sig: q.MerchantSig, item: item, merchant: m,
		display: commerce.FormatDual(item.PriceUSD, cart.Amount, item.Rate),
	}, nil, nil
}

// settle waits (bounded) for the relay result and turns it into the tool result.
func (rn *run) settle(ctx context.Context, vq verifiedQuote, quoteID string, res relayer.Result) toolOutcome {
	if res.Status != relayer.StatusMined && res.Status != relayer.StatusFailed && res.Status != relayer.StatusDropped {
		wctx, cancel := context.WithTimeout(ctx, rn.s.r.tm.WaitTimeout)
		r, err := rn.s.r.d.Relayer.Wait(wctx, res.ID)
		cancel()
		if err != nil {
			if ctx.Err() != nil {
				return toolOutcome{end: ctx.Err()}
			}
			if errors.Is(err, context.DeadlineExceeded) {
				return toolOutcome{
					data:    payResult{Status: "pending", Message: "the payment is submitted but not confirmed yet; call pay again with the same quoteId to get the outcome"},
					summary: "payment pending",
				}
			}
			return terr("payment_unavailable", "the payment status could not be read; call pay again with the same quoteId")
		}
		res = r
	}
	if res.Status == relayer.StatusFailed || res.Status == relayer.StatusDropped {
		// Before unlocking, ask the chain: the op (or an earlier broadcast of
		// it) may have paid or queued an approval anyway.
		if out, decided := rn.chainTruthAfterFailure(ctx, vq, quoteID, res); decided {
			return out
		}
	}
	switch res.Status {
	case relayer.StatusMined:
		return rn.classifyMined(ctx, vq, quoteID, res)
	case relayer.StatusFailed:
		name := clip(res.ErrorName, 64)
		if reason, ok := nonRetryable[name]; ok {
			p := stepPayment{Status: "rejected", RelayTxID: res.ID.String(), Blocked: true, ErrorName: name, Reason: reason, TxHash: hashOrEmpty(res.TxHash)}
			if e := rn.recordPayment(ctx, vq, quoteID, p); e != nil {
				return toolOutcome{end: e}
			}
			return toolOutcome{data: payResult{
				Status: "rejected", ErrorName: name, Reason: reason,
				Message: "the vault blocked this payment; do not retry this quote",
			}, summary: "blocked by the vault: " + name}
		}
		if name != "" {
			reason := clip(chain.ReasonFromDetail(name, res.ErrorDetail), maxMerchantText)
			p := stepPayment{Status: "rejected", RelayTxID: res.ID.String(), ErrorName: name, Reason: reason}
			if e := rn.recordPayment(ctx, vq, quoteID, p); e != nil {
				return toolOutcome{end: e}
			}
			msg := "you may try this quote once more"
			if rn.st.pays[quoteID].Attempt >= maxPayAttempts {
				msg = "no retry is left for this quote"
			}
			return toolOutcome{data: payResult{Status: "rejected", ErrorName: name, Reason: reason, Message: msg}, summary: "payment rejected: " + name}
		}
		fallthrough
	default: // dropped, or failed without a contract error
		if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{Status: "not_submitted", RelayTxID: res.ID.String()}); e != nil {
			return toolOutcome{end: e}
		}
		return rn.infraFailure(quoteID)
	}
}

// chainTruthAfterFailure reads chain truth for a relay row that ended failed
// or dropped. A funded escrow order for the cart is paid; an approval
// requested by the row's tx is parked on; budget reserved on the task with no
// order (an approval the runner cannot identify) or an unreadable chain keeps
// the payment unresolved ("unknown": never unlocked on an unknown). decided
// is false only when the chain shows nothing of this payment.
func (rn *run) chainTruthAfterFailure(ctx context.Context, vq verifiedQuote, quoteID string, res relayer.Result) (toolOutcome, bool) {
	vs := rn.s.r.d.Vault
	unknown := func() (toolOutcome, bool) {
		if e := rn.recordPayment(ctx, vq, quoteID, stepPayment{Status: "unknown", RelayTxID: res.ID.String()}); e != nil {
			return toolOutcome{end: e}, true
		}
		return terr("payment_unavailable", "the payment state is unknown; call pay again with the same quoteId to check it"), true
	}
	key := OrderKeyOf(rn.task.Vault, vq.cart.OrderID)
	o, err := vs.EscrowOrder(ctx, key, 0)
	if err != nil {
		return unknown()
	}
	if o.Status != 0 && o.Buyer == rn.task.Vault && o.Amount != nil && o.Amount.Cmp(vq.cart.Amount) == 0 {
		p := stepPayment{Status: "paid", RelayTxID: res.ID.String(), OrderKey: key.Hex()}
		if e := rn.recordPayment(ctx, vq, quoteID, p); e != nil {
			return toolOutcome{end: e}, true
		}
		return toolOutcome{data: payResult{Status: "paid", OrderKey: key.Hex(), Message: "paid into escrow; use order_status with this orderKey"}, summary: "paid"}, true
	}
	if res.TxHash != (common.Hash{}) {
		id, ok, err := vs.ApprovalRequested(ctx, rn.task.Vault, res.TxHash)
		if err != nil {
			return unknown()
		}
		if ok {
			ap, err := vs.Approval(ctx, rn.task.Vault, id)
			if err != nil {
				return unknown()
			}
			if ap.TaskID == rn.chainTask && ap.OrderID == vq.cart.OrderID {
				p := stepPayment{Status: "needs_approval", RelayTxID: res.ID.String(), ApprovalID: id, CreatedAt: ap.CreatedAt, TxHash: hashOrEmpty(res.TxHash)}
				if e := rn.recordPayment(ctx, vq, quoteID, p); e != nil {
					return toolOutcome{end: e}, true
				}
				return rn.park(ctx), true
			}
		}
	}
	// No order and no identifiable approval. Nothing else of this run holds
	// task budget (a paid run never pays again; a declined approval releases
	// its reservation), so budget covering this amount is its reservation.
	t, err := vs.Task(ctx, rn.task.Vault, rn.chainTask)
	if err != nil {
		return unknown()
	}
	if t.Spent != nil && t.Spent.Cmp(vq.cart.Amount) >= 0 {
		return unknown()
	}
	return toolOutcome{}, false
}

func hashOrEmpty(h common.Hash) string {
	if h == (common.Hash{}) {
		return ""
	}
	return h.Hex()
}

// OrderKeyOf is Escrow.orderKeyOf: keccak256(abi.encode(buyer, orderId)).
func OrderKeyOf(buyer common.Address, orderID common.Hash) common.Hash {
	return crypto.Keccak256Hash(common.LeftPadBytes(buyer[:], 32), orderID[:])
}

// classifyMined reads chain truth after a mined payCart: an escrow order for
// the cart means paid; an ApprovalRequested for it means the owner must decide.
func (rn *run) classifyMined(ctx context.Context, vq verifiedQuote, quoteID string, res relayer.Result) toolOutcome {
	vs := rn.s.r.d.Vault
	key := OrderKeyOf(rn.task.Vault, vq.cart.OrderID)
	for attempt := 0; attempt < 5; attempt++ {
		o, err := vs.EscrowOrder(ctx, key, res.BlockNumber)
		if err == nil && o.Status != 0 && o.Buyer == rn.task.Vault && o.Amount != nil && o.Amount.Cmp(vq.cart.Amount) == 0 {
			p := stepPayment{Status: "paid", RelayTxID: res.ID.String(), OrderKey: key.Hex(), TxHash: hashOrEmpty(res.TxHash)}
			if e := rn.recordPayment(ctx, vq, quoteID, p); e != nil {
				return toolOutcome{end: e}
			}
			return toolOutcome{data: payResult{Status: "paid", OrderKey: key.Hex(), Message: "paid into escrow; use order_status with this orderKey"}, summary: "paid"}
		}
		if id, ok, err := vs.ApprovalRequested(ctx, rn.task.Vault, res.TxHash); err == nil && ok {
			ap, err := vs.Approval(ctx, rn.task.Vault, id)
			if err == nil && ap.TaskID == rn.chainTask && ap.OrderID == vq.cart.OrderID {
				p := stepPayment{Status: "needs_approval", RelayTxID: res.ID.String(), ApprovalID: id, CreatedAt: ap.CreatedAt, TxHash: hashOrEmpty(res.TxHash)}
				if e := rn.recordPayment(ctx, vq, quoteID, p); e != nil {
					return toolOutcome{end: e}
				}
				return rn.park(ctx)
			}
		}
		select {
		case <-ctx.Done():
			return toolOutcome{end: ctx.Err()}
		case <-time.After(rn.s.r.tm.ChainLag):
		}
	}
	return terr("payment_unconfirmed", "the payment was mined but its outcome could not be read yet; call pay again with the same quoteId")
}

// park waits, without model calls, for the owner to resolve the pending
// approval; parked time does not count as active time.
func (rn *run) park(ctx context.Context) toolOutcome {
	pend := rn.st.pending
	d := rn.s.r.d
	rn.tick()
	if err := d.Store.SetStatus(ctx, rn.task.ID, StatusWaitingApproval, "", rn.secret); err != nil && !errors.Is(err, ErrBadTransition) {
		return toolOutcome{end: &errStore{err}}
	}
	rn.task.Status = StatusWaitingApproval
	if err := rn.step(ctx, StepStatus, stepStatus{
		Event: "waiting_approval", ApprovalID: pend.ApprovalID,
		Message: "the purchase is above the owner's auto-approve threshold and waits for the owner",
	}); err != nil {
		return toolOutcome{end: err}
	}
	k := approvalKey{rn.task.Vault, pend.ApprovalID}
	rn.s.r.mu.Lock()
	rn.s.r.parked[k] = rn.h
	rn.s.r.mu.Unlock()
	defer func() {
		rn.s.r.mu.Lock()
		delete(rn.s.r.parked, k)
		rn.s.r.mu.Unlock()
	}()
	vq, te, err := rn.loadQuoteForSettle(ctx, pend.QuoteID)
	if err != nil {
		return toolOutcome{end: err}
	}
	if te != nil {
		return toolOutcome{err: te}
	}
	for {
		ap, err := d.Vault.Approval(ctx, rn.task.Vault, pend.ApprovalID)
		if err == nil {
			switch ap.Status {
			case ApprovalApproved:
				return rn.unpark(ctx, vq, pend, true)
			case ApprovalRejected, ApprovalExpired:
				return rn.unpark(ctx, vq, pend, false)
			case ApprovalPending:
				created := ap.CreatedAt
				if created == 0 {
					created = pend.CreatedAt
				}
				if head, herr := d.Vault.HeadTime(ctx); herr == nil {
					// The task expiry (chain truth) wins when both have passed.
					expiry := rn.rec.Intent.Expiry
					if t, terr := d.Vault.Task(ctx, rn.task.Vault, rn.chainTask); terr == nil && t.Expiry != 0 {
						expiry = t.Expiry
					}
					if head > expiry {
						return toolOutcome{end: &runEnd{status: StatusExpired, failure: "the task expired while the purchase waited for approval. " + approvalExpiredHint}}
					}
					if head > created+uint64(ApprovalTTL/time.Second) {
						return toolOutcome{end: endFailed("the owner did not approve the purchase within 24 hours. %s", approvalExpiredHint)}
					}
				}
			}
		} else if ctx.Err() != nil {
			return toolOutcome{end: ctx.Err()}
		}
		select {
		case <-ctx.Done():
			return toolOutcome{end: ctx.Err()}
		case <-rn.h.wake:
		case <-time.After(rn.s.r.tm.ParkPoll):
		}
	}
}

// approvalExpiredHint tells the owner how to release a reservation nobody
// expired on chain (the vault's expireApproval is permissionless but no one
// calls it automatically yet).
const approvalExpiredHint = "The approval request expired. " + approvalRejectHint

func (rn *run) unpark(ctx context.Context, vq verifiedQuote, pend *pendingApproval, approved bool) toolOutcome {
	d := rn.s.r.d
	if err := d.Store.SetStatus(ctx, rn.task.ID, StatusRunning, "", rn.secret); err != nil && !errors.Is(err, ErrBadTransition) {
		return toolOutcome{end: &errStore{err}}
	}
	rn.task.Status = StatusRunning
	rn.activeStart = rn.s.d.Now() // parked time is not active time
	a := approved
	if err := rn.step(ctx, StepStatus, stepStatus{Event: "approval_resolved", ApprovalID: pend.ApprovalID, Approved: &a}); err != nil {
		return toolOutcome{end: err}
	}
	if approved {
		key := OrderKeyOf(rn.task.Vault, vq.cart.OrderID)
		// No txHash: pend.TxHash is the payCart tx that only requested the
		// approval; the transfer happened in the owner's approve tx.
		p := stepPayment{Status: "paid", ApprovalID: pend.ApprovalID, OrderKey: key.Hex()}
		if e := rn.recordPayment(ctx, vq, pend.QuoteID, p); e != nil {
			return toolOutcome{end: e}
		}
		return toolOutcome{data: payResult{
			Status: "paid", OrderKey: key.Hex(), ApprovalID: pend.ApprovalID,
			Message: "the owner approved the purchase; it is paid into escrow; use order_status with this orderKey",
		}, summary: "approved and paid"}
	}
	p := stepPayment{Status: "declined", ApprovalID: pend.ApprovalID}
	if e := rn.recordPayment(ctx, vq, pend.QuoteID, p); e != nil {
		return toolOutcome{end: e}
	}
	return toolOutcome{data: payResult{
		Status: "declined", ApprovalID: pend.ApprovalID,
		Message: "the owner declined this purchase (or it expired); the reserved amount is back in the budget; you may choose another offer",
	}, summary: "declined by the owner"}
}

// ---- order_status -------------------------------------------------------------------

type orderResult struct {
	OrderKey         string `json:"orderKey"`
	Status           string `json:"status"`
	BookingReference string `json:"bookingReference,omitempty"`
	Failure          string `json:"failure,omitempty"`     // merchant failure code (fixed vocabulary) or "other"
	FailureText      string `json:"failureText,omitempty"` // our sentence for the code
	Rebooked         bool   `json:"rebooked,omitempty"`    // the merchant booked the identical flight from a fresh offer
	Meaning          string `json:"meaning"`
}

var orderMeaning = map[string]string{
	"quoted":     "the merchant has not seen the payment yet",
	"funded":     "the merchant received the payment and is booking",
	"booking":    "the merchant is booking the flight",
	"fulfilled":  "booked; the booking reference is final",
	"released":   "booked and settled",
	"disputed":   "the order is disputed by the owner",
	"cancelling": "the purchase failed; the money will be refunded to the vault",
	"cancelled":  "the purchase failed; the money was refunded to the vault",
	"refunded":   "the purchase failed; the money was refunded to the vault",
	"stuck":      "the purchase failed; the merchant will refund the money to the vault",
	"expired":    "the quote expired unpaid",
}

// orderFailures maps the merchant's stable failure codes to our own sentences
// (the merchant's failureText is never forwarded). Unknown codes become "other".
var orderFailures = map[string]string{
	"no_quote":                 "the merchant found no matching quote for the payment; it refunds the vault",
	"quote_mismatch":           "the payment did not match the quote; the merchant refunds the vault",
	"too_late_to_book":         "the payment arrived too late to book; the merchant refunds the vault",
	"booking_failed":           "the airline did not accept the booking; the merchant refunds the vault",
	"offer_unavailable":        "the flight is no longer available; the merchant refunds the vault",
	"price_changed":            "the airline changed the price; the merchant refunds the vault",
	"unknown_outcome_refunded": "the booking outcome could not be confirmed; the vault was refunded",
	"deadline_missed":          "the merchant missed its fulfilment deadline; the vault is refunded",
	"unpaid_booking_cancelled": "the booking was cancelled; nothing was paid to the merchant",
	// Stuck rows the merchant follows up (cancel retried, then a person).
	"unpaid_booking_cancel_pending":      "the booking is being cancelled; nothing was paid to the merchant",
	"unpaid_booking_needs_manual_cancel": "the booking could not be cancelled automatically; a person must cancel it; nothing was paid to the merchant",
	"unknown_outcome_needs_manual_check": "the vault was refunded; whether a booking exists could not be confirmed and a person must check it",
	"escrow_refunded":                    "the escrow was refunded to the vault",
	"dispute_refunded":                   "the dispute was resolved with a refund to the vault",
	"escrow_unexpected":                  "the escrow is in an unexpected state; a person must check it",
	"refund_failed":                      "the refund did not go through yet; a person must check it",
	"reconciling":                        "the merchant is confirming the booking with the airline",
	"rate_limited":                       "the airline is rate limiting the merchant; it will retry",
	"rebooking":                          "the merchant is rebooking the identical flight",
	"checking_order":                     "the merchant is checking the order with the airline",
	"chain_lagging":                      "the merchant is waiting for the chain",
}

var bookingRefRE = regexp.MustCompile(`^[A-Za-z0-9]{1,16}$`)

func (rn *run) orderStatus(ctx context.Context, key common.Hash) toolOutcome {
	p := rn.st.paid
	if p == nil || p.OrderKey != key {
		return terr("unknown_order", "that orderKey was not paid in this task")
	}
	m, ok := rn.merchantByName(p.Merchant)
	if !ok || m.BaseURL == "" {
		return terr("merchant_unavailable", "the merchant is not reachable right now")
	}
	deadline := time.Now().Add(rn.s.r.tm.OrderPollFor) // real time: this is a wait, not a cap
	// Back off between polls (3 s, 6 s, 12 s, then 15 s by default): every run
	// and the dashboard share the merchant's per-IP limit.
	every := rn.s.r.tm.OrderPollEvery
	var o AirOrder
	for {
		var err error
		o, err = rn.s.r.d.Air.Order(ctx, m.BaseURL, key)
		if err != nil {
			if ctx.Err() != nil {
				return toolOutcome{end: ctx.Err()}
			}
			return rn.merchantError(err)
		}
		st := o.Status
		if (st != "funded" && st != "booking" && st != "quoted") || !time.Now().Before(deadline) {
			break
		}
		if err := rn.s.r.d.Sleep(ctx, every); err != nil {
			return toolOutcome{end: ctx.Err()}
		}
		every = min(every*2, rn.s.r.tm.OrderPollMax)
	}
	status := o.Status
	meaning, known := orderMeaning[status]
	if !known {
		status, meaning = "unknown", "the merchant reported an unknown status"
	}
	res := orderResult{OrderKey: key.Hex(), Status: status, Meaning: meaning}
	if bookingRefRE.MatchString(o.BookingReference) {
		res.BookingReference = o.BookingReference
	}
	if o.Failure != "" {
		if text, ok := orderFailures[o.Failure]; ok {
			res.Failure, res.FailureText = o.Failure, text
		} else {
			res.Failure, res.FailureText = "other", "the merchant reported a problem with the order"
		}
	}
	res.Rebooked = o.Rebooked
	rn.st.orders[key] = orderNote{Status: status, Ref: res.BookingReference}
	return toolOutcome{data: res, summary: "order " + status}
}

// ---- finish ---------------------------------------------------------------------------

// TaskResult is the result document of a succeeded task.
type TaskResult struct {
	BookingReference string `json:"bookingReference"`
	Merchant         string `json:"merchant"`
	Flight           string `json:"flight"`
	PriceUSD         string `json:"priceUsd"`
	Amount           string `json:"amount"` // tUSD8 base units (6 decimals), decimal digits, e.g. "1045800"
	OrderKey         string `json:"orderKey"`
	TxHash           string `json:"txHash,omitempty"`
	Summary          string `json:"summary"`
}

func (rn *run) finishTool(ctx context.Context, a finishArgs) toolOutcome {
	if a.Outcome == "gave_up" {
		msg := "The agent gave up"
		if a.Summary != "" {
			msg += ": " + a.Summary
		}
		return toolOutcome{end: &runEnd{status: StatusFailed, failure: msg}}
	}
	p := rn.st.paid
	if p == nil {
		return terr("nothing_booked", "nothing is booked yet")
	}
	o, ok := rn.st.orders[p.OrderKey]
	if !ok || (o.Status != "fulfilled" && o.Status != "released") || o.Ref == "" {
		return terr("nothing_booked", "nothing is booked yet; check order_status until the merchant reports a booking reference")
	}
	q := rn.st.quotes[p.QuoteID]
	res := TaskResult{BookingReference: o.Ref, Merchant: p.Merchant, OrderKey: p.OrderKey.Hex(), TxHash: hashOrEmpty(p.TxHash), Summary: a.Summary}
	if vq, te, err := rn.loadQuoteForSettle(ctx, p.QuoteID); err == nil && te == nil {
		res.Flight = fmt.Sprintf("%s %s→%s %s", flightLabel(vq.item.Carrier, vq.item.FlightNumber), vq.item.Origin, vq.item.Destination, localTime(vq.item.DepartAt))
		res.PriceUSD = vq.item.PriceUSD
		res.Amount = vq.cart.Amount.String()
	} else {
		res.Flight = q.Display
	}
	b, err := json.Marshal(res)
	if err != nil {
		return terr("internal", "the result could not be encoded")
	}
	return toolOutcome{end: &runEnd{status: StatusSucceeded, result: b}}
}
