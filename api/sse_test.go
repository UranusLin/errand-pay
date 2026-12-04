package api_test

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/UranusLin/errand-pay/api"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/store"
)

func ev(v common.Address, block uint64, idx uint) store.Event {
	return store.Event{Block: block, LogIndex: idx, Vault: &v, Name: "CartPaid", Address: v, Payload: []byte(fmt.Sprintf(`{"b":%d}`, block))}
}

type sseClient struct {
	t    *testing.T
	resp *http.Response
	sc   *bufio.Scanner
	ch   chan string
}

func openStream(t *testing.T, e *env, c *http.Cookie, lastID string) (*sseClient, context.CancelFunc) {
	t.Helper()
	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/v1/stream", nil)
	req.AddCookie(c)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	// Proxies (and Next's /api rewrite) must neither transform (gzip) nor buffer the stream.
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache, no-store, no-transform" {
		t.Fatalf("cache-control %q", cc)
	}
	if xb := resp.Header.Get("X-Accel-Buffering"); xb != "no" {
		t.Fatalf("x-accel-buffering %q", xb)
	}
	cl := newSSEClient(t, resp)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return cl, cancel
}

// next returns the next line, failing after the timeout.
func (c *sseClient) line(d time.Duration) (string, bool) {
	select {
	case l, ok := <-c.ch:
		return l, ok
	case <-time.After(d):
		return "", false
	}
}

// events reads n events and returns their ids (and checks the event/data lines).
func (c *sseClient) events(n int) []string {
	c.t.Helper()
	var ids []string
	for len(ids) < n {
		l, ok := c.line(3 * time.Second)
		if !ok {
			c.t.Fatalf("timed out after %v", ids)
		}
		if id, found := strings.CutPrefix(l, "id: "); found {
			ev, _ := c.line(time.Second)
			data, _ := c.line(time.Second)
			if ev != "event: CartPaid" || !strings.HasPrefix(data, "data: {") {
				c.t.Fatalf("bad event frame %q %q", ev, data)
			}
			ids = append(ids, id)
		}
	}
	return ids
}

func (c *sseClient) expectQuiet() {
	c.t.Helper()
	if l, ok := c.line(150 * time.Millisecond); ok && strings.HasPrefix(l, "id: ") {
		c.t.Fatalf("unexpected extra event %q", l)
	}
}

func TestStream_resumesFromLastEventID(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	v := vaultFor(owner)
	for i := uint64(1); i <= 4; i++ {
		e.store.addEvent(ev(v, i, 0))
	}
	e.store.addEvent(ev(common.HexToAddress(addrB), 2, 5)) // other vault never delivered
	cl, _ := openStream(t, e, c, "2:0")
	if got := cl.events(2); strings.Join(got, ",") != "3:0,4:0" {
		t.Fatalf("replay = %v", got)
	}
	cl.expectQuiet()
}

func TestStream_switchoverNoDuplicatesNoLoss(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	v := vaultFor(owner)
	other := common.HexToAddress(addrB)
	for i := uint64(1); i <= 3; i++ {
		e.store.addEvent(ev(v, i, 0))
	}
	// Events committed between Subscribe and the replay show up on both paths:
	// 2:0 and 3:0 are in the DB and also pushed live; 4:0 is live only (store lags);
	// a foreign vault's event must be filtered.
	e.events.preload = func(_ int, ch chan store.Event) {
		ch <- ev(v, 2, 0)
		ch <- ev(v, 3, 0)
		ch <- ev(other, 3, 1)
		ch <- ev(v, 4, 0)
	}
	cl, _ := openStream(t, e, c, "1:0")
	if got := cl.events(3); strings.Join(got, ",") != "2:0,3:0,4:0" {
		t.Fatalf("got %v", got)
	}
	cl.expectQuiet()
	// Subsequent live events flow, still deduplicated.
	e.events.sub(0) <- ev(v, 4, 0)
	e.events.sub(0) <- ev(v, 5, 0)
	if got := cl.events(1); got[0] != "5:0" {
		t.Fatalf("got %v", got)
	}
	cl.expectQuiet()
}

func TestStream_resyncAfterSubscriberClosed(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	v := vaultFor(owner)
	e.store.addEvent(ev(v, 1, 0))
	cl, _ := openStream(t, e, c, "1:0")
	cl.expectQuiet()
	waitSubs(t, e, 1)
	e.events.sub(0) <- ev(v, 2, 0)
	if got := cl.events(1); got[0] != "2:0" {
		t.Fatalf("got %v", got)
	}
	// The indexer overflowed this subscriber: events 3 and 4 were lost to it but are in the DB.
	e.store.addEvent(ev(v, 2, 0))
	e.store.addEvent(ev(v, 3, 0))
	e.store.addEvent(ev(v, 4, 0))
	close(e.events.sub(0))
	waitSubs(t, e, 2)
	if got := cl.events(2); strings.Join(got, ",") != "3:0,4:0" {
		t.Fatalf("resync delivered %v (2:0 must not repeat)", got)
	}
	e.events.sub(1) <- ev(v, 5, 0)
	if got := cl.events(1); got[0] != "5:0" {
		t.Fatalf("live after resync: %v", got)
	}
}

func TestStream_noLastEventIDStartsLive(t *testing.T) {
	e := newEnv(t)
	c, owner := e.session(t)
	v := vaultFor(owner)
	e.store.cursor = 5
	e.store.addEvent(ev(v, 1, 0))
	e.store.addEvent(ev(v, 5, 2))
	cl, _ := openStream(t, e, c, "")
	cl.expectQuiet() // history is not replayed without Last-Event-ID
	waitSubs(t, e, 1)
	e.events.sub(0) <- ev(v, 6, 0)
	if got := cl.events(1); got[0] != "6:0" {
		t.Fatalf("got %v", got)
	}
}

func TestStream_heartbeatAndDisconnect(t *testing.T) {
	e := newEnv(t, func(_ *config.Config, d *depsT) { d.HeartbeatInterval = 20 * time.Millisecond })
	c, _ := e.session(t)
	cl, cancel := openStream(t, e, c, "")
	var beats int
	deadline := time.After(2 * time.Second)
	for beats < 2 {
		select {
		case l := <-cl.ch:
			if strings.HasPrefix(l, ":") {
				beats++
			}
		case <-deadline:
			t.Fatal("no heartbeat comments")
		}
	}
	cancel()
}

func waitSubs(t *testing.T, e *env, n int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for e.events.count() < n {
		if time.Now().After(deadline) {
			t.Fatalf("only %d subscriptions", e.events.count())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestNewServer_openStreamDoesNotBlockShutdown(t *testing.T) {
	e := newEnv(t)
	c, _ := e.session(t)
	base, cancelBase := context.WithCancel(context.Background())
	defer cancelBase()
	srv := api.NewServer(base, "127.0.0.1:0", e.h)
	if srv.ReadHeaderTimeout != 5*time.Second || srv.ReadTimeout != 15*time.Second || srv.IdleTimeout != 60*time.Second {
		t.Fatalf("timeouts: %v %v %v", srv.ReadHeaderTimeout, srv.ReadTimeout, srv.IdleTimeout)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(ln) }()
	req, _ := http.NewRequest("GET", "http://"+ln.Addr().String()+"/v1/stream", nil)
	req.AddCookie(c)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	waitSubs(t, e, 1)
	cancelBase() // what errand serve does on SIGTERM
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	if err := srv.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown: %v (after %v)", err, time.Since(start))
	}
}

func newSSEClient(t *testing.T, resp *http.Response) *sseClient {
	cl := &sseClient{t: t, resp: resp, sc: bufio.NewScanner(resp.Body), ch: make(chan string, 256)}
	go func() {
		defer close(cl.ch)
		for cl.sc.Scan() {
			cl.ch <- cl.sc.Text()
		}
	}()
	return cl
}
