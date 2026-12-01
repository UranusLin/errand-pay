package agent_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/UranusLin/errand-pay/agent"
)

func air(t *testing.T, body string, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/air/info" || r.Method != http.MethodGet {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func info(name, addr, rate string) string {
	return fmt.Sprintf(`{"name":%q,"merchant":%q,"rate":%q,"extra":"ignored"}`, name, addr, rate)
}

func TestHTTPDirectory_validatesUntrustedInfo(t *testing.T) {
	good := air(t, info("Sky Air", merchA.Hex(), "0.01"), 200)
	cases := map[string]*httptest.Server{
		"bad address":     air(t, info("X", "0xnothex", "0.01"), 200),
		"zero address":    air(t, info("X", "0x0000000000000000000000000000000000000000", "0.01"), 200),
		"huge name":       air(t, info(strings.Repeat("n", 65), merchB.Hex(), "0.01"), 200),
		"control in name": air(t, info("a\x1bb", merchB.Hex(), "0.01"), 200),
		"empty name":      air(t, info("", merchB.Hex(), "0.01"), 200),
		"exp rate":        air(t, info("X", merchB.Hex(), "1e-2"), 200),
		"zero rate":       air(t, info("X", merchB.Hex(), "0"), 200),
		"negative rate":   air(t, info("X", merchB.Hex(), "-1"), 200),
		"padded rate":     air(t, info("X", merchB.Hex(), "0.010 "), 200),
		"7 dp rate":       air(t, info("X", merchB.Hex(), "0.0000001"), 200),
		"not json":        air(t, "<html>", 200),
		"server error":    air(t, "{}", 500),
		"too large":       air(t, info(strings.Repeat("n", 40000), merchB.Hex(), "0.01"), 200),
		"duplicate":       air(t, info("Dup", merchA.Hex(), "0.01"), 200),
	}
	urls := []string{good.URL}
	for _, s := range cases {
		urls = append(urls, s.URL)
	}
	urls = append(urls, "http://127.0.0.1:1") // unreachable
	infos, warns := agent.NewHTTPDirectory(urls).List(context.Background())
	if len(infos) != 1 || infos[0].Address != merchA || infos[0].Name != "Sky Air" || infos[0].Rate != "0.01" || infos[0].BaseURL != good.URL {
		t.Fatalf("infos = %+v", infos)
	}
	if len(warns) != len(urls)-1 {
		t.Fatalf("want %d warnings, got %d: %v", len(urls)-1, len(warns), warns)
	}
}

func TestHTTPDirectory_keepsConfigOrderAndSkipsRedirects(t *testing.T) {
	a := air(t, info("A", merchA.Hex(), "0.01"), 200)
	b := air(t, info("B", merchB.Hex(), "0.02"), 200)
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, a.URL+"/air/info", http.StatusFound)
	}))
	defer redir.Close()
	infos, warns := agent.NewHTTPDirectory([]string{b.URL, redir.URL, a.URL}).List(context.Background())
	if len(infos) != 2 || infos[0].Name != "B" || infos[1].Name != "A" || len(warns) != 1 {
		t.Fatalf("infos %+v warns %v", infos, warns)
	}
}
