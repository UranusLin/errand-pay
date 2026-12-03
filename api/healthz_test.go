package api_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UranusLin/errand-pay/api"
	"github.com/UranusLin/errand-pay/core/config"
)

// countingChain counts Head reads.
type countingChain struct {
	fakeChain
	heads *atomic.Int64
}

func (c countingChain) Head(ctx context.Context) (uint64, error) {
	c.heads.Add(1)
	return 1000 + uint64(c.heads.Load()), nil
}

// Final wave G14: /healthz is unauthenticated and unlimited, so it reuses the
// chain head for 1 s instead of an RPC call per request.
func TestHealthz_cachesHeadForOneSecond(t *testing.T) {
	heads := new(atomic.Int64)
	e := newEnv(t, func(_ *config.Config, d *api.Deps) {
		d.Chain = countingChain{fakeChain: fakeChain{undeployed: new(atomic.Bool)}, heads: heads}
	})
	for range 20 {
		if rec := e.call("GET", "/healthz", nil); rec.Code != 200 {
			t.Fatalf("healthz %d", rec.Code)
		}
	}
	if n := heads.Load(); n != 1 {
		t.Fatalf("%d head reads for 20 healthz calls within 1 s", n)
	}
	e.clock.Advance(1100 * time.Millisecond)
	_ = e.call("GET", "/healthz", nil)
	if n := heads.Load(); n != 2 {
		t.Fatalf("%d head reads after the cache expired", n)
	}
}
