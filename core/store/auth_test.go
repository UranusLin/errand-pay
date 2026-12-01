package store_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/UranusLin/errand-pay/core/store/storetest"
)

func TestNonce_singleUseAndExpiry(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	now := time.Now()
	if err := s.CreateNonce(ctx, "abcdef0123", now.Add(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.ConsumeNonce(ctx, "abcdef0123", now); err != nil || !ok {
		t.Fatalf("first consume = %v, %v", ok, err)
	}
	if ok, _ := s.ConsumeNonce(ctx, "abcdef0123", now); ok {
		t.Fatal("second consume must fail")
	}
	if ok, _ := s.ConsumeNonce(ctx, "unknown000", now); ok {
		t.Fatal("unknown nonce must fail")
	}
	if err := s.CreateNonce(ctx, "expired000", now.Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.ConsumeNonce(ctx, "expired000", now); ok {
		t.Fatal("expired nonce must fail")
	}
}

func TestNonce_concurrentConsumeWinsOnce(t *testing.T) {
	s := storetest.New(t)
	ctx := context.Background()
	now := time.Now()
	if err := s.CreateNonce(ctx, "race000000", now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := s.ConsumeNonce(ctx, "race000000", now); ok {
				wins.Add(1)
			}
		}()
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("wins = %d, want 1", wins.Load())
	}
}
