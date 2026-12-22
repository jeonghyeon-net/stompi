package neural_amp_modeler

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// activation is a function that a network applies to each number, as
// NeuralAmpModelerCore defines it.
type activation struct {
	kind   string
	slopes []float32 // of LeakyReLU and PReLU, one a row or one for all
	low    [2]float32
	high   [2]float32 // of LeakyHardtanh: the value and the slope beyond it
	other  func(float32) float32
}

// others are those that the trainer knows and NeuralAmpModelerCore does not.
var others = map[string]func(float32) float32{
	"Identity":    func(x float32) float32 { return x },
	"Softsigmoid": func(x float32) float32 { return 0.5 * (1 + x/(1+max(x, -x))) },
	"ReLU6":       func(x float32) float32 { return min(max(x, 0), 6) },
	"Hardsigmoid": func(x float32) float32 { return min(max(x+3, 0), 6) * (1.0 / 6) },
	"ELU":         exponentialLinear,
	"CELU":        exponentialLinear,
	"SELU": func(x float32) float32 {
		if x > 0 {
			return 1.0507009873554805 * x
		}
		return 1.0507009873554805 * 1.6732632423543772 * exponentialLinear(x)
	},
	"GELU": func(x float32) float32 {
		return 0.5 * x * float32(1+math.Erf(float64(x)/math.Sqrt2))
	},
	"Softplus": softplus,
	"Mish":     func(x float32) float32 { return x * float32(math.Tanh(float64(softplus(x)))) },
}

func exponentialLinear(x float32) float32 {
	if x > 0 {
		return x
	}
	return float32(math.Expm1(float64(x)))
}

func softplus(x float32) float32 {
	return max(x, 0) + float32(math.Log1p(math.Exp(-math.Abs(float64(x)))))
}

func parseActivation(raw json.RawMessage) (*activation, error) {
	var name string
	if json.Unmarshal(raw, &name) == nil {
		raw = nil
	} else {
		var o struct{ Type, Name string }
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, fmt.Errorf("activation %s: %w", raw, err)
		}
		name = o.Type + o.Name // the trainer writes the one, or the other in a ConvNet
	}
	a := &activation{kind: name}
	switch name {
	case "Tanh", "Fasttanh", "exact tanh", "ReLU", "Sigmoid", "SiLU", "Hardswish", "Softsign":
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
	case "Hardtanh", "LeakyHardtanh", "LeakyHardTanh":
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
		slope := float32(0.01)
		if name == "Hardtanh" {
			slope = 0
		}
		a.kind = "LeakyHardtanh"
		a.low = [2]float32{or(o.MinVal, -1), or(o.MinSlope, slope)}
		a.high = [2]float32{or(o.MaxVal, 1), or(o.MaxSlope, slope)}
	default:
		if a.other = others[name]; a.other == nil {
			return nil, fmt.Errorf("unknown activation %q", name)
		}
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
	case "exact tanh":
		tanh(&x[0], len(x))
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
	default:
		for i, v := range x {
			x[i] = a.other(v)
		}
	}
}

func sigmoid(x float32) float32 { return 1 / (1 + signal.Exp2(-1.442695*x)) }
