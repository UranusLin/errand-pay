package commerce

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// require is a minimal stand-in for testify's require (not a dependency of this module).
var require = req{}

type req struct{}

func msg(m []any) string {
	if len(m) == 0 {
		return ""
	}
	return fmt.Sprint(m...)
}

func (req) NoError(t *testing.T, err error, m ...any) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v %s", err, msg(m))
	}
}

func (req) Error(t *testing.T, err error, m ...any) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error %s", msg(m))
	}
}

func (req) Equal(t *testing.T, want, got any, m ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Fatalf("not equal: want %v, got %v %s", want, got, msg(m))
	}
}

func (req) NotEqual(t *testing.T, a, b any, m ...any) {
	t.Helper()
	if reflect.DeepEqual(a, b) {
		t.Fatalf("expected different values, both %v %s", a, msg(m))
	}
}

func (req) True(t *testing.T, v bool, m ...any) {
	t.Helper()
	if !v {
		t.Fatalf("expected true %s", msg(m))
	}
}

func (req) False(t *testing.T, v bool, m ...any) {
	t.Helper()
	if v {
		t.Fatalf("expected false %s", msg(m))
	}
}

func (req) Nil(t *testing.T, v any, m ...any) {
	t.Helper()
	if v != nil && !reflect.ValueOf(v).IsNil() {
		t.Fatalf("expected nil, got %v %s", v, msg(m))
	}
}

func (req) Contains(t *testing.T, s, sub string, m ...any) {
	t.Helper()
	if !strings.Contains(s, sub) {
		t.Fatalf("%q does not contain %q %s", s, sub, msg(m))
	}
}

func (req) ErrorIs(t *testing.T, err, target error, m ...any) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("error %v is not %v %s", err, target, msg(m))
	}
}

func (req) ErrorAs(t *testing.T, err error, target any, m ...any) {
	t.Helper()
	if !errors.As(err, target) {
		t.Fatalf("error %v is not assignable to %T %s", err, target, msg(m))
	}
}
