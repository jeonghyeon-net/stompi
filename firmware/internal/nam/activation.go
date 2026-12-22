package nam

import (
	"encoding/json"
	"fmt"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// activation is a function that a network applies to each number, as
// NeuralAmpModelerCore defines it.
type activation struct {
	kind   string
	slopes []float32 // of LeakyReLU and PReLU, one a row or one for all
	low    [2]float32
	high   [2]float32 // of LeakyHardtanh: the value and the slope beyond it
}

func parseActivation(raw json.RawMessage) (*activation, error) {
	var name string
	if json.Unmarshal(raw, &name) == nil {
		raw = nil
	} else {
		var o struct{ Type string }
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, fmt.Errorf("activation %s: %w", raw, err)
		}
		name = o.Type
	}
	a := &activation{kind: name}
	switch name {
	case "Tanh", "Fasttanh", "Hardtanh", "ReLU", "Sigmoid", "SiLU", "Hardswish", "Softsign":
	case "LeakyReLU", "PReLU":
		o := struct {
			NegativeSlope  *float32  `json:"negative_slope"`
			NegativeSlopes []float32 `json:"negative_slopes"`
		}{}
		if raw != nil {
			if err := json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
		}
		a.slopes = []float32{0.01}
		if o.NegativeSlope != nil {
			a.slopes[0] = *o.NegativeSlope
		} else if name == "PReLU" && o.NegativeSlopes != nil {
			a.slopes = o.NegativeSlopes
		}
	case "LeakyHardtanh", "LeakyHardTanh":
		o := struct {
			MinVal   *float32 `json:"min_val"`
			MaxVal   *float32 `json:"max_val"`
			MinSlope *float32 `json:"min_slope"`
			MaxSlope *float32 `json:"max_slope"`
		}{}
		if raw != nil {
			if err := json.Unmarshal(raw, &o); err != nil {
				return nil, err
			}
		}
		or := func(v *float32, d float32) float32 {
			if v != nil {
				return *v
			}
			return d
		}
		a.kind = "LeakyHardtanh"
		a.low = [2]float32{or(o.MinVal, -1), or(o.MinSlope, 0.01)}
		a.high = [2]float32{or(o.MaxVal, 1), or(o.MaxSlope, 0.01)}
	default:
		return nil, fmt.Errorf("unknown activation %q", name)
	}
	return a, nil
}

// kernel reports whether the kernel activate can apply it, and how.
func (a *activation) kernel() (ok, tanh bool, slope float32) {
	switch a.kind {
	case "Tanh", "Fasttanh":
		return true, true, 0
	case "LeakyReLU":
		s := a.slopes[0]
		return s >= 0 && s <= 1, false, s
	}
	return false, false, 0
}

// apply works on a tile of so many rows.
func (a *activation) apply(x []float32, rows int) {
	switch a.kind {
	case "Tanh", "Fasttanh":
		activate(&x[0], nil, len(x), tanhConstants, true)
	case "Hardtanh":
		for i, v := range x {
			x[i] = min(max(v, -1), 1)
		}
	case "ReLU":
		for i, v := range x {
			if !(v > 0) {
				x[i] = 0
			}
		}
	case "LeakyReLU", "PReLU":
		for i, v := range x {
			if !(v > 0) {
				x[i] = a.slopes[i%rows%len(a.slopes)] * v
			}
		}
	case "Sigmoid":
		for i, v := range x {
			x[i] = sigmoid(v)
		}
	case "SiLU":
		for i, v := range x {
			x[i] = v * sigmoid(v)
		}
	case "Hardswish":
		for i, v := range x {
			x[i] = v * min(max(v+3, 0), 6) * (1.0 / 6)
		}
	case "Softsign":
		for i, v := range x {
			x[i] = v / (1 + max(v, -v))
		}
	case "LeakyHardtanh":
		for i, v := range x {
			if v < a.low[0] {
				x[i] = (v-a.low[0])*a.low[1] + a.low[0]
			} else if v > a.high[0] {
				x[i] = (v-a.high[0])*a.high[1] + a.high[0]
			}
		}
	}
}

func sigmoid(x float32) float32 { return 1 / (1 + dsp.Exp2(-1.442695*x)) }
