package neural_amp_modeler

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
	c := struct {
		Channels   int             `json:"channels"`
		Dilations  []int           `json:"dilations"`
		BatchNorm  bool            `json:"batchnorm"`
		Activation json.RawMessage `json:"activation"`
		Groups     int             `json:"groups"`
		In         int             `json:"in_channels"`
		Out        int             `json:"out_channels"`
	}{Groups: 1, In: 1, Out: 1}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if c.Channels < 1 || c.In < 1 || c.Out < 1 || len(c.Dilations) == 0 {
		return nil, errors.New("a ConvNet without blocks")
	}
	a, err := parseActivation(c.Activation)
	if err != nil {
		return nil, err
	}
	n := &graph{}
	m := &n.m
	r := &weights{w: w}
	ins := make([]*line, len(c.Dilations)+1)
	for i, d := range c.Dilations {
		if d < 1 {
			return nil, errors.New("a dilation under 1")
		}
		rows := c.Channels
		if i == 0 {
			rows = c.In
		}
		ins[i] = m.line(rows, d)
	}
	n.input = ins[0]
	ins[len(c.Dilations)] = m.line(c.Channels, 0)
	var before *product
	for i, d := range c.Dilations {
		in, out := ins[i], ins[i+1]
		conv, err := r.conv(c.Channels, in.rows, 2, c.Groups)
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
		p := m.product(product{y: out, rows: c.Channels, from: in, n: in.rows}, taps(2, d),
			func(o, i, t int) float32 { return scale[o] * conv(o, i, t) }, nil, bias)
		if before != nil {
			before.follow(p)
		}
		before = p
		n.step(func(i int) {
			p.run(m, i)
			a.apply(out.frames(m, i), out.step)
		})
	}
	head, err := r.conv(c.Out, c.Channels, 1, 1)
	if err != nil {
		return nil, err
	}
	n.out = m.line(c.Out, 0)
	p := m.product(product{y: n.out, rows: c.Out, from: ins[len(c.Dilations)], n: c.Channels}, taps(1, 1), head, nil, r.bias(c.Out, true))
	n.step(func(i int) { p.run(m, i) })
	m.ready()
	return n, r.check()
}
