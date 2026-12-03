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
	start := time.Now()
	stopInOrder(time.Second,
		func(ctx context.Context) { time.Sleep(30 * time.Millisecond); note("http") },
		func(ctx context.Context) {
			if _, ok := ctx.Deadline(); !ok {
				t.Error("agent shutdown without the grace deadline")
			}
			time.Sleep(60 * time.Millisecond)
			note("agent")
		},
		func() { note("background") },
	)
	if len(order) != 3 || order[2] != "background" {
		t.Fatalf("order %v", order)
	}
	if d := time.Since(start); d > 85*time.Millisecond {
		t.Fatalf("http and agent did not stop concurrently: %s", d)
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
