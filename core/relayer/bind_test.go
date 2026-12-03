package relayer_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"

	"github.com/UranusLin/errand-pay/core/relayer"
)

// flakyNonceNode fails eth_getTransactionCount(pending) the first n times.
type flakyNonceNode struct {
	*ethclient.Client
	mu    sync.Mutex
	fails int
	calls int
}

func (n *flakyNonceNode) PendingNonceAt(ctx context.Context, a common.Address) (uint64, error) {
	n.mu.Lock()
	n.calls++
	fail := n.calls <= n.fails
	n.mu.Unlock()
	if fail {
		return 0, errors.New("520: origin error")
	}
	return n.Client.PendingNonceAt(ctx, a)
}

// Final wave G12: a transient RPC error while Run binds the relayer state is
// retried with backoff instead of ending the process.
func TestRun_bindRetriesTransientRPCError(t *testing.T) {
	e := setup(t)
	node := &flakyNonceNode{Client: e.eth, fails: 3}
	logs := &lockedBuf{}
	r := e.newRelayer(relayer.Options{Backend: node, BindRetry: 5 * time.Millisecond, Logger: newTextLogger(logs)})
	run(t, r)
	res, err := r.Submit(context.Background(), e.request("after-flaky-bind"))
	if err != nil {
		t.Fatal(err)
	}
	if got := wait(t, r, res.ID); got.Status != relayer.StatusMined {
		t.Fatalf("result %+v", got)
	}
	node.mu.Lock()
	calls := node.calls
	node.mu.Unlock()
	if calls < 4 || !strings.Contains(logs.String(), "relayer bind failed; retrying") {
		t.Fatalf("pending-nonce calls %d, logs:\n%s", calls, logs.String())
	}
}

type lockedBuf struct {
	mu sync.Mutex
	b  strings.Builder
}

func (l *lockedBuf) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuf) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func newTextLogger(w *lockedBuf) *slog.Logger { return slog.New(slog.NewTextHandler(w, nil)) }
