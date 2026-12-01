package relayer

import (
	"math/big"
	"testing"
)

func TestBump(t *testing.T) {
	for _, in := range []int64{0, 1, 7, 1_000_000_000, 123_456_789_012} {
		got := bump(big.NewInt(in))
		floor := new(big.Int).Mul(big.NewInt(in), big.NewInt(125))
		floor.Div(floor, big.NewInt(100))
		if got.Cmp(floor) < 0 || got.Cmp(big.NewInt(in)) <= 0 {
			t.Errorf("bump(%d) = %s, want > input and >= 1.25x", in, got)
		}
	}
	in := big.NewInt(100)
	bump(in)
	if in.Int64() != 100 {
		t.Error("bump mutated its argument")
	}
}

func TestOptions_zeroMaxGasMeansDefaultCeiling(t *testing.T) {
	if got := (Options{}).withDefaults().MaxGas; DefaultMaxGas != 6_000_000 || got != DefaultMaxGas {
		t.Fatalf("zero MaxGas -> %d, want the 6,000,000 default", got)
	}
	if got := (Options{MaxGas: 21_000}).withDefaults().MaxGas; got != 21_000 {
		t.Fatalf("explicit MaxGas -> %d, want 21000", got)
	}
}
