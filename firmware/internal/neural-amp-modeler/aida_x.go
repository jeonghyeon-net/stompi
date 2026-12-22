package neural_amp_modeler

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// looseNumber is a number of a file that may be in quotes, or missing.
type looseNumber struct{ value *float64 }

func (n *looseNumber) UnmarshalJSON(data []byte) error {
	if v, err := strconv.ParseFloat(strings.Trim(string(data), `" `), 64); err == nil {
		n.value = &v
	}
	return nil
}

func (n looseNumber) or(other float64) float64 {
	if n.value == nil {
		return other
	}
	return *n.value
}

// kerasLayer is a layer of a Keras model as RTNeural reads it.
type kerasLayer struct {
	Type       string      `json:"type"`
	Activation string      `json:"activation"`
	Shape      []*int      `json:"shape"`
	Kernel     []int       `json:"kernel_size"`
	Dilation   []int       `json:"dilation"`
	Groups     int         `json:"groups"`
	Epsilon    looseNumber `json:"epsilon"`
	Weights    *int        `json:"weights"` // which of the lists
}

// aidaX reads a model of AIDA-X: a network of Keras in the JSON of RTNeural. It
// may take one or two knobs of the amp beside the sound.
// https://github.com/jatinchowdhury18/RTNeural/blob/main/RTNeural/model_loader.h
// https://github.com/AidaDSP/aidadsp-lv2
func (l *loader) aidaX(data []byte) (neuralNetwork, error) {
	var file struct {
		Shape    []*int       `json:"in_shape"`
		Layers   []kerasLayer `json:"layers"`
		Skip     looseNumber  `json:"in_skip"`
		In       looseNumber  `json:"in_gain"`
		Out      looseNumber  `json:"out_gain"`
		Rate     looseNumber  `json:"samplerate"`
		Metadata struct {
			Rate looseNumber `json:"samplerate"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	inputs, err := last(file.Shape)
	if err != nil {
		return nil, err
	}
	if inputs > 3 {
		return nil, fmt.Errorf("a model of %d inputs, of which the pedal knows 3: the sound, the gain and the tone", inputs)
	}
	if err := l.setRate(file.Metadata.Rate.or(file.Rate.or(Rate))); err != nil {
		return nil, err
	}
	all := &sequence{}
	widest := inputs
	for i := 0; i < len(file.Layers); i++ {
		layer := &file.Layers[i]
		outputs, err := last(layer.Shape)
		if err != nil {
			return nil, fmt.Errorf("layer %d: %w", i, err)
		}
		var head *kerasLayer
		if next := i + 1; (layer.Type == "lstm" || layer.Type == "gru") && next < len(file.Layers) && file.Layers[next].dense() {
			head = &file.Layers[next]
			i = next
		}
		network, err := l.layer(layer, head, inputs, outputs)
		if err != nil {
			return nil, fmt.Errorf("layer %d, %s: %w", i, layer.Type, err)
		}
		all.networks = append(all.networks, network)
		inputs = network.outputs()
		widest = max(widest, inputs)
	}
	if len(all.networks) == 0 || inputs != 1 {
		return nil, errors.New("a model of more or less than one output")
	}
	all.input, all.output = make([]float32, widest*MaxFrames), make([]float32, widest*MaxFrames)
	skip := file.Skip.or(0)
	if skip != 0 && skip != 1 {
		return nil, fmt.Errorf("a model that skips %g inputs", skip)
	}
	decibels := func(gain looseNumber) float32 { return float32(math.Pow(10, gain.or(0)/20)) }
	return &adjusted{neuralNetwork: all, in: decibels(file.In), out: decibels(file.Out), skip: skip == 1}, nil
}

// setRate is for the rate of a file that is no .nam file.
func (l *loader) setRate(rate float64) error {
	if rate < 8000 || rate > 768000 {
		return fmt.Errorf("a model for %g Hz", rate)
	}
	l.rate = rate
	return nil
}

// last returns the size that a shape ends with.
func last(shape []*int) (int, error) {
	if len(shape) == 0 || len(shape) > 3 || shape[len(shape)-1] == nil {
		return 0, errors.New("a shape that is not of a sound")
	}
	size := *shape[len(shape)-1]
	if size < 1 || size > 4096 {
		return 0, fmt.Errorf("%d channels", size)
	}
	return size, nil
}

func (layer *kerasLayer) dense() bool {
	return layer.Type == "dense" || layer.Type == "time-distributed-dense"
}

// denseWeights reads the weights of a dense layer, those of each input in
// turn, and its biases, if it has any.
func denseWeights(from *weightReader, inputs, outputs int) (weight func(output, input, tap int) float32, bias func(int) float32) {
	raw := from.take(inputs * outputs)
	return func(output, input, _ int) float32 { return raw[input*outputs+output] }, from.bias(outputs, from.at < len(from.values))
}

func (l *loader) layer(layer, head *kerasLayer, inputs, outputs int) (neuralNetwork, error) {
	read := func(layer *kerasLayer) *weightReader {
		if layer.Weights == nil || *layer.Weights < 0 || *layer.Weights >= len(l.lists) {
			return &weightReader{}
		}
		return &weightReader{values: l.lists[*layer.Weights]}
	}
	from := read(layer)
	var network neuralNetwork
	var err error
	switch {
	case layer.Type == "lstm" || layer.Type == "gru":
		// a head of its own, which a dense layer takes the place of
		heads, weight := outputs, identity
		var bias func(int) float32
		if head != nil {
			if heads, err = last(head.Shape); err != nil {
				return nil, err
			}
			headWeights := read(head)
			weight, bias = denseWeights(headWeights, outputs, heads)
			if err := headWeights.check(); err != nil {
				return nil, err
			}
		}
		cells := &recurrent{inputs: inputs, hidden: outputs, outputs: heads, head: weight, headBias: bias}
		gates := 4
		if layer.Type == "gru" {
			gates = 3
		}
		input, state := from.take(inputs*gates*outputs), from.take(outputs*gates*outputs)
		cells.input = func(row, column int) float32 { return input[column*gates*outputs+row] }
		cells.state = func(row, column int) float32 { return state[column*gates*outputs+row] }
		cells.bias = from.take(gates * outputs)
		if layer.Type == "gru" {
			cells.stateBias = from.take(gates * outputs)
			network, err = newGatedRecurrentUnit(cells)
		} else {
			network, err = newLongShortTermMemory(cells)
		}
		if head != nil {
			layer = head // whose activation comes after it
		} else {
			layer = &kerasLayer{} // its own is the tanh of its cells
		}
		if err == nil && layer.Activation != "" && layer.Activation != "linear" {
			var after neuralNetwork
			if after, err = kerasActivation(layer.Activation, heads); err == nil {
				network = &sequence{networks: []neuralNetwork{network, after}, input: make([]float32, heads*MaxFrames), output: make([]float32, heads*MaxFrames)}
			}
		}
	case layer.dense():
		weight, bias := denseWeights(from, inputs, outputs)
		network, err = convolved(inputs, outputs, taps(1, 1), weight, bias, layer.Activation, nil)
	case layer.Type == "conv1d":
		if len(layer.Kernel) == 0 || len(layer.Dilation) == 0 {
			return nil, errors.New("no kernel or dilation")
		}
		kernel, dilation, groups := layer.Kernel[0], layer.Dilation[0], max(layer.Groups, 1)
		if kernel < 1 || kernel > most || dilation < 1 || dilation > most || inputs%groups != 0 || outputs%groups != 0 {
			return nil, fmt.Errorf("a kernel of %d, a dilation of %d and %d groups", kernel, dilation, groups)
		}
		each := inputs / groups
		raw := from.take(kernel * each * outputs)
		weight := func(output, input, tap int) float32 {
			if input/each != output/(outputs/groups) {
				return 0
			}
			return raw[(tap*each+input%each)*outputs+output]
		}
		network, err = convolved(inputs, outputs, taps(kernel, dilation), weight, from.bias(outputs, true), layer.Activation, nil)
	case layer.Type == "batchnorm":
		scale, shift := from.take(inputs), from.take(inputs)
		mean, variance := scale, shift
		if affine := from.at < len(from.values); affine {
			mean, variance = from.take(inputs), from.take(inputs)
		} else {
			scale, shift = nil, nil
		}
		gain := func(input int) float32 {
			g := 1 / float32(math.Sqrt(float64(variance[input])+layer.Epsilon.or(0)))
			if scale != nil {
				g *= scale[input]
			}
			return g
		}
		network, err = convolved(inputs, inputs, taps(1, 1), func(output, input, _ int) float32 {
			if output != input {
				return 0
			}
			return gain(input)
		}, func(input int) float32 {
			b := -mean[input] * gain(input)
			if shift != nil {
				b += shift[input]
			}
			return b
		}, "", nil)
	case layer.Type == "prelu":
		slopes := from.values
		if from.at = len(slopes); len(slopes) != 1 && len(slopes) != inputs {
			return nil, fmt.Errorf("%d slopes for %d channels", len(slopes), inputs)
		}
		network, err = convolved(inputs, inputs, taps(1, 1), identity, nil, "", &activation{kind: "PReLU", slopes: slopes})
	case layer.Type == "activation":
		network, err = kerasActivation(layer.Activation, inputs)
	default:
		return nil, errors.New("not a layer for a sound")
	}
	if err != nil {
		return nil, err
	}
	return network, from.check()
}

func identity(output, input, _ int) float32 {
	if output == input {
		return 1
	}
	return 0
}

func kerasActivation(name string, channels int) (neuralNetwork, error) {
	return convolved(channels, channels, taps(1, 1), identity, nil, name, nil)
}

// convolved makes a network of one convolution and an activation, by the name
// that Keras has for it, or another.
func convolved(inputs, outputs int, taps []int, weight func(output, input, tap int) float32, bias func(int) float32,
	name string, after *activation) (*graph, error) {
	if name != "" && name != "linear" {
		known := map[string]string{"tanh": "exact tanh", "relu": "ReLU", "sigmoid": "Sigmoid", "elu": "ELU"}[name]
		if known == "" {
			return nil, fmt.Errorf("unknown activation %q", name)
		}
		after = &activation{kind: known, other: others[known]}
	}
	network := &graph{}
	memory := &network.store
	network.input = memory.line(inputs, taps[0])
	network.out = memory.line(outputs, 0)
	step := memory.product(product{to: network.out, rows: outputs, from: network.input, inputs: inputs}, taps, weight, nil, bias)
	network.step(func(index int) {
		step.run(memory, index)
		if after != nil {
			after.apply(network.out.frames(memory, index), network.out.step)
		}
	})
	memory.ready()
	return network, nil
}

// adjusted is a network with a gain before and after it, which may add its
// input to its output.
type adjusted struct {
	neuralNetwork
	in, out float32
	skip    bool
	input   [3 * MaxFrames]float32
}

func (a *adjusted) run(input []float32, inputStep int, output []float32, outputStep, frames int) {
	for i := range a.inputs() {
		copy(a.input[i*MaxFrames:][:frames], input[i*inputStep:])
	}
	for t := range frames {
		a.input[t] *= a.in
	}
	a.neuralNetwork.run(a.input[:], MaxFrames, output, outputStep, frames)
	for t := range frames {
		if a.skip {
			output[t] += a.input[t]
		}
		output[t] *= a.out
	}
}

func (a *adjusted) follow(from neuralNetwork) bool {
	if other, ok := from.(*adjusted); ok {
		return a.neuralNetwork.follow(other.neuralNetwork)
	}
	return a.neuralNetwork.follow(nil)
}

func (a *adjusted) settle(input []float32) []float32 {
	output := a.neuralNetwork.settle(input)
	if a.skip {
		output[0] += input[0] * a.in
	}
	output[0] *= a.out
	return output
}
