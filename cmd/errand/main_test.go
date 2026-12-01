package main

import (
	"bytes"
	"strings"
	"testing"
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
		{"migrate stub", []string{"migrate"}, 1, "not implemented yet"},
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
