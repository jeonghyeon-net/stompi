package nam

import (
	"encoding/json"
	"errors"
	"math"
)

// newConvNet makes the ConvNet of NeuralAmpModelerCore: blocks of a dilated
// convolution of two taps, a batch norm, which goes into the weights, and an
// activation, then a linear head.
// https://github.com/sdatkinson/NeuralAmpModelerCore/blob/main/NAM/convnet.cpp
func newConvNet(config json.RawMessage, w []float32) (*graph, error) {
	var c struct {
		Channels   int             `json:"channels"`
		Dilations  []int           `json:"dilations"`
		BatchNorm  bool            `json:"batchnorm"`
		Activation json.RawMessage `json:"activation"`
		Groups     int             `json:"groups"`
		In         *int            `json:"in_channels"`
		Out        *int            `json:"out_channels"`
	}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if c.In != nil && *c.In != 1 || c.Out != nil && *c.Out != 1 {
		return nil, errors.New("only ConvNets of one input and one output are supported")
	}
	if c.Channels < 1 || len(c.Dilations) == 0 {
		return nil, errors.New("a ConvNet without blocks")
	}
	a, err := parseActivation(c.Activation)
	if err != nil {
		return nil, err
	}
	n := &graph{outs: 1, warm: 1}
	m := &n.m
	r := &weights{w: w}
	ins := make([]*line, len(c.Dilations)+1)
	for i, d := range c.Dilations {
		rows := c.Channels
		if i == 0 {
			rows = 1
		}
		ins[i] = m.line(rows, d)
		n.warm += d
	}
	n.input = ins[0]
	ins[len(c.Dilations)] = m.line(c.Channels, 0)
	for i, d := range c.Dilations {
		in, out := ins[i], ins[i+1]
		conv, err := r.conv(c.Channels, in.rows, 2, max(c.Groups, 1))
		if err != nil {
			return nil, err
		}
		bias := r.bias(c.Channels, !c.BatchNorm)
		scale := make([]float32, c.Channels)
		for i := range scale {
			scale[i] = 1
		}
		if c.BatchNorm {
			mean, variance, weight, shift := r.take(c.Channels), r.take(c.Channels), r.take(c.Channels), r.take(c.Channels)
			eps := r.take(1)[0]
			loc := make([]float32, c.Channels)
			for i := range scale {
				scale[i] = weight[i] / float32(math.Sqrt(float64(eps+variance[i])))
				loc[i] = shift[i] - scale[i]*mean[i]
			}
			bias = func(o int) float32 { return loc[o] }
		}
		p := newProduct(out.place(), c.Channels, taps(in, 2, d), true,
			func(o, j int) float32 { return scale[o] * conv(o, j/2, j%2) }, bias)
		n.step(func(tiles int) {
			p.run(m, tiles)
			for row := range out.rows {
				a.apply(out.place().row(m, row, tiles*tile), row)
			}
		})
	}
	head := r.take(c.Channels)
	bias := r.take(1)
	n.out = scratchPlace(m.scratch(1))
	last := ins[len(c.Dilations)]
	p := newProduct(n.out, 1, taps(last, 1, 1), true, func(_, j int) float32 { return head[j] }, func(int) float32 { return bias[0] })
	n.step(func(tiles int) { p.run(m, tiles) })
	return n, r.check()
}

// newLinear makes a Linear model, a filter of finite impulse response.
func newLinear(config json.RawMessage, w []float32) (*graph, error) {
	var c struct {
		Field int  `json:"receptive_field"`
		Bias  bool `json:"bias"`
		In    *int `json:"in_channels"`
		Out   *int `json:"out_channels"`
	}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if c.In != nil && *c.In != 1 || c.Out != nil && *c.Out != 1 {
		return nil, errors.New("only Linear models of one input and one output are supported")
	}
	if c.Field < 1 {
		return nil, errors.New("a Linear model without a response")
	}
	r := &weights{w: w}
	response := r.take(c.Field)
	bias := r.bias(1, c.Bias)
	n := &graph{outs: 1, warm: c.Field}
	m := &n.m
	n.input = m.line(1, c.Field-1)
	n.out = scratchPlace(m.scratch(1))
	var src []int
	for k := range c.Field {
		src = append(src, n.input.place().source(0, k))
	}
	p := newProduct(n.out, 1, src, true, func(_, j int) float32 { return response[j] }, bias)
	n.step(func(tiles int) { p.run(m, tiles) })
	return n, r.check()
}
