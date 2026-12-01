package main

import (
	"bytes"
	"strings"
	"testing"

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
		{"serve stub", []string{"serve"}, 1, "not implemented yet"},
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
