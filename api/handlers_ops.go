package api

import (
	"encoding/json"
	"net/http"
	"strings"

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
	bucket := strings.ToLower(req.Vault.Hex()) + "|" + req.TaskID.Hex()
	if ok, wait := s.taskLim.allow(bucket); !ok {
		tooManyRequests(w, r, retrySeconds(wait), "too many session operations for this task; slow down")
		return
	}
	res, err := s.vaults.RelaySessionOp(r.Context(), req)
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	s.relayResult(w, r, res)
}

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
