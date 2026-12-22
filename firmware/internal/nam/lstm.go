package nam

import (
	"encoding/json"
	"errors"
	"slices"
)

// lstm is the LSTM of NeuralAmpModelerCore, with the fast tanh and sigmoid
// of its plugin.
// https://github.com/sdatkinson/NeuralAmpModelerCore/blob/main/NAM/lstm.cpp
type lstm struct {
	in, out int
	layers  []*layerLSTM
	head    []float32 // for each output, a weight for each cell, then a bias
}

// layerLSTM is a layer of cells, their number rounded up to a multiple of 4.
type layerLSTM struct {
	inputs, hidden, cells int
	w, y                  []float32
	x                     []float32 // 1 for the biases, the input, and what the cells put out
	c                     []float32
	restX, restC          []float32
}

func newLSTM(config json.RawMessage, w []float32) (*lstm, error) {
	c := struct {
		InputSize  int `json:"input_size"`
		HiddenSize int `json:"hidden_size"`
		NumLayers  int `json:"num_layers"`
		In         int `json:"in_channels"`
		Out        int `json:"out_channels"`
	}{In: 1, Out: 1}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if c.HiddenSize < 1 || c.HiddenSize > 4096 || c.NumLayers < 1 || c.InputSize != c.In || c.In < 1 || c.Out < 1 {
		return nil, errors.New("an LSTM without cells or inputs, or too large")
	}
	r := &weights{w: w}
	l := &lstm{in: c.In, out: c.Out}
	h, inputs := c.HiddenSize, c.In
	for range c.NumLayers {
		x := &layerLSTM{inputs: inputs, hidden: h, cells: (h + 3) &^ 3}
		x.y, x.c, x.x = make([]float32, 4*x.cells), make([]float32, x.cells), make([]float32, 1+inputs+x.cells)
		columns := 1 + inputs + h
		x.w = make([]float32, 4*x.cells*columns)
		put := func(g, column int, v float32) {
			if g/h != 2 { // a sigmoid
				v *= 0.5
			}
			row := g/h*x.cells + g%h
			x.w[(row/16*columns+column)*16+row%16] = v
		}
		raw, bias := r.take(4*h*(inputs+h)), r.take(4*h)
		for g := range 4 * h {
			put(g, 0, bias[g])
			for i := range inputs + h {
				put(g, 1+i, raw[g*(inputs+h)+i])
			}
		}
		x.x[0] = 1
		copy(x.x[1+inputs:], r.take(h))
		copy(x.c, r.take(h))
		l.layers = append(l.layers, x)
		inputs = h
	}
	heads := r.take(c.Out * h)
	biases := r.take(c.Out)
	for o := range c.Out {
		l.head = append(append(l.head, heads[o*h:(o+1)*h]...), biases[o])
	}
	return l, r.check()
}

func (l *lstm) run(x []float32, xs int, y []float32, ys, n int) {
	for t := range n {
		first := l.layers[0]
		for i := range l.in {
			v := x[i*xs+t]
			if v-v != 0 {
				v = 0 // it would never forget it
			}
			first.x[1+i] = v
		}
		for i, c := range l.layers {
			if i > 0 {
				before := l.layers[i-1]
				copy(c.x[1:1+c.inputs], before.x[1+before.inputs:])
			}
			gates(&c.y[0], &c.w[0], &c.x[0], len(c.y), 1+c.inputs+c.hidden)
			cells(&c.y[0], &c.c[0], &c.x[1+c.inputs], c.cells, tanhConstants)
		}
		last := l.layers[len(l.layers)-1]
		h := last.x[1+last.inputs:][:last.hidden]
		for o := range l.out {
			w := l.head[o*(len(h)+1):][:len(h)+1]
			sum := w[len(h)]
			for i, v := range h {
				sum += w[i] * v
			}
			y[o*ys+t] = sum
		}
	}
}

func (l *lstm) inputs() int  { return l.in }
func (l *lstm) outputs() int { return l.out }

// settle takes up to half a second, as in NeuralAmpModelerCore: an LSTM comes
// to rest only slowly.
func (l *lstm) settle(x []float32) []float32 {
	return hold(l, x, Rate/2, func() bool {
		still := true
		for _, c := range l.layers {
			still = still && slices.Equal(c.c, c.restC) && slices.Equal(c.x, c.restX)
			c.restX, c.restC = append(c.restX[:0], c.x...), append(c.restC[:0], c.c...)
		}
		return still
	})
}

func (l *lstm) reset() {
	for _, c := range l.layers {
		copy(c.x, c.restX)
		copy(c.c, c.restC)
	}
}
