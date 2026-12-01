package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/store"

	"github.com/UranusLin/errand-pay/core/eip712"

	"github.com/UranusLin/errand-pay/core/vaultops"
)

// handleSessionOp is POST /v1/session/ops. There is no cookie: the session-key
// signature, verified by vaultops against the task's on-chain key, is the auth.
// Order: per-IP limit (middleware) -> decode/validate -> per (vault, task)
// bucket -> vault service (the first step that can touch the chain).
func (s *Server) handleSessionOp(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Vault, TaskID, Nonce, Signature, IdempotencyKey string
		Deadline                                        u64Flex
		Action                                          json.RawMessage
	}
	if !decodeBody(w, r, &body, false) {
		return
	}
	req, err := buildSessionRequest(body.Vault, body.TaskID, body.Nonce, string(body.Deadline), body.Signature, body.Action)
	if err != nil {
		s.paramFailure(w, r, err)
		return
	}
	key := body.IdempotencyKey
	if key == "" {
		key = r.Header.Get("Idempotency-Key")
	}
	if key != "" {
		if !validKey(key) {
			badRequest(w, r, "idempotencyKey must be 1-128 visible ASCII characters")
			return
		}
		// Scope by vault and task so unrelated agents cannot collide.
		req.IdempotencyKey = "s:" + req.Vault.Hex() + ":" + req.TaskID.Hex() + ":" + key
	}
	// Key the bucket on the recovered signer so third parties, who know the
	// public (vault, taskId), cannot drain the legitimate agent's budget with
	// junk signed by other keys. No chain call is involved.
	signer, err := s.recoverSigner(req)
	if err != nil {
		badRequest(w, r, "signature is not a valid signature over this session operation")
		return
	}
	bucket := strings.ToLower(req.Vault.Hex()) + "|" + req.TaskID.Hex() + "|" + signer.Hex()
	if ok, wait := s.taskLim.allow(bucket); !ok {
		tooManyRequests(w, r, slugLimitedTask, retrySeconds(wait), "too many session operations for this task; slow down")
		return
	}
	if !s.dailyCap(w, r, "", s.maxRelays, "daily-relay-cap") {
		return
	}
	res, err := s.vaults.RelaySessionOp(r.Context(), req)
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	s.relayResult(w, r, res)
}

// handleSessionTx is GET /v1/session/txs/{id}: the outcome of a session op for
// the agent that submitted it. There is no cookie; the random id returned by
// POST /v1/session/ops is the capability. Only sessionOp rows are visible:
// any other row is the same 404 as an unknown id.
func (s *Server) handleSessionTx(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		notFoundTx(w, r)
		return
	}
	tx, err := s.store.GetRelayTx(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) || (err == nil && !strings.HasPrefix(tx.Kind, sessionOpKindPrefix)) {
		notFoundTx(w, r)
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, relayTxView(tx))
}

// sessionOpKindPrefix marks relay rows created by POST /v1/session/ops.
const sessionOpKindPrefix = "sessionOp:"

func buildSessionRequest(vault, task, nonce, deadline, sig string, action json.RawMessage) (vaultops.SessionOpRequest, error) {
	var req vaultops.SessionOpRequest
	var err error
	if req.Vault, err = parseAddress("vault", vault); err != nil {
		return req, err
	}
	if req.TaskID, err = parseHash("taskId", task); err != nil {
		return req, err
	}
	if req.Nonce, err = parseUint256("nonce", nonce); err != nil {
		return req, err
	}
	if req.Deadline, err = parseU64("deadline", deadline); err != nil {
		return req, err
	}
	if req.Signature, err = parseSignature("signature", sig); err != nil {
		return req, err
	}
	if len(action) == 0 {
		return req, perr("action is required")
	}
	if req.Action, err = parseAction(action); err != nil {
		return req, err
	}
	return req, nil
}

// recoverSigner recovers the key that signed req's SessionOp digest.
func (s *Server) recoverSigner(req vaultops.SessionOpRequest) (common.Address, error) {
	dom := eip712.VaultDomain(s.cfg.ChainID, req.Vault)
	ah, err := req.Action.Hash(dom)
	if err != nil {
		return common.Address{}, err
	}
	digest, err := eip712.SessionOpDigest(dom, req.TaskID, ah, req.Nonce, req.Deadline)
	if err != nil {
		return common.Address{}, err
	}
	return eip712.Recover(digest, req.Signature)
}
