package api

import (
	"errors"
	"net/http"

	"github.com/ethereum/go-ethereum/common"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

func ownerOf(r *http.Request) common.Address {
	o, _ := r.Context().Value(keyOwner).(common.Address)
	return o
}

// ownerVault resolves the caller's indexed vault, writing the 404 problem when
// the owner has none yet. The vault is only ever derived from the session.
func (s *Server) ownerVault(w http.ResponseWriter, r *http.Request) (store.Vault, bool) {
	v, err := s.store.VaultByOwner(r.Context(), ownerOf(r))
	if err == nil {
		return v, true
	}
	if errors.Is(err, store.ErrNotFound) {
		noVault(w, r)
		return store.Vault{}, false
	}
	s.internal(w, r, err)
	return store.Vault{}, false
}

func noVault(w http.ResponseWriter, r *http.Request) {
	problem(w, r, http.StatusNotFound, "vault-not-found", "Vault Not Found",
		"no vault is indexed for this owner yet; create one with POST /v1/vault and retry once the transaction is mined")
}

// handleCreateVault is POST /v1/vault.
func (s *Server) handleCreateVault(w http.ResponseWriter, r *http.Request) {
	var none struct{}
	if !decodeBody(w, r, &none, true) {
		return
	}
	// An owner whose vault exists gets its address back without a relay, so
	// the sponsored-gas caps do not apply.
	_, deployed, err := s.chain.VaultOf(r.Context(), ownerOf(r))
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if !deployed && (!s.dailyCap(w, r, "createVault", s.maxVaults, "daily-vault-cap") || !s.dailyCap(w, r, "", s.maxRelays, "daily-relay-cap")) {
		return
	}
	vault, res, err := s.vaults.EnsureVault(r.Context(), ownerOf(r))
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"vault": vault.Hex(), "tx": newTxView(res)})
}

// handleGetVault is GET /v1/vault.
func (s *Server) handleGetVault(w http.ResponseWriter, r *http.Request) {
	v, ok := s.ownerVault(w, r)
	if !ok {
		return
	}
	bal, rem, err := s.chain.VaultBalances(r.Context(), v.Address)
	if err != nil {
		s.internal(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, vaultView{
		Vault: v.Address.Hex(), Owner: v.Owner.Hex(), Paused: v.Paused, DailyLimit: dec(v.DailyLimit),
		AutoApproveThreshold: dec(v.AutoApproveThreshold), CreatedBlock: v.CreatedBlock,
		Balance: dec(bal), RemainingToday: dec(rem),
	})
}

// handlePrepare is POST /v1/vault/ops/prepare.
func (s *Server) handlePrepare(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Op     string
		Params jsonRaw
	}
	if !decodeBody(w, r, &req, false) {
		return
	}
	build, ok := ownerOps[req.Op]
	if !ok {
		badRequest(w, r, "unknown op; expected one of "+opList)
		return
	}
	if len(req.Params) == 0 {
		badRequest(w, r, "params is required")
		return
	}
	data, err := build(req.Params)
	if err != nil {
		s.paramFailure(w, r, err)
		return
	}
	td, nonce, deadline, err := s.vaults.PrepareOwnerOp(r.Context(), ownerOf(r), data)
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"typedData": td, "nonce": nonce.String(), "deadline": u64s(deadline), "data": hex0x(data),
	})
}

// paramFailure maps builder errors: input errors are 400s; anything else is
// checked against the known service errors.
func (s *Server) paramFailure(w http.ResponseWriter, r *http.Request, err error) {
	var pe *paramError
	if errors.As(err, &pe) {
		badRequest(w, r, pe.msg)
		return
	}
	s.serviceError(w, r, err)
}

// handleRelay is POST /v1/vault/ops.
func (s *Server) handleRelay(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Idempotency-Key")
	if !validKey(key) {
		badRequest(w, r, "the Idempotency-Key header is required (1-128 visible ASCII characters)")
		return
	}
	var body struct {
		Data, Nonce, Signature string
		Deadline               u64Flex
	}
	if !decodeBody(w, r, &body, false) {
		return
	}
	req, err := buildOwnerOpRequest(body.Data, body.Nonce, string(body.Deadline), body.Signature)
	if err != nil {
		s.paramFailure(w, r, err)
		return
	}
	owner := ownerOf(r)
	req.Owner = owner
	req.IdempotencyKey = "o:" + owner.Hex() + ":" + key
	if !s.dailyCap(w, r, "", s.maxRelays, "daily-relay-cap") {
		return
	}
	res, err := s.vaults.RelayOwnerOp(r.Context(), req)
	if err != nil {
		s.serviceError(w, r, err)
		return
	}
	s.relayResult(w, r, res)
}

func buildOwnerOpRequest(data, nonce, deadline, sig string) (vaultops.OwnerOpRequest, error) {
	var req vaultops.OwnerOpRequest
	var err error
	if req.Data, err = parseHexBytes("data", data); err != nil {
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
	return req, nil
}

// handleTx is GET /v1/txs/{id}. A tx of another vault is indistinguishable
// from an unknown id.
func (s *Server) handleTx(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		notFoundTx(w, r)
		return
	}
	tx, err := s.store.GetRelayTx(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		notFoundTx(w, r)
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	// The deterministic vault address, so a createVault tx is visible before
	// the indexer has seen the vault.
	vault, _, err := s.chain.VaultOf(r.Context(), ownerOf(r))
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if tx.Vault != vault {
		notFoundTx(w, r)
		return
	}
	writeJSON(w, http.StatusOK, relayTxView(tx))
}
