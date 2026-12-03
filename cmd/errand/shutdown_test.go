package main

import (
	"context"
	"sync"
	"testing"
	"time"
)

// Final wave G13: on shutdown the HTTP server and the agent runs stop first
// (concurrently, within the grace period); only then are the relayer and
// indexer stopped, so a run finishing its payment can still use them.
func TestStopInOrder_backgroundLast(t *testing.T) {
	var mu sync.Mutex
	var order []string
	note := func(s string) {
		mu.Lock()
		order = append(order, s)
		mu.Unlock()
	}
	// Each stop waits for the other to have started: this completes only when
	// they run concurrently (sequential stops would wait out the grace).
	httpIn, agentIn := make(chan struct{}), make(chan struct{})
	meet := func(ctx context.Context, mine, other chan struct{}, name string) {
		close(mine)
		select {
		case <-other:
		case <-ctx.Done():
			t.Errorf("%s stop: the other stop never started (not concurrent)", name)
		}
		note(name)
	}
	stopInOrder(5*time.Second,
		func(ctx context.Context) { meet(ctx, httpIn, agentIn, "http") },
		func(ctx context.Context) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("agent shutdown without the grace deadline")
			}
			meet(ctx, agentIn, httpIn, "agent")
		},
		func() { note("background") },
	)
	if len(order) != 3 || order[2] != "background" {
		t.Fatalf("order %v", order)
	}
}

// The grace bounds the wait: background components stop even when the agent
// does not return in time.
func TestStopInOrder_graceBound(t *testing.T) {
	stopped := make(chan struct{})
	start := time.Now()
	stopInOrder(50*time.Millisecond,
		func(context.Context) {},
		func(ctx context.Context) { <-ctx.Done() },
		func() { close(stopped) },
	)
	select {
	case <-stopped:
	default:
		t.Fatal("background not stopped")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("took %s", d)
	}
}
