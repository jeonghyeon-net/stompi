package signal

import (
	"math"
	"runtime"
	"testing"
)

func TestTanh(t *testing.T) {
	for x := float32(-8); x <= 8; x += 0.001 {
		if d := math.Abs(float64(Tanh(x)) - math.Tanh(float64(x))); d > 2e-4 {
			t.Fatalf("Tanh(%v) is off by %v", x, d)
		}
	}
}

func TestFlushDenormals(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	FlushDenormals()
	if v := divide(1e-38, 1e3); math.Float32bits(v) != 0 {
		t.Errorf("1e-41 is %#x", math.Float32bits(v))
	}
}

//go:noinline
func divide(first, second float32) float32 { return first / second }
