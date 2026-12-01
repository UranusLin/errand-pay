package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/spruceid/siwe-go"
)

const (
	cookieName = "errand_session"
	sessionTTL = 12 * time.Hour
	nonceTTL   = 5 * time.Minute
)

var b64 = base64.RawURLEncoding

// mac signs payload with the session secret.
func (s *Server) mac(payload []byte) []byte {
	h := hmac.New(sha256.New, s.secret)
	h.Write(payload)
	return h.Sum(nil)
}

// mintCookie builds the session cookie: base64url(payload) "." base64url(HMAC)
// with payload = lower-case owner address "|" unix expiry.
func (s *Server) mintCookie(owner common.Address) *http.Cookie {
	exp := s.now().Add(sessionTTL)
	payload := []byte(strings.ToLower(owner.Hex()) + "|" + strconv.FormatInt(exp.Unix(), 10))
	return &http.Cookie{
		Name: cookieName, Value: b64.EncodeToString(payload) + "." + b64.EncodeToString(s.mac(payload)),
		Path: "/", Expires: exp, MaxAge: int(sessionTTL.Seconds()),
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	}
}

func (s *Server) clearCookie() *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode}
}

// ownerFromCookie validates the cookie MAC (in constant time) and expiry.
func (s *Server) ownerFromCookie(r *http.Request) (common.Address, time.Time, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return common.Address{}, time.Time{}, false
	}
	pb, mb, ok := strings.Cut(c.Value, ".")
	if !ok {
		return common.Address{}, time.Time{}, false
	}
	payload, err1 := b64.DecodeString(pb)
	got, err2 := b64.DecodeString(mb)
	if err1 != nil || err2 != nil || !hmac.Equal(got, s.mac(payload)) {
		return common.Address{}, time.Time{}, false
	}
	addr, expStr, ok := strings.Cut(string(payload), "|")
	if !ok || len(addr) != 42 || !common.IsHexAddress(addr) {
		return common.Address{}, time.Time{}, false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || !s.now().Before(time.Unix(exp, 0)) {
		return common.Address{}, time.Time{}, false
	}
	return common.HexToAddress(addr), time.Unix(exp, 0), true
}

func (s *Server) requireOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		owner, exp, ok := s.ownerFromCookie(r)
		if !ok {
			unauthorized(w, r, "a valid session is required; sign in with Ethereum")
			return
		}
		ctx := context.WithValue(withOwner(r.Context(), owner), keyExpiry, exp)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// sameOrigin rejects state-changing requests whose Origin header is present
// and is not the configured public origin (CSRF defence beside SameSite).
func (s *Server) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" && o != s.origin {
			problem(w, r, http.StatusForbidden, "bad-origin", "Forbidden", "request origin is not allowed")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleNonce(w http.ResponseWriter, r *http.Request) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		s.internal(w, r, err)
		return
	}
	nonce := hex.EncodeToString(b[:]) // 32 alphanumerics, valid EIP-4361 nonce
	exp := s.now().Add(nonceTTL)
	if err := s.store.CreateNonce(r.Context(), nonce, exp); err != nil {
		s.internal(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"nonce": nonce, "expiresAt": exp.UTC().Format(time.RFC3339)})
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var req struct{ Message, Signature string }
	if !decodeBody(w, r, &req, false) {
		return
	}
	deny := func() { unauthorized(w, r, "sign-in message rejected") }
	msg, err := siwe.ParseMessage(req.Message)
	if err != nil {
		deny()
		return
	}
	uri := msg.GetURI()
	uriOrigin := normOrigin(uri.Scheme, uri.Host)
	if !strings.EqualFold(msg.GetDomain(), s.host) || uriOrigin != s.origin || uint64(max(msg.GetChainID(), 0)) != s.cfg.ChainID {
		deny()
		return
	}
	if _, err := msg.ValidAt(s.now()); err != nil {
		deny()
		return
	}
	// siwe-go indexes sigBytes[64] without a length check, so validate first.
	if _, err := parseSignature("signature", req.Signature); err != nil {
		deny()
		return
	}
	if _, err := msg.VerifyEIP191(req.Signature); err != nil {
		deny()
		return
	}
	// Consume last, atomically, so a bad signature cannot burn a nonce and a
	// replay can never succeed twice.
	ok, err := s.store.ConsumeNonce(r.Context(), msg.GetNonce(), s.now())
	if err != nil {
		s.internal(w, r, err)
		return
	}
	if !ok {
		deny()
		return
	}
	owner := msg.GetAddress()
	http.SetCookie(w, s.mintCookie(owner))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"address": owner.Hex()})
}

func (s *Server) handleLogout(w http.ResponseWriter, _ *http.Request) {
	http.SetCookie(w, s.clearCookie())
	w.WriteHeader(http.StatusNoContent)
}

// normOrigin lower-cases scheme and host and drops the scheme's default port.
func normOrigin(scheme, host string) string {
	scheme, host = strings.ToLower(scheme), strings.ToLower(host)
	if h, p, err := net.SplitHostPort(host); err == nil && ((scheme == "http" && p == "80") || (scheme == "https" && p == "443")) {
		host = h
		if strings.Contains(h, ":") {
			host = "[" + h + "]"
		}
	}
	return scheme + "://" + host
}

// parseOrigin returns the normalised origin and its host.
func parseOrigin(raw string) (origin, host string, secure bool, err error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
		return "", "", false, errBadOrigin
	}
	origin = normOrigin(u.Scheme, u.Host)
	return origin, origin[strings.Index(origin, "://")+3:], strings.EqualFold(u.Scheme, "https"), nil
}
