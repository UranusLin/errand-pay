package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/store/storetest"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name string
		args []string
		code int
		out  string
	}{
		{"no args", nil, 2, "usage:"},
		{"unknown", []string{"bogus"}, 2, "unknown command"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if got := run(tc.args, &buf); got != tc.code {
				t.Errorf("exit code = %d, want %d", got, tc.code)
			}
			if !strings.Contains(buf.String(), tc.out) {
				t.Errorf("stderr %q missing %q", buf.String(), tc.out)
			}
		})
	}
}

func TestMigrate_requiresDatabaseURL(t *testing.T) {
	t.Setenv("ERRAND_DATABASE_URL", "")
	var buf bytes.Buffer
	if got := run([]string{"migrate"}, &buf); got != 1 {
		t.Errorf("exit code = %d, want 1", got)
	}
	if !strings.Contains(buf.String(), "ERRAND_DATABASE_URL") {
		t.Errorf("stderr %q does not name the missing variable", buf.String())
	}
}

func TestMigrate_appliesAndIsRepeatable(t *testing.T) {
	t.Setenv("ERRAND_DATABASE_URL", storetest.SchemaDSN(t))
	for range 2 {
		var buf bytes.Buffer
		if got := run([]string{"migrate"}, &buf); got != 0 {
			t.Fatalf("exit code = %d, stderr %q", got, buf.String())
		}
	}
}

const testSecret = "0123456789abcdef0123456789abcdef"

func serveEnv(t *testing.T, pk string) {
	t.Helper()
	t.Setenv("ERRAND_DATABASE_URL", "postgres://errand:errand@127.0.0.1:1/errand")
	t.Setenv("ERRAND_SESSION_SECRET", testSecret)
	t.Setenv("ERRAND_RELAYER_PK", pk)
	t.Setenv("ERRAND_DEPLOYMENTS", "/nonexistent/deployments.json")
}

func TestServe_requiresRelayerKey(t *testing.T) {
	serveEnv(t, "")
	var buf bytes.Buffer
	if got := run([]string{"serve"}, &buf); got != 1 {
		t.Fatalf("exit code = %d, want 1", got)
	}
	if !strings.Contains(buf.String(), "ERRAND_RELAYER_PK") {
		t.Fatalf("stderr %q must name ERRAND_RELAYER_PK", buf.String())
	}
}

func TestServe_invalidRelayerKeyIsNotEchoed(t *testing.T) {
	for _, pk := range []string{"0xTOPSECRETnotAHexKey123", "0x1234", strings.Repeat("00", 32)} {
		serveEnv(t, pk)
		var buf bytes.Buffer
		if got := run([]string{"serve"}, &buf); got != 1 {
			t.Fatalf("pk %q: exit code = %d, want 1", pk, got)
		}
		out := buf.String()
		if !strings.Contains(out, "ERRAND_RELAYER_PK") || strings.Contains(out, "TOPSECRET") || strings.Contains(out, "1234") {
			t.Fatalf("pk %q: stderr %q", pk, out)
		}
	}
}

func TestServe_configErrorsFailFast(t *testing.T) {
	serveEnv(t, "")
	t.Setenv("ERRAND_DATABASE_URL", "")
	var buf bytes.Buffer
	if got := run([]string{"serve"}, &buf); got != 1 || !strings.Contains(buf.String(), "ERRAND_DATABASE_URL") {
		t.Fatalf("exit %d, stderr %q", got, buf.String())
	}
}

func TestServe_secondInstanceOnSameDatabaseIsRefused(t *testing.T) {
	dsn := storetest.SchemaDSN(t)
	// A random key, not the production one: advisory locks are database-wide
	// and the test database may be shared with a local `errand serve`.
	prev := instanceLockKey
	instanceLockKey = int64(uuid.New().ID())
	t.Cleanup(func() { instanceLockKey = prev })
	held, err := store.AcquireInstanceLock(context.Background(), dsn, instanceLockKey)
	if err != nil {
		t.Fatalf("hold lock: %v", err)
	}
	defer held.Release()
	serveEnv(t, strings.Repeat("11", 32))
	t.Setenv("ERRAND_DATABASE_URL", dsn)
	var buf bytes.Buffer
	if got := run([]string{"serve"}, &buf); got != 1 {
		t.Fatalf("exit code = %d, want 1; stderr %q", got, buf.String())
	}
	if !strings.Contains(buf.String(), "another errand serve instance is using this database") {
		t.Fatalf("stderr %q", buf.String())
	}
	if strings.Contains(buf.String(), "errand:errand@") {
		t.Fatalf("stderr leaks the database URL: %q", buf.String())
	}
}

func TestServe_productionLockKeyIsTheStoreConstant(t *testing.T) {
	if instanceLockKey != store.InstanceLockKey {
		t.Fatalf("instanceLockKey = %d, want store.InstanceLockKey %d", instanceLockKey, store.InstanceLockKey)
	}
}
