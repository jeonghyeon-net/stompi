package neural_amp_modeler

import (
	"encoding/json"
	"errors"
	"math"
)

// newConvolutionNetwork makes the ConvNet of NeuralAmpModelerCore: blocks of a dilated
// convolution of two taps, a batch norm, which goes into the weights, and an
// activation, then a linear head.
// https://github.com/sdatkinson/NeuralAmpModelerCore/blob/main/NAM/convnet.cpp
func newConvolutionNetwork(configuration json.RawMessage, weights []float32) (*graph, error) {
	settings := struct {
		Channels   int             `json:"channels"`
		Dilations  []int           `json:"dilations"`
		BatchNorm  bool            `json:"batchnorm"`
		Activation json.RawMessage `json:"activation"`
		Groups     int             `json:"groups"`
		In         int             `json:"in_channels"`
		Out        int             `json:"out_channels"`
	}{Groups: 1, In: 1, Out: 1}
	if err := json.Unmarshal(configuration, &settings); err != nil {
		return nil, err
	}
	if settings.Channels < 1 || settings.In < 1 || settings.Out < 1 || len(settings.Dilations) == 0 {
		return nil, errors.New("a ConvNet without blocks")
	}
	activation, err := parseActivation(settings.Activation)
	if err != nil {
		return nil, err
	}
	graph := &graph{}
	memory := &graph.store
	source := &weightReader{values: weights}
	lines := make([]*line, len(settings.Dilations)+1)
	for i, dilation := range settings.Dilations {
		if dilation < 1 {
			return nil, errors.New("a dilation under 1")
		}
		rows := settings.Channels
		if i == 0 {
			rows = settings.In
		}
		lines[i] = memory.line(rows, dilation)
	}
	graph.input = lines[0]
	lines[len(settings.Dilations)] = memory.line(settings.Channels, 0)
	var before *product
	for i, dilation := range settings.Dilations {
		in, out := lines[i], lines[i+1]
		convolution, err := source.convolution(settings.Channels, in.rows, 2, settings.Groups)
		if err != nil {
			return nil, err
		}
		bias := source.bias(settings.Channels, !settings.BatchNorm)
		scale := make([]float32, settings.Channels)
		for i := range scale {
			scale[i] = 1
		}
		if settings.BatchNorm {
			average, variance, weight, shift := source.take(settings.Channels), source.take(settings.Channels), source.take(settings.Channels), source.take(settings.Channels)
			epsilon := source.take(1)[0]
			mean := make([]float32, settings.Channels)
			for i := range scale {
				scale[i] = weight[i] / float32(math.Sqrt(float64(epsilon+variance[i])))
				mean[i] = shift[i] - scale[i]*average[i]
			}
			bias = func(output int) float32 { return mean[output] }
		}
		product := memory.product(product{to: out, rows: settings.Channels, from: in, inputs: in.rows}, taps(2, dilation),
			func(output, input, tap int) float32 { return scale[output] * convolution(output, input, tap) }, nil, bias)
		if before != nil {
			before.follow(product)
		}
		before = product
		graph.step(func(index int) {
			product.run(memory, index)
			activation.apply(out.frames(memory, index), out.step)
		})
	}
	head, err := source.convolution(settings.Out, settings.Channels, 1, 1)
	if err != nil {
		return nil, err
	}
	graph.out = memory.line(settings.Out, 0)
	product := memory.product(product{to: graph.out, rows: settings.Out, from: lines[len(settings.Dilations)], inputs: settings.Channels}, taps(1, 1), head, nil, source.bias(settings.Out, true))
	graph.step(func(index int) { product.run(memory, index) })
	memory.ready()
	return graph, source.check()
}
