// Package api exposes Errand over HTTP: a cookie-authenticated owner API for
// the dashboard and a signature-authenticated session API for agents.
package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/eip712"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

// problemBase prefixes the stable `type` URI of every problem kind.
const problemBase = "urn:errand:problem:"

// Problem is an RFC 9457 problem document.
type Problem struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	ErrorName string `json:"errorName,omitempty"`
	// Reason is the revert string of Error(string) or "panic 0x.." of
	// Panic(uint256); contract-supplied, sanitised (see revertReason).
	Reason    string `json:"reason,omitempty"`
	TxID      string `json:"txId,omitempty"`
	RequestID string `json:"requestId,omitempty"`
	// Fields lists invalid input fields (validation-failed problems only).
	Fields []FieldProblem `json:"fields,omitempty"`
}

type ctxKey int

const (
	keyRequestID ctxKey = iota
	keyOwner
	keyExpiry
)

func requestID(ctx context.Context) string {
	id, _ := ctx.Value(keyRequestID).(string)
	return id
}

func newRequestID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeProblem(w http.ResponseWriter, r *http.Request, p Problem) {
	p.RequestID = requestID(r.Context())
	p.Type = problemBase + p.Type
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

func problem(w http.ResponseWriter, r *http.Request, status int, slug, title, detail string) {
	writeProblem(w, r, Problem{Type: slug, Title: title, Status: status, Detail: detail})
}

func badRequest(w http.ResponseWriter, r *http.Request, detail string) {
	problem(w, r, http.StatusBadRequest, "bad-request", "Bad Request", detail)
}

func unauthorized(w http.ResponseWriter, r *http.Request, detail string) {
	w.Header().Set("WWW-Authenticate", `Cookie realm="errand"`)
	problem(w, r, http.StatusUnauthorized, "unauthorized", "Unauthorized", detail)
}

// notFoundTx is the single body used for unknown and foreign relay txs.
func notFoundTx(w http.ResponseWriter, r *http.Request) {
	problem(w, r, http.StatusNotFound, "not-found", "Not Found", "no such transaction")
}

// known maps service-level sentinel errors to a stable problem type, HTTP
// status and title (the Go error name). Their messages are static and safe.
var known = []struct {
	err    error
	status int
	slug   string
	title  string
}{
	{vaultops.ErrBadSigner, 403, "bad-signer", "ErrBadSigner"},
	{vaultops.ErrSelectorNotAllowed, 403, "selector-not-allowed", "ErrSelectorNotAllowed"},
	{vaultops.ErrNestedRelay, 403, "nested-relay", "ErrNestedRelay"},
	{vaultops.ErrDeadlineExpired, 400, "deadline-expired", "ErrDeadlineExpired"},
	{vaultops.ErrDeadlineTooFar, 400, "deadline-too-far", "ErrDeadlineTooFar"},
	{vaultops.ErrVaultNotDeployed, 409, "vault-not-deployed", "ErrVaultNotDeployed"},
	{vaultops.ErrUnknownVault, 400, "unknown-vault", "ErrUnknownVault"},
	{vaultops.ErrTaskNotFound, 404, "task-not-found", "ErrTaskNotFound"},
	{vaultops.ErrTaskMismatch, 400, "task-mismatch", "ErrTaskMismatch"},
	{vaultops.ErrNoAction, 400, "no-action", "ErrNoAction"},
	{vaultops.ErrTooManyMerchants, 400, "too-many-merchants", "ErrTooManyMerchants"},
	{relayer.ErrIdempotencyConflict, 409, "idempotency-conflict", "ErrIdempotencyConflict"},
	{eip712.ErrSigLength, 400, "bad-signature", "ErrSigLength"},
	{eip712.ErrSigV, 400, "bad-signature", "ErrSigV"},
	{eip712.ErrSigHighS, 400, "bad-signature", "ErrSigHighS"},
	{eip712.ErrNilAmount, 400, "bad-amount", "ErrNilAmount"},
	{eip712.ErrNegativeAmount, 400, "bad-amount", "ErrNegativeAmount"},
	{eip712.ErrAmountOverflow, 400, "bad-amount", "ErrAmountOverflow"},
	{store.ErrNotFound, 404, "not-found", "Not Found"},
}

// serviceError writes the problem for an error returned by vaultops/relayer.
// Unrecognised errors (database, RPC, ...) are logged with the request id and
// reported opaquely.
func (s *Server) serviceError(w http.ResponseWriter, r *http.Request, err error) {
	for _, k := range known {
		if errors.Is(err, k.err) {
			problem(w, r, k.status, k.slug, k.title, k.err.Error())
			return
		}
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		problem(w, r, http.StatusServiceUnavailable, "unavailable", "Service Unavailable", "the request was interrupted; retry")
		return
	}
	s.internal(w, r, err)
}

func (s *Server) internal(w http.ResponseWriter, r *http.Request, err error) {
	s.log.ErrorContext(r.Context(), "request failed", "request_id", requestID(r.Context()), "method", r.Method, "path", r.URL.Path, "err", err)
	problem(w, r, http.StatusInternalServerError, "internal", "Internal Server Error",
		"internal error; quote request id "+requestID(r.Context())+" to the operator")
}

// relayResult writes a relayer result: 200 for queued/sent/mined/dropped and a
// 422 problem carrying the decoded contract error for a failed simulation.
func (s *Server) relayResult(w http.ResponseWriter, r *http.Request, res relayer.Result) {
	if res.Status == relayer.StatusFailed {
		title := "Reverted"
		detail := "the contract rejected the operation"
		reason := revertReason(res.Status, res.ErrorName, res.ErrorDetail)
		if res.ErrorName != "" {
			title = res.ErrorName
			detail = "the contract rejected the operation: " + res.ErrorName
		}
		if reason != "" {
			detail = "the contract rejected the operation: " + reason
		}
		writeProblem(w, r, Problem{
			Type: "contract-revert", Title: title, Status: http.StatusUnprocessableEntity,
			Detail: detail, ErrorName: res.ErrorName, Reason: reason, TxID: res.ID.String(),
		})
		return
	}
	writeJSON(w, http.StatusOK, newTxView(res))
}

// Problem types of the three in-memory rate limiters (stable; clients may
// switch on them).
const (
	slugLimitedIP    = "rate-limited-ip"    // per client IP
	slugLimitedOwner = "rate-limited-owner" // per signed-in owner
	slugLimitedTask  = "rate-limited-task"  // per (vault, task, session signer)
)

func tooManyRequests(w http.ResponseWriter, r *http.Request, slug string, retryAfterSeconds int, detail string) {
	w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds))
	problem(w, r, http.StatusTooManyRequests, slug, "Too Many Requests", detail)
}

// maxReasonLen caps the revert reason exposed by the API, in characters.
const maxReasonLen = 200

// revertReason returns the client-safe reason of a failed relay tx: only for
// Error(string) and Panic(uint256) reverts whose stored detail has exactly the
// shape the relayer writes for a decoded revert (anything else, such as raw
// RPC or broadcast errors, yields ""). The text is contract-supplied and
// untrusted: invalid UTF-8, control and format characters (including bidi
// overrides) are removed and it is capped at maxReasonLen characters. It is
// only ever emitted as a JSON string, never interpreted.
func revertReason(status, name, detail string) string {
	if status != relayer.StatusFailed {
		return ""
	}
	raw := strings.ToValidUTF8(chain.ReasonFromDetail(name, detail), "")
	clean := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, raw)
	clean = strings.TrimSpace(clean)
	if utf8.RuneCountInString(clean) > maxReasonLen {
		clean = string([]rune(clean)[:maxReasonLen])
	}
	return clean
}
