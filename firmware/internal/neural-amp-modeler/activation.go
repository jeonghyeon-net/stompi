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
	"Identity":    func(sample float32) float32 { return sample },
	"Softsigmoid": func(sample float32) float32 { return 0.5 * (1 + sample/(1+max(sample, -sample))) },
	"ReLU6":       func(sample float32) float32 { return min(max(sample, 0), 6) },
	"Hardsigmoid": func(sample float32) float32 { return min(max(sample+3, 0), 6) * (1.0 / 6) },
	"ELU":         exponentialLinear,
	"CELU":        exponentialLinear,
	"SELU": func(sample float32) float32 {
		if sample > 0 {
			return 1.0507009873554805 * sample
		}
		return 1.0507009873554805 * 1.6732632423543772 * exponentialLinear(sample)
	},
	"GELU": func(sample float32) float32 {
		return 0.5 * sample * float32(1+math.Erf(float64(sample)/math.Sqrt2))
	},
	"Softplus": softplus,
	"Mish":     func(sample float32) float32 { return sample * float32(math.Tanh(float64(softplus(sample)))) },
}

func exponentialLinear(sample float32) float32 {
	if sample > 0 {
		return sample
	}
	return float32(math.Expm1(float64(sample)))
}

func softplus(sample float32) float32 {
	return max(sample, 0) + float32(math.Log1p(math.Exp(-math.Abs(float64(sample)))))
}

func parseActivation(raw json.RawMessage) (*activation, error) {
	var name string
	if json.Unmarshal(raw, &name) == nil {
		raw = nil
	} else {
		var options struct{ Type, Name string }
		if err := json.Unmarshal(raw, &options); err != nil {
			return nil, fmt.Errorf("activation %s: %w", raw, err)
		}
		name = options.Type + options.Name // the trainer writes the one, or the other in a ConvNet
	}
	activation := &activation{kind: name}
	switch name {
	case "Tanh", "Fasttanh", "exact tanh", "ReLU", "Sigmoid", "SiLU", "Hardswish", "Softsign":
	case "LeakyReLU", "PReLU":
		options := struct {
			NegativeSlope  *float32  `json:"negative_slope"`
			NegativeSlopes []float32 `json:"negative_slopes"`
		}{}
		if raw != nil {
			if err := json.Unmarshal(raw, &options); err != nil {
				return nil, err
			}
		}
		activation.slopes = []float32{0.01}
		if options.NegativeSlope != nil {
			activation.slopes[0] = *options.NegativeSlope
		} else if name == "PReLU" && options.NegativeSlopes != nil {
			activation.slopes = options.NegativeSlopes
		}
	case "Hardtanh", "LeakyHardtanh", "LeakyHardTanh":
		options := struct {
			MinValue *float32 `json:"min_val"`
			MaxValue *float32 `json:"max_val"`
			MinSlope *float32 `json:"min_slope"`
			MaxSlope *float32 `json:"max_slope"`
		}{}
		if raw != nil {
			if err := json.Unmarshal(raw, &options); err != nil {
				return nil, err
			}
		}
		or := func(given *float32, otherwise float32) float32 {
			if given != nil {
				return *given
			}
			return otherwise
		}
		slope := float32(0.01)
		if name == "Hardtanh" {
			slope = 0
		}
		activation.kind = "LeakyHardtanh"
		activation.low = [2]float32{or(options.MinValue, -1), or(options.MinSlope, slope)}
		activation.high = [2]float32{or(options.MaxValue, 1), or(options.MaxSlope, slope)}
	default:
		if activation.other = others[name]; activation.other == nil {
			return nil, fmt.Errorf("unknown activation %q", name)
		}
	}
	return activation, nil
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
func (a *activation) apply(input []float32, rows int) {
	switch a.kind {
	case "Tanh", "Fasttanh":
		activate(&input[0], nil, len(input), tanhConstants, true)
	case "exact tanh":
		tanh(&input[0], len(input))
	case "ReLU":
		for i, v := range input {
			if !(v > 0) {
				input[i] = 0
			}
		}
	case "LeakyReLU", "PReLU":
		for i, v := range input {
			if !(v > 0) {
				input[i] = a.slopes[i%rows%len(a.slopes)] * v
			}
		}
	case "Sigmoid":
		for i, v := range input {
			input[i] = sigmoid(v)
		}
	case "SiLU":
		for i, v := range input {
			input[i] = v * sigmoid(v)
		}
	case "Hardswish":
		for i, v := range input {
			input[i] = v * min(max(v+3, 0), 6) * (1.0 / 6)
		}
	case "Softsign":
		for i, v := range input {
			input[i] = v / (1 + max(v, -v))
		}
	case "LeakyHardtanh":
		for i, v := range input {
			if v < a.low[0] {
				input[i] = (v-a.low[0])*a.low[1] + a.low[0]
			} else if v > a.high[0] {
				input[i] = (v-a.high[0])*a.high[1] + a.high[0]
			}
		}
	default:
		for i, v := range input {
			input[i] = a.other(v)
		}
	}
}

func sigmoid(sample float32) float32 { return 1 / (1 + signal.Exp2(-1.442695*sample)) }
