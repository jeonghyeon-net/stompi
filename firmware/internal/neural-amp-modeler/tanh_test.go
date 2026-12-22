package neural_amp_modeler

import (
	"math"
	"testing"
)

func TestTanh(t *testing.T) {
	x := make([]float32, 40000)
	for i := range x {
		x[i] = float32(i-20000) * 6e-4
	}
	y := append([]float32{}, x...)
	tanh(&y[0], len(y))
	for i, v := range y {
		if want := math.Tanh(float64(x[i])); math.Abs(float64(v)-want) > 3e-7 {
			t.Fatalf("tanh(%g) is %g, not %g", x[i], v, want)
		}
	}
}
