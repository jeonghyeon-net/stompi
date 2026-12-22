package neural_amp_modeler

import (
	"math"
	"testing"
)

func TestTanh(t *testing.T) {
	input := make([]float32, 40000)
	for i := range input {
		input[i] = float32(i-20000) * 6e-4
	}
	output := append([]float32{}, input...)
	tanh(&output[0], len(output))
	for i, v := range output {
		if want := math.Tanh(float64(input[i])); math.Abs(float64(v)-want) > 3e-7 {
			t.Fatalf("tanh(%g) is %g, not %g", input[i], v, want)
		}
	}
}
