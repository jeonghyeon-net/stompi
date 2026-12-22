package neural_amp_modeler

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// linear is the Linear model of NeuralAmpModelerCore: a filter of finite
// impulse response, for each channel the same, or from one input to each
// output, or from each input to one output.
// https://github.com/sdatkinson/NeuralAmpModelerCore/blob/main/NAM/linear.cpp
type linear struct {
	in, out int
	paths   []*signal.Convolver
	bias    []float32
	taps    int
	input   [MaxFrames]float32
	output  []float32
}

// newLinear reads its response at a step, for another rate than its own.
func newLinear(configuration json.RawMessage, weights []float32, step float64) (*linear, error) {
	settings := struct {
		Field int  `json:"receptive_field"`
		Bias  bool `json:"bias"`
		In    int  `json:"in_channels"`
		Out   int  `json:"out_channels"`
	}{In: 1, Out: 1}
	if err := json.Unmarshal(configuration, &settings); err != nil {
		return nil, err
	}
	if settings.Field < 1 || settings.In < 1 || settings.Out < 1 || max(settings.In, settings.Out) > 64 || settings.In != settings.Out && settings.In != 1 && settings.Out != 1 {
		return nil, errors.New("a Linear model without a response")
	}
	source := &weightReader{values: weights}
	linear := &linear{in: settings.In, out: settings.Out, bias: make([]float32, settings.Out), output: make([]float32, settings.Out*MaxFrames)}
	responses := max(settings.In, settings.Out)
	if settings.In == settings.Out {
		responses = 1
	}
	var response *signal.Response
	for range responses {
		samples := source.take(settings.Field)
		if step != 1 {
			samples = signal.Resample(samples, step)
			for i := range samples {
				samples[i] *= float32(step)
			}
		}
		linear.taps = max(len(samples), 1)
		response = signal.NewPlan(0, len(samples)).Prepare(samples)
		linear.paths = append(linear.paths, signal.NewConvolver(response))
	}
	for len(linear.paths) < max(settings.In, settings.Out) {
		linear.paths = append(linear.paths, signal.NewConvolver(response))
	}
	if settings.Bias {
		if settings.In == settings.Out {
			v := source.take(1)[0]
			for i := range linear.bias {
				linear.bias[i] = v
			}
		} else {
			copy(linear.bias, source.take(settings.Out))
		}
	}
	return linear, source.check()
}

func (l *linear) run(input []float32, inputStep int, output []float32, outputStep, frames int) {
	for i := range l.out {
		out := l.output[i*MaxFrames:][:frames]
		for t := range out {
			out[t] = l.bias[i]
		}
	}
	for i, convolver := range l.paths {
		in, out := l.input[:frames], l.output[min(i, l.out-1)*MaxFrames:][:frames]
		copy(in, input[min(i, l.in-1)*inputStep:])
		convolver.Process(in)
		for t, v := range in {
			out[t] += v
		}
	}
	for i := range l.out {
		copy(output[i*outputStep:i*outputStep+frames], l.output[i*MaxFrames:])
	}
}

func (l *linear) memory() [][]float32       { return nil }
func (l *linear) follow(neuralNetwork) bool { return false }

func (l *linear) inputs() int  { return l.in }
func (l *linear) outputs() int { return l.out }

func (l *linear) settle(input []float32) []float32 {
	return hold(l, input, l.taps, nil)
}

// reset leaves the past, which the response forgets in its time.
func (l *linear) reset() {}

// hold plays an input to a network for frames, or until done says it is, and returns
// what comes last.
func hold(network neuralNetwork, input []float32, frames int, done func() bool) []float32 {
	const block = 16
	in, out := make([]float32, len(input)*block), make([]float32, network.outputs()*block)
	for i := range in {
		in[i] = input[i/block]
	}
	for t := 0; t < frames; t += block {
		network.run(in, block, out, block, block)
		if done != nil && done() {
			break
		}
	}
	last := make([]float32, network.outputs())
	for i := range last {
		last[i] = out[i*block+block-1]
	}
	return last
}

// sequence is networks after one another.
type sequence struct {
	networks      []neuralNetwork
	input, output []float32
}

func (l *loader) sequence(configuration json.RawMessage) (neuralNetwork, error) {
	var settings struct {
		Models []json.RawMessage `json:"models"`
	}
	if err := json.Unmarshal(configuration, &settings); err != nil {
		return nil, err
	}
	if len(settings.Models) == 0 {
		return nil, errors.New("a sequence without models")
	}
	sequence, widest := &sequence{}, 0
	for i, data := range settings.Models {
		network, err := l.whole(data)
		if err != nil {
			return nil, fmt.Errorf("model %d: %w", i, err)
		}
		if i > 0 && network.inputs() != sequence.networks[i-1].outputs() {
			return nil, fmt.Errorf("model %d does not fit the one before", i)
		}
		sequence.networks = append(sequence.networks, network)
		widest = max(widest, network.outputs())
	}
	sequence.input, sequence.output = make([]float32, widest*MaxFrames), make([]float32, widest*MaxFrames)
	return sequence, nil
}

func (s *sequence) run(input []float32, inputStep int, output []float32, outputStep, frames int) {
	for i, network := range s.networks {
		if i == len(s.networks)-1 {
			network.run(input, inputStep, output, outputStep, frames)
			return
		}
		network.run(input, inputStep, s.output, MaxFrames, frames)
		s.input, s.output = s.output, s.input
		input, inputStep = s.input, MaxFrames
	}
}

func (s *sequence) memory() (all [][]float32) {
	for _, network := range s.networks {
		all = append(all, network.memory()...)
	}
	return all
}

func (s *sequence) follow(from neuralNetwork) bool {
	other, _ := from.(*sequence)
	all := true
	for i, network := range s.networks {
		if other == nil {
			all = network.follow(nil) && all
		} else {
			network.follow(other.networks[i])
		}
	}
	return all
}

func (s *sequence) inputs() int  { return s.networks[0].inputs() }
func (s *sequence) outputs() int { return s.networks[len(s.networks)-1].outputs() }

func (s *sequence) settle(input []float32) []float32 {
	for _, network := range s.networks {
		input = network.settle(input)
	}
	return input
}

func (s *sequence) reset() {
	for _, network := range s.networks {
		network.reset()
	}
}
