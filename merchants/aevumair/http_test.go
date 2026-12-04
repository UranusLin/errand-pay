package aevumair

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/core/commerce"
	"github.com/UranusLin/errand-pay/core/eip712"
)

func (e *unitEnv) server() *httptest.Server {
	srv := httptest.NewServer(e.s.Handler())
	e.t.Cleanup(srv.Close)
	return srv
}

type httpResult struct {
	status int
	ctype  string
	body   []byte
}

func do(t *testing.T, method, url string, body string) httpResult {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return httpResult{resp.StatusCode, resp.Header.Get("Content-Type"), b}
}

func (h httpResult) problem(t *testing.T) Problem {
	t.Helper()
	if !strings.HasPrefix(h.ctype, "application/problem+json") {
		t.Fatalf("content-type %q (status %d, body %s)", h.ctype, h.status, h.body)
	}
	var p Problem
	if err := json.Unmarshal(h.body, &p); err != nil {
		t.Fatal(err)
	}
	if p.Status != h.status || !strings.HasPrefix(p.Type, "urn:aevumair:problem:") {
		t.Fatalf("problem %+v (http %d)", p, h.status)
	}
	return p
}

func searchBody(mut func(m map[string]any)) string {
	m := map[string]any{"origin": "TPE", "destination": "NRT", "date": "2026-12-20", "cabin": "economy", "adults": 1, "maxStops": 0}
	if mut != nil {
		mut(m)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestHTTP_validation(t *testing.T) {
	e := newUnit(t)
	srv := e.server()
	u := srv.URL

	cases := []struct {
		name, method, path, body string
		status                   int
		ptype                    string
	}{
		{"bad IATA", "POST", "/air/search", searchBody(func(m map[string]any) { m["origin"] = "TP1" }), 400, "validation"},
		{"same airports", "POST", "/air/search", searchBody(func(m map[string]any) { m["destination"] = "TPE" }), 400, "validation"},
		{"past date", "POST", "/air/search", searchBody(func(m map[string]any) { m["date"] = "2026-11-30" }), 400, "validation"},
		{"bad date", "POST", "/air/search", searchBody(func(m map[string]any) { m["date"] = "2026-02-30" }), 400, "validation"},
		{"bad cabin", "POST", "/air/search", searchBody(func(m map[string]any) { m["cabin"] = "steerage" }), 400, "validation"},
		{"too many adults", "POST", "/air/search", searchBody(func(m map[string]any) { m["adults"] = 9 }), 400, "validation"},
		{"unknown field", "POST", "/air/search", searchBody(func(m map[string]any) { m["passengerName"] = "x" }), 400, "invalid-json"},
		{"not json", "POST", "/air/search", "{", 400, "invalid-json"},
		{"trailing data", "POST", "/air/search", searchBody(nil) + "{}", 400, "invalid-json"},
		{"body cap", "POST", "/air/search", `{"origin":"` + strings.Repeat("A", 70<<10) + `"}`, 413, "body-too-large"},
		{"unknown offer", "POST", "/air/quote", quoteBody("off_nope", e.vault), 404, "offer-not-found"},
		{"bad vault", "POST", "/air/quote", quoteBody("off_tpe_1", common.Address{0x01}), 422, "unknown-vault"},
		{"bad taskId", "POST", "/air/quote", `{"offerId":"off_tpe_1","vault":"` + e.vault.Hex() + `","taskId":"0x12","intentHash":"` + common.Hash{1}.Hex() + `"}`, 400, "invalid-json"},
		{"zero taskId", "POST", "/air/quote", `{"offerId":"off_tpe_1","vault":"` + e.vault.Hex() + `","taskId":"` + common.Hash{}.Hex() + `","intentHash":"` + common.Hash{1}.Hex() + `"}`, 400, "validation"},
		{"missing offerId", "POST", "/air/quote", `{"vault":"` + e.vault.Hex() + `","taskId":"` + common.Hash{1}.Hex() + `","intentHash":"` + common.Hash{1}.Hex() + `"}`, 400, "validation"},
		{"bad order key", "GET", "/air/orders/0x1234", "", 400, "validation"},
		{"unknown order", "GET", "/air/orders/" + common.Hash{9}.Hex(), "", 404, "not-found"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := do(t, c.method, u+c.path, c.body)
			if h.status != c.status {
				t.Fatalf("status %d want %d: %s", h.status, c.status, h.body)
			}
			if p := h.problem(t); p.Type != "urn:aevumair:problem:"+c.ptype {
				t.Fatalf("type %s want %s (%s)", p.Type, c.ptype, p.Detail)
			}
		})
	}

	t.Run("expired offer", func(t *testing.T) {
		e.fd.Expire("off_tpe_1")
		h := do(t, "POST", u+"/air/quote", quoteBody("off_tpe_1", e.vault))
		if h.status != 409 || h.problem(t).Type != "urn:aevumair:problem:offer-expired" {
			t.Fatalf("status %d %s", h.status, h.body)
		}
	})
}

func TestHTTP_expiredQuoteAndLimits(t *testing.T) {
	e := newUnit(t)
	u := e.server().URL
	h := do(t, "POST", u+"/air/quote", quoteBody("off_tpe_1", e.vault))
	if h.status != 200 {
		t.Fatalf("quote %d %s", h.status, h.body)
	}
	var q QuoteResponse
	if err := json.Unmarshal(h.body, &q); err != nil {
		t.Fatal(err)
	}
	if v := do(t, "GET", u+"/air/orders/"+q.OrderKey.Hex(), ""); v.status != 200 || !bytes.Contains(v.body, []byte(`"status":"quoted"`)) {
		t.Fatalf("order view %d %s", v.status, v.body)
	}
	e.clk.Advance(11 * time.Minute)
	if v := do(t, "GET", u+"/air/orders/"+q.OrderKey.Hex(), ""); v.status != 200 || !bytes.Contains(v.body, []byte(`"status":"expired"`)) {
		t.Fatalf("expired quote view %d %s", v.status, v.body)
	}

	// At most 20 live quotes per vault.
	for i := 0; i < maxLiveQuotesPerVault; i++ {
		if h := do(t, "POST", u+"/air/quote", quoteBody("off_tpe_1", e.vault)); h.status != 200 {
			t.Fatalf("quote %d: %d %s", i, h.status, h.body)
		}
	}
	h = do(t, "POST", u+"/air/quote", quoteBody("off_tpe_1", e.vault))
	if h.status != 429 || h.problem(t).Type != "urn:aevumair:problem:too-many-quotes" {
		t.Fatalf("21st quote: %d %s", h.status, h.body)
	}
}

func TestHTTP_perIPLimit(t *testing.T) {
	e := newUnit(t)
	u := e.server().URL
	for i := 0; i < 60; i++ {
		if h := do(t, "GET", u+"/air/info", ""); h.status != 200 {
			t.Fatalf("request %d: %d", i, h.status)
		}
	}
	h := do(t, "GET", u+"/air/info", "")
	if h.status != 429 || h.problem(t).Type != "urn:aevumair:problem:rate-limited" {
		t.Fatalf("61st: %d %s", h.status, h.body)
	}
}

func TestHTTP_infoSearchHealth(t *testing.T) {
	e := newUnit(t)
	u := e.server().URL
	var info Info
	h := do(t, "GET", u+"/air/info", "")
	if err := json.Unmarshal(h.body, &info); err != nil || info.Name != "Aevum Air" || info.Merchant != e.cfg.Merchant || info.Rate != "0.01" || info.ChainID != 44005 || !strings.Contains(info.TimeNote, "local time") {
		t.Fatalf("info %s (%v)", h.body, err)
	}
	h = do(t, "POST", u+"/air/search", searchBody(func(m map[string]any) { m["origin"] = " tpe " }))
	var sr SearchResponse
	if err := json.Unmarshal(h.body, &sr); err != nil || h.status != 200 || len(sr.Offers) != 1 {
		t.Fatalf("search %d %s", h.status, h.body)
	}
	o := sr.Offers[0]
	if !strings.HasPrefix(o.OfferID, "off_tpe_1.s") || o.PriceUSD != "268.00" || o.Amount != "2680000" || o.Item.Hash() == (common.Hash{}) || o.Display != "$268.00 → 2.68 tUSD8 (demo rate 1:100)" {
		t.Fatalf("offer %+v", o)
	}
	var hz Health
	h = do(t, "GET", u+"/healthz", "")
	if err := json.Unmarshal(h.body, &hz); err != nil || hz.Merchant != e.cfg.Merchant || hz.ChainID != 44005 || hz.Head == 0 || hz.Name != "Aevum Air" {
		t.Fatalf("healthz %d %s", h.status, h.body)
	}
	if !bytes.Contains(h.body, []byte(`"cursor":49`)) {
		t.Fatalf("healthz cursor: %s", h.body)
	}
}

func quoteBody(offerID string, vault common.Address) string {
	return fmt.Sprintf(`{"offerId":%q,"vault":%q,"taskId":%q,"intentHash":%q}`, offerID, vault.Hex(), common.Hash{0xaa}.Hex(), common.Hash{0xbb}.Hex())
}

func TestQuote_cartMatchesOfferAndSignatureRecoversMerchant(t *testing.T) {
	e := newUnit(t)
	c := NewClient(e.server().URL, nil)
	q, err := c.Quote(e.ctx, QuoteRequest{OfferID: "off_tpe_1", Vault: e.vault, TaskID: common.Hash{0xaa}, IntentHash: common.Hash{0xbb}})
	if err != nil {
		t.Fatal(err)
	}
	head, _ := e.ch.Head(e.ctx)
	want := commerce.FlightItem{
		OfferID: "off_tpe_1", Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1,
		DepartAt: "2026-12-20T08:30:00Z", ArriveAt: "2026-12-20T12:45:00Z", Carrier: "ZZ", FlightNumber: "ZZ802", PriceUSD: "268.00", Rate: "0.01",
	}
	if q.Item != want {
		t.Fatalf("item %+v", q.Item)
	}
	cart, err := q.Cart.EIP712()
	if err != nil {
		t.Fatal(err)
	}
	if cart.OrderID != commerce.OrderID(e.cfg.Merchant, q.QuoteID) || cart.Merchant != e.cfg.Merchant ||
		cart.Amount.Cmp(big.NewInt(2_680_000)) != 0 || cart.ItemsHash != want.Hash() ||
		cart.TaskID != (common.Hash{0xaa}) || cart.IntentHash != (common.Hash{0xbb}) ||
		cart.FulfillBy != head.Time+1800 || cart.Expiry != head.Time+600 {
		t.Fatalf("cart %+v", q.Cart)
	}
	if len(q.QuoteID) != 32 {
		t.Fatalf("quote id %q", q.QuoteID)
	}
	if q.OrderKey != crypto.Keccak256Hash(common.LeftPadBytes(e.vault[:], 32), cart.OrderID[:]) {
		t.Fatal("orderKey")
	}
	digest, err := eip712.CartDigest(eip712.VaultDomain(44005, e.vault), cart)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := eip712.Recover(digest, q.MerchantSig)
	if err != nil || signer != e.cfg.Merchant {
		t.Fatalf("signer %s err %v", signer, err)
	}
	if q.Display != "$268.00 → 2.68 tUSD8 (demo rate 1:100)" || q.ExpiresAt != time.Unix(int64(cart.Expiry), 0).UTC().Format(time.RFC3339) {
		t.Fatalf("display/expiresAt %q %q", q.Display, q.ExpiresAt)
	}
	// A cart signed for another vault does not verify for this one.
	other, _ := eip712.CartDigest(eip712.VaultDomain(44005, common.Address{0x77}), cart)
	if s2, _ := eip712.Recover(other, q.MerchantSig); s2 == e.cfg.Merchant {
		t.Fatal("signature not bound to the vault domain")
	}
}

func TestQuote_priceRefreshedNotTrustedFromSearch(t *testing.T) {
	e := newUnit(t)
	c := NewClient(e.server().URL, nil)
	sr, err := c.Search(e.ctx, SearchRequest{Origin: "TPE", Destination: "NRT", Date: "2026-12-20", Cabin: "economy", Adults: 1})
	if err != nil || len(sr.Offers) != 1 || sr.Offers[0].PriceUSD != "268.00" {
		t.Fatalf("search %+v %v", sr, err)
	}
	e.fd.SetPrice("off_tpe_1", "300.00")
	q, err := c.Quote(e.ctx, QuoteRequest{OfferID: "off_tpe_1", Vault: e.vault, TaskID: common.Hash{1}, IntentHash: common.Hash{2}})
	if err != nil {
		t.Fatal(err)
	}
	if q.Item.PriceUSD != "300.00" || q.Cart.Amount != "3000000" {
		t.Fatalf("quote used stale price: %+v %+v", q.Item, q.Cart)
	}
	// The booking uses the Duffel price stored with the quote.
	key := e.pay(q)
	e.mustPass()
	if e.state(key) != stFulfilled || e.fd.Calls()[0].TotalAmount != "300.00" {
		t.Fatalf("state=%s calls=%+v", e.state(key), e.fd.Calls())
	}
}

func TestQuote_markdownApplied(t *testing.T) {
	e := newUnit(t)
	e.cfg.Markdown = "0.15"
	e.cfg.Name = "ShadyFly"
	e.restart()
	q := e.quote("off_tpe_1")
	if q.Item.PriceUSD != "227.80" || q.Cart.Amount != "2278000" {
		t.Fatalf("%+v %+v", q.Item, q.Cart)
	}
	key := e.pay(q)
	e.mustPass()
	// Duffel is paid its own price, not the marked-down one.
	if e.state(key) != stFulfilled || e.fd.Calls()[0].TotalAmount != "268.00" {
		t.Fatalf("state=%s calls=%+v", e.state(key), e.fd.Calls())
	}
}

func httpServer(t *testing.T, s *Service) string {
	t.Helper()
	srv := httptest.NewServer(s.Handler())
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestHTTP_onlyBookableOwnersAreSold(t *testing.T) {
	realAir := unitOffer("off_eva_1", "180.00", true)
	realAir.OwnerIATA = "BR"
	e := newUnit(t, unitOffer("off_tpe_1", "268.00", true), realAir)
	u := e.server().URL
	h := do(t, "POST", u+"/air/search", searchBody(nil))
	var sr SearchResponse
	if err := json.Unmarshal(h.body, &sr); err != nil || len(sr.Offers) != 1 || sr.Skipped.NotBookable != 1 ||
		!bytes.Contains(h.body, []byte(`"skipped":{"notBookable":1,"invalid":0,"nonUsd":0}`)) {
		t.Fatalf("search %s", h.body)
	}
	h = do(t, "POST", u+"/air/quote", quoteBody("off_eva_1", e.vault))
	if h.status != 422 || h.problem(t).Type != "urn:aevumair:problem:offer-not-bookable" {
		t.Fatalf("quote %d %s", h.status, h.body)
	}
}
