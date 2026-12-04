package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/crypto"

	"github.com/UranusLin/errand-pay/core/chain/chaintest"
	"github.com/UranusLin/errand-pay/core/store/storetest"
	"github.com/UranusLin/errand-pay/merchants/aevumair"
)

const anvilKey2 = "5de4111afa1a4b94908f83103eb1f1706367c2e68ca870fc3fb9a804cdab365a" // public anvil dev key

func TestRun_usageAndUnknownCommand(t *testing.T) {
	var b bytes.Buffer
	if code := run(nil, &b); code != 2 || !strings.Contains(b.String(), "serve") {
		t.Fatalf("no args: %d %q", code, b.String())
	}
	b.Reset()
	if code := run([]string{"nope"}, &b); code != 2 || !strings.Contains(b.String(), "unknown command") {
		t.Fatalf("unknown: %d %q", code, b.String())
	}
}

// serve refuses a live Duffel token before touching the network or the
// database, and neither the token nor the key reaches the output.
func TestServe_refusesLiveDuffelTokenWithoutEcho(t *testing.T) {
	t.Setenv("AIR_MERCHANT_PK", anvilKey2)
	t.Setenv("DUFFEL_TEST_TOKEN", "duffel_live_SUPERSECRET")
	t.Setenv("AIR_FAKE_DUFFEL", "")
	t.Setenv("AIR_DATABASE_URL", "postgres://nobody@127.0.0.1:1/none")
	var b bytes.Buffer
	if code := run([]string{"serve"}, &b); code != 1 {
		t.Fatalf("exit %d: %s", code, b.String())
	}
	out := b.String()
	if !strings.Contains(out, "duffel_test_") || strings.Contains(out, "SUPERSECRET") || strings.Contains(out, anvilKey2[:16]) {
		t.Fatalf("output: %s", out)
	}
}

func TestServe_badKeyNotEchoed(t *testing.T) {
	t.Setenv("AIR_MERCHANT_PK", "zz"+anvilKey2[2:])
	t.Setenv("AIR_FAKE_DUFFEL", "1")
	t.Setenv("AIR_DATABASE_URL", "postgres://nobody@127.0.0.1:1/none")
	var b bytes.Buffer
	if code := run([]string{"serve"}, &b); code != 1 {
		t.Fatalf("exit %d", code)
	}
	if strings.Contains(b.String(), anvilKey2[2:18]) || !strings.Contains(b.String(), "AIR_MERCHANT_PK") {
		t.Fatalf("output: %s", b.String())
	}
}

// serve with AIR_FAKE_DUFFEL=1 on a local anvil: health, info and search work,
// two instances for one merchant key are refused, SIGINT shuts down cleanly.
func TestServe_fakeDuffelSmoke(t *testing.T) {
	rpc, key := chaintest.StartAnvil(t)
	dsn := storetest.SchemaDSN(t)
	dep := chaintest.DeployAll(t, rpc, key)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_ = l.Close()
	// A fresh key: the per-merchant advisory lock is database-wide, so a fixed
	// key could collide with another run on the shared dev database.
	mk, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	mkHex := hex.EncodeToString(crypto.FromECDSA(mk))
	t.Setenv("AIR_MERCHANT_PK", mkHex)
	t.Setenv("AIR_FAKE_DUFFEL", "1")
	t.Setenv("DUFFEL_TEST_TOKEN", "")
	t.Setenv("AIR_DATABASE_URL", dsn)
	t.Setenv("AIR_RPC_URL", rpc)
	t.Setenv("AIR_DEPLOYMENTS", chaintest.WriteDeployments(t, dep))
	t.Setenv("AIR_HTTP_ADDR", addr)

	var out syncBuf
	done := make(chan int, 1)
	go func() { done <- run([]string{"serve"}, &out) }()
	base := "http://" + addr
	deadline := time.Now().Add(20 * time.Second)
	for {
		resp, err := http.Get(base + "/healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
		}
		select {
		case code := <-done:
			t.Fatalf("serve exited %d: %s", code, out.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("serve not ready: %s", out.String())
		}
		time.Sleep(50 * time.Millisecond)
	}

	c := aevumair.NewClient(base, nil)
	ctx := context.Background()
	info, err := c.Info(ctx)
	if err != nil || info.Name != "Aevum Air" || info.ChainID != 44005 {
		t.Fatalf("info %+v %v", info, err)
	}
	sr, err := c.Search(ctx, aevumair.SearchRequest{Origin: "TPE", Destination: "NRT", Date: time.Now().UTC().AddDate(0, 0, 7).Format("2006-01-02"), Cabin: "economy", Adults: 1, MaxStops: 1})
	if err != nil || len(sr.Offers) != 3 || sr.Offers[0].PriceUSD != "199.99" {
		t.Fatalf("search %+v %v", sr, err)
	}

	var second syncBuf
	if code := run([]string{"serve"}, &second); code != 1 || !strings.Contains(second.String(), "another aevumair instance") {
		t.Fatalf("second instance: %d %s", code, second.String())
	}

	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("exit %d: %s", code, out.String())
		}
	case <-time.After(20 * time.Second):
		t.Fatal("serve did not stop")
	}
	logs := out.String()
	for _, w := range []string{"worker=fulfil", "worker=release", "worker=sweep"} {
		if !strings.Contains(logs, w) {
			t.Fatalf("%s not started: %s", w, logs)
		}
	}
	if !strings.Contains(logs, "FAKE DUFFEL") || strings.Contains(logs, mkHex[:16]) {
		t.Fatalf("logs: %s", logs)
	}
}

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
