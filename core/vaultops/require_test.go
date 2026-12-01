package vaultops_test

import (
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"testing"
)

// require is a tiny stand-in for testify's require (the module avoids the extra dependency).
var require = req{}

type req struct{}

func equal(a, b any) bool {
	if x, ok := a.(*big.Int); ok {
		y, ok := b.(*big.Int)
		return ok && x != nil && y != nil && x.Cmp(y) == 0
	}
	return reflect.DeepEqual(a, b)
}

func (req) NoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func (req) Error(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
}

func (req) ErrorIs(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("error %v does not match %v", err, target)
	}
}

func (req) Equal(t *testing.T, want, got any) {
	t.Helper()
	if !equal(want, got) {
		t.Fatalf("not equal:\nwant %#v\n got %#v", want, got)
	}
}

func (req) NotEqual(t *testing.T, a, b any) {
	t.Helper()
	if equal(a, b) {
		t.Fatalf("expected different values, both %v", a)
	}
}

func (req) True(t *testing.T, v bool, msg ...any) {
	t.Helper()
	if !v {
		t.Fatalf("expected true %v", fmt.Sprint(msg...))
	}
}

func (req) Len(t *testing.T, v any, n int) {
	t.Helper()
	if l := reflect.ValueOf(v).Len(); l != n {
		t.Fatalf("len = %d, want %d", l, n)
	}
}

func (req) Empty(t *testing.T, v any) {
	t.Helper()
	if reflect.ValueOf(v).Len() != 0 {
		t.Fatalf("expected empty, got %v", v)
	}
}

func (req) Contains(t *testing.T, container, item any) {
	t.Helper()
	cv := reflect.ValueOf(container)
	switch cv.Kind() {
	case reflect.Map:
		if cv.MapIndex(reflect.ValueOf(item)).IsValid() {
			return
		}
	case reflect.Slice:
		for i := range cv.Len() {
			if equal(cv.Index(i).Interface(), item) {
				return
			}
		}
	}
	t.Fatalf("%v does not contain %v", container, item)
}

func (req) Positive(t *testing.T, sign int) {
	t.Helper()
	if sign <= 0 {
		t.Fatal("expected positive")
	}
}

func (req) LessOrEqual(t *testing.T, a, b int) {
	t.Helper()
	if a > b {
		t.Fatalf("%d > %d", a, b)
	}
}
