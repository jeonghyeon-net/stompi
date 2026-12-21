package nam

import (
	"encoding/json"
	"errors"
	"math"
)

// lstm is the LSTM of NeuralAmpModelerCore, with the fast tanh and sigmoid
// of its plugin.
// https://github.com/sdatkinson/NeuralAmpModelerCore/blob/main/NAM/lstm.cpp
type lstm struct {
	cells []*cell
	head  []float32
	bias  float32
}

// cell keeps [input, hidden] together, as the weights take them, and the
// state of rest.
type cell struct {
	inputs, hidden int
	w, b, gates    []float32
	xh, c          []float32
	rest           []float32
}

func newLSTM(config json.RawMessage, w []float32) (*lstm, error) {
	var c struct {
		InputSize  int  `json:"input_size"`
		HiddenSize int  `json:"hidden_size"`
		NumLayers  int  `json:"num_layers"`
		In         *int `json:"in_channels"`
		Out        *int `json:"out_channels"`
	}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if c.InputSize != 1 || c.In != nil && *c.In != 1 || c.Out != nil && *c.Out != 1 {
		return nil, errors.New("only LSTMs of one input and one output are supported")
	}
	if c.HiddenSize < 1 || c.NumLayers < 1 {
		return nil, errors.New("an LSTM without cells")
	}
	r := &weights{w: w}
	l := &lstm{}
	h := c.HiddenSize
	for i := range c.NumLayers {
		in := h
		if i == 0 {
			in = c.InputSize
		}
		x := &cell{inputs: in, hidden: h, gates: make([]float32, 4*h), xh: make([]float32, in+h), c: make([]float32, h)}
		x.w = r.take(4 * h * (in + h))
		x.b = r.take(4 * h)
		copy(x.xh[in:], r.take(h))
		copy(x.c, r.take(h))
		x.rest = make([]float32, 2*h)
		l.cells = append(l.cells, x)
	}
	l.head = r.take(h)
	l.bias = r.take(1)[0]
	return l, r.check()
}

func (c *cell) step() {
	n := len(c.xh)
	xh := c.xh
	for g := range c.gates {
		w := c.w[g*n : g*n+n]
		w = w[:len(xh)]
		var a, b float32
		j := 0
		for ; j+1 < len(w); j += 2 {
			a += w[j] * xh[j]
			b += w[j+1] * xh[j+1]
		}
		if j < len(w) {
			a += w[j] * xh[j]
		}
		c.gates[g] = a + b + c.b[g]
	}
	h := c.hidden
	for i := range h {
		c.c[i] = fastSigmoid(c.gates[h+i])*c.c[i] + fastSigmoid(c.gates[i])*fastTanh(c.gates[2*h+i])
	}
	for i := range h {
		c.xh[c.inputs+i] = fastSigmoid(c.gates[3*h+i]) * fastTanh(c.c[i])
	}
}

func (l *lstm) run(x, y []float32, _ int) {
	for t, v := range x {
		in := v
		if in != in || math.IsInf(float64(in), 0) {
			in = 0
		}
		l.cells[0].xh[0] = in
		for i, c := range l.cells {
			if i > 0 {
				copy(c.xh[:c.inputs], l.cells[i-1].xh[l.cells[i-1].inputs:])
			}
			c.step()
		}
		last := l.cells[len(l.cells)-1]
		out := float32(0)
		for i, w := range l.head {
			out += w * last.xh[last.inputs+i]
		}
		y[t] = out + l.bias
	}
}

func (l *lstm) outputs() int { return 1 }

// warmup is half a second, as in NeuralAmpModelerCore: an LSTM comes to
// rest only slowly.
func (l *lstm) warmup() int { return Rate / 2 }

func (l *lstm) settle() {
	for _, c := range l.cells {
		copy(c.rest, c.xh[c.inputs:])
		copy(c.rest[c.hidden:], c.c)
	}
}

func (l *lstm) reset() {
	for _, c := range l.cells {
		copy(c.xh[c.inputs:], c.rest)
		copy(c.c, c.rest[c.hidden:])
	}
}
