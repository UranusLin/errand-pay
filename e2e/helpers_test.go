//go:build e2e

package e2e_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/ethereum/go-ethereum/signer/core/apitypes"
	"github.com/spruceid/siwe-go"
)

// eventually polls cond every 100ms until it returns true or timeout passes
// (then the test fails with what).
func eventually(t testing.TB, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for: %s", timeout, what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func newKey(t testing.TB) *ecdsa.PrivateKey {
	t.Helper()
	k, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func addrOf(k *ecdsa.PrivateKey) common.Address { return crypto.PubkeyToAddress(k.PublicKey) }

func randHash(t testing.TB) common.Hash {
	t.Helper()
	var h common.Hash
	if _, err := rand.Read(h[:]); err != nil {
		t.Fatal(err)
	}
	return h
}

func randNonce(t testing.TB) *big.Int { return new(big.Int).SetBytes(randHash(t).Bytes()[:16]) }

func hexSig(sig []byte) string { return hexutil.Encode(sig) }

// ---------------------------------------------------------------- anvil RPC

type rawRPC struct{ c *rpc.Client }

func dialRPC(t testing.TB, url string) rawRPC {
	t.Helper()
	c, err := rpc.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	return rawRPC{c}
}

func (r rawRPC) call(t testing.TB, result any, method string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := r.c.CallContext(ctx, result, method, args...); err != nil {
		t.Fatalf("%s: %v", method, err)
	}
}

// mappingSlot is keccak256(abi.encode(holder, slot)).
func mappingSlot(holder common.Address, slot int) common.Hash {
	return crypto.Keccak256Hash(common.LeftPadBytes(holder.Bytes(), 32), common.LeftPadBytes(big.NewInt(int64(slot)).Bytes(), 32))
}

// ---------------------------------------------------------------- HTTP client

// apiClient is an HTTP client with its own cookie jar for one test user.
type apiClient struct {
	t      testing.TB // the CURRENT (sub)test; rebound by fixture.bind so Fatal never targets a parent
	base   string
	origin string
	hc     *http.Client
}

func newAPIClient(t testing.TB, base string) *apiClient {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &apiClient{t: t, base: base, origin: base, hc: &http.Client{Jar: jar, Timeout: 60 * time.Second}}
}

type resp struct {
	Status int
	Header http.Header
	Body   []byte
}

func (r resp) decode(t testing.TB, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode %q: %v", r.Body, err)
	}
}

func (r resp) String() string { return fmt.Sprintf("HTTP %d %s", r.Status, r.Body) }

// do sends a request. POSTs carry the Origin header. body may be nil, a
// string/[]byte (sent verbatim) or any JSON-encodable value.
func (c *apiClient) do(method, path string, body any, hdr map[string]string) resp {
	c.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	case []byte:
		rd = bytes.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			c.t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, c.base+path, rd)
	if err != nil {
		c.t.Fatal(err)
	}
	if method == http.MethodPost {
		req.Header.Set("Origin", c.origin)
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatalf("read %s %s: %v", method, path, err)
	}
	return resp{Status: res.StatusCode, Header: res.Header, Body: raw}
}

func (c *apiClient) get(path string) resp { c.t.Helper(); return c.do(http.MethodGet, path, nil, nil) }

func (c *apiClient) post(path string, body any, hdr map[string]string) resp {
	c.t.Helper()
	return c.do(http.MethodPost, path, body, hdr)
}

// fetchNonce calls GET /v1/auth/nonce.
func (c *apiClient) fetchNonce() string {
	c.t.Helper()
	r := c.get("/v1/auth/nonce")
	if r.Status != 200 {
		c.t.Fatalf("nonce: %s", r)
	}
	var n struct{ Nonce string }
	r.decode(c.t, &n)
	return n.Nonce
}

// siweMessage builds the EIP-4361 text for key and its personal_sign signature.
func siweMessage(t testing.TB, base string, chainID int, key *ecdsa.PrivateKey, nonce string) (msg, sig string) {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	m, err := siwe.InitMessage(u.Host, addrOf(key).Hex(), base, nonce, map[string]any{
		"chainId": chainID, "issuedAt": time.Now().UTC().Format(time.RFC3339), "statement": "Sign in to Errand",
	})
	if err != nil {
		t.Fatal(err)
	}
	text := m.String()
	h := crypto.Keccak256Hash([]byte(fmt.Sprintf("\x19Ethereum Signed Message:\n%d%s", len(text), text)))
	s, err := crypto.Sign(h.Bytes(), key)
	if err != nil {
		t.Fatal(err)
	}
	s[64] += 27
	return text, hexutil.Encode(s)
}

// loginRaw posts a signed SIWE message and returns the raw response.
func (c *apiClient) loginRaw(key *ecdsa.PrivateKey, nonce string, chainID int) resp {
	c.t.Helper()
	msg, sig := siweMessage(c.t, c.base, chainID, key, nonce)
	return c.post("/v1/auth/verify", map[string]string{"message": msg, "signature": sig}, nil)
}

// login performs the full SIWE login and requires success.
func (c *apiClient) login(key *ecdsa.PrivateKey, chainID int) {
	c.t.Helper()
	r := c.loginRaw(key, c.fetchNonce(), chainID)
	if r.Status != 200 {
		c.t.Fatalf("login: %s", r)
	}
	var a struct{ Address string }
	r.decode(c.t, &a)
	if !strings.EqualFold(a.Address, addrOf(key).Hex()) {
		c.t.Fatalf("login address %s, want %s", a.Address, addrOf(key))
	}
}

// ---------------------------------------------------------------- API shapes

type txResp struct {
	ID        string  `json:"id"`
	Status    string  `json:"status"`
	TxHash    *string `json:"txHash"`
	Kind      string  `json:"kind"`
	ErrorName string  `json:"errorName"`
}

type problemResp struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Detail    string `json:"detail"`
	ErrorName string `json:"errorName"`
	TxID      string `json:"txId"`
}

type prepareResp struct {
	TypedData json.RawMessage `json:"typedData"`
	Nonce     string          `json:"nonce"`
	Deadline  string          `json:"deadline"`
	Data      string          `json:"data"`
}

// waitTx polls GET /v1/txs/{id} until the tx is mined (failing on failed/dropped).
func (c *apiClient) waitTx(id string) txResp {
	c.t.Helper()
	var last txResp
	eventually(c.t, 90*time.Second, "tx "+id+" mined", func() bool {
		r := c.get("/v1/txs/" + id)
		if r.Status != 200 {
			c.t.Fatalf("GET /v1/txs/%s: %s", id, r)
		}
		r.decode(c.t, &last)
		if last.Status == "failed" || last.Status == "dropped" {
			c.t.Fatalf("tx %s ended %s (errorName=%q)", id, last.Status, last.ErrorName)
		}
		return last.Status == "mined"
	})
	return last
}

// waitSessionTx polls GET /v1/session/txs/{id} with a cookie-less client (as an
// agent would) until the tx is mined, failing on failed/dropped. A 429 from
// the per-IP limiter is honoured by sleeping Retry-After.
func waitSessionTx(t testing.TB, base, id string) txResp {
	t.Helper()
	c := newAPIClient(t, base)
	var last txResp
	first := true
	eventually(t, 90*time.Second, "session tx "+id+" mined", func() bool {
		// The endpoint shares the per-IP budget (120/min, refill 2/s) with the
		// rest of the suite on 127.0.0.1: poll no faster than it refills.
		if !first {
			time.Sleep(400 * time.Millisecond)
		}
		first = false
		r := c.get("/v1/session/txs/" + id)
		if r.Status == http.StatusTooManyRequests {
			secs, _ := strconv.Atoi(r.Header.Get("Retry-After"))
			time.Sleep(time.Duration(max(secs, 1)) * time.Second)
			return false
		}
		if r.Status != 200 {
			t.Fatalf("GET /v1/session/txs/%s: %s", id, r)
		}
		r.decode(t, &last)
		if last.Status == "failed" || last.Status == "dropped" {
			t.Fatalf("session tx %s ended %s (errorName=%q)", id, last.Status, last.ErrorName)
		}
		return last.Status == "mined"
	})
	if !strings.HasPrefix(last.Kind, "sessionOp:") {
		t.Fatalf("session tx kind = %q", last.Kind)
	}
	return last
}

// ---------------------------------------------------------------- SSE

type sseEvent struct {
	ID, Name string
	Data     json.RawMessage
}

// sseReader collects the events of one GET /v1/stream connection.
type sseReader struct {
	mu     sync.Mutex
	events []sseEvent
	cancel context.CancelFunc
	done   chan struct{}
	err    error
}

// openSSE connects and returns once the response headers (200) arrived. The
// caller owns closing the reader (fixture.openSSE registers it on the parent test).
func (c *apiClient) openSSE(lastEventID string) *sseReader {
	c.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/v1/stream", nil)
	if err != nil {
		cancel()
		c.t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	if lastEventID != "" {
		req.Header.Set("Last-Event-ID", lastEventID)
	}
	hc := &http.Client{Jar: c.hc.Jar} // no overall timeout: the stream is long-lived
	res, err := hc.Do(req)
	if err != nil {
		cancel()
		c.t.Fatalf("open stream: %v", err)
	}
	if res.StatusCode != 200 {
		b, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		cancel()
		c.t.Fatalf("open stream: HTTP %d %s", res.StatusCode, b)
	}
	s := &sseReader{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		defer func() { _ = res.Body.Close() }()
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case line == "":
				if ev.ID != "" {
					s.mu.Lock()
					s.events = append(s.events, ev)
					s.mu.Unlock()
				}
				ev = sseEvent{}
			case strings.HasPrefix(line, "id: "):
				ev.ID = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "event: "):
				ev.Name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				ev.Data = json.RawMessage(strings.TrimPrefix(line, "data: "))
			}
		}
		if err := sc.Err(); err != nil && ctx.Err() == nil {
			s.mu.Lock()
			s.err = err
			s.mu.Unlock()
		}
	}()
	return s
}

func (s *sseReader) close() {
	s.cancel()
	<-s.done
}

func (s *sseReader) snapshot() []sseEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]sseEvent(nil), s.events...)
}

func (s *sseReader) streamErr() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}

// parseEventID splits "block:logIndex".
func parseEventID(id string) (block, idx uint64, ok bool) {
	_, err := fmt.Sscanf(id, "%d:%d", &block, &idx)
	return block, idx, err == nil
}

// idLess reports whether event id a is strictly before b.
func idLess(a, b string) bool {
	ab, ai, ok1 := parseEventID(a)
	bb, bi, ok2 := parseEventID(b)
	if !ok1 || !ok2 {
		return false
	}
	return ab < bb || (ab == bb && ai < bi)
}

// ---------------------------------------------------------------- typed data

// typedDataDigest hashes a prepare response's typedData with go-ethereum's
// independent EIP-712 implementation.
func typedDataDigest(t testing.TB, raw json.RawMessage) common.Hash {
	t.Helper()
	var td apitypes.TypedData
	if err := json.Unmarshal(raw, &td); err != nil {
		t.Fatalf("typedData unmarshal: %v\n%s", err, raw)
	}
	h, _, err := apitypes.TypedDataAndHash(td)
	if err != nil {
		t.Fatalf("typedData hash: %v", err)
	}
	return common.BytesToHash(h)
}

var erc20Transfer = func() abi.ABI {
	a, err := abi.JSON(strings.NewReader(`[{"type":"function","name":"transfer","inputs":[{"name":"to","type":"address"},{"name":"amount","type":"uint256"}],"outputs":[{"name":"","type":"bool"}],"stateMutability":"nonpayable"}]`))
	if err != nil {
		panic(err)
	}
	return a
}()
