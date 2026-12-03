package agent_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/agent"
)

func TestAirClient_untrustedResponses(t *testing.T) {
	big := `{"offers":[{"offerId":"` + strings.Repeat("a", agent.AirMaxResponse) + `"}]}`
	cases := []struct {
		name, reason string
		status       int
		handler      http.HandlerFunc
	}{
		{"oversized", "too_large", 200, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(big)) }},
		{"garbage", "malformed", 200, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`<html>not json`)) }},
		{"wrong types", "malformed", 200, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"offers":"nope"}`)) }},
		{"redirect", "redirect", 302, func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://evil.example/air/search", http.StatusFound)
		}},
		{"problem", "problem", 404, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"type":"urn:aevumair:problem:offer-not-found","title":"x","status":404,"detail":"` + strings.Repeat("d", 500) + `"}`))
		}},
		{"5xx without body", "http_error", 502, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(502) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(c.handler)
			defer srv.Close()
			_, err := agent.NewHTTPAirClient(nil).Search(context.Background(), srv.URL, agent.AirSearchRequest{Origin: "TPE"})
			var ae *agent.AirError
			if !errors.As(err, &ae) || ae.Reason != c.reason || ae.Status != c.status {
				t.Fatalf("err = %#v", err)
			}
			if c.name == "problem" && (ae.Type != "offer-not-found" || len([]rune(ae.Detail)) > 121) {
				t.Fatalf("problem = %#v", ae)
			}
		})
	}
	t.Run("bad base url", func(t *testing.T) {
		_, err := agent.NewHTTPAirClient(nil).Order(context.Background(), "file:///etc/passwd", common.Hash{})
		var ae *agent.AirError
		if !errors.As(err, &ae) || ae.Reason != "bad_base_url" {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("ok", func(t *testing.T) {
		var path string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path = r.URL.Path
			_, _ = w.Write([]byte(`{"orderKey":"0x0000000000000000000000000000000000000000000000000000000000000001","status":"fulfilled","bookingReference":"ABC123"}`))
		}))
		defer srv.Close()
		o, err := agent.NewHTTPAirClient(nil).Order(context.Background(), srv.URL+"/", common.Hash{1})
		if err != nil || o.Status != "fulfilled" || o.BookingReference != "ABC123" || !strings.HasPrefix(path, "/air/orders/0x01") {
			t.Fatalf("o=%+v err=%v path=%s", o, err, path)
		}
	})
}
