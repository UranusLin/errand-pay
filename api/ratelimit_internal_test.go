package api

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiter_fullMapEvictsInsteadOfLockingOut(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newLimiter(10, func() time.Time { return now })
	l.maxKeys = 50
	for i := range 50 {
		now = now.Add(time.Millisecond)
		if ok, _ := l.allow("k" + string(rune('A'+i%26)) + string(rune('a'+i/26))); !ok {
			t.Fatalf("key %d denied", i)
		}
	}
	for i := range 500 {
		now = now.Add(time.Millisecond)
		if ok, _ := l.allow("new" + time.Duration(i).String()); !ok {
			t.Fatalf("new key %d locked out by a full map", i)
		}
		if len(l.buckets) > 50 {
			t.Fatalf("map grew to %d, cap 50", len(l.buckets))
		}
	}
}

func TestIPKey_groupsIPv6By64(t *testing.T) {
	a, b := ipKey("2001:db8:1:2::1"), ipKey("2001:db8:1:2:ffff:ffff:ffff:ffff")
	c := ipKey("2001:db8:1:3::1")
	if a != b || a == c {
		t.Fatalf("a=%s b=%s c=%s", a, b, c)
	}
	if ipKey("203.0.113.9") != "203.0.113.9" || ipKey("::ffff:203.0.113.9") != "::ffff:203.0.113.9" {
		t.Fatal("IPv4 must be keyed as is")
	}
}

func TestClientIP_trustProxy(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:99"
	r.Header.Add("X-Forwarded-For", "198.51.100.1, 198.51.100.2")
	r.Header.Add("X-Forwarded-For", "198.51.100.3")
	if got := clientIP(r, true); got != "198.51.100.3" {
		t.Fatalf("last element across header lines = %q", got)
	}
	if got := clientIP(r, false); got != "10.0.0.1" {
		t.Fatalf("untrusted = %q", got)
	}
	r.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := clientIP(r, true); got != "10.0.0.1" {
		t.Fatalf("invalid XFF must fall back, got %q", got)
	}
}
