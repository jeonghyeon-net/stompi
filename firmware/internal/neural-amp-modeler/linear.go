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
	x       [MaxFrames]float32
	y       []float32
}

// newLinear reads its response at a step, for another rate than its own.
func newLinear(config json.RawMessage, w []float32, step float64) (*linear, error) {
	c := struct {
		Field int  `json:"receptive_field"`
		Bias  bool `json:"bias"`
		In    int  `json:"in_channels"`
		Out   int  `json:"out_channels"`
	}{In: 1, Out: 1}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if c.Field < 1 || c.In < 1 || c.Out < 1 || max(c.In, c.Out) > 64 || c.In != c.Out && c.In != 1 && c.Out != 1 {
		return nil, errors.New("a Linear model without a response")
	}
	r := &weights{w: w}
	l := &linear{in: c.In, out: c.Out, bias: make([]float32, c.Out), y: make([]float32, c.Out*MaxFrames)}
	responses := max(c.In, c.Out)
	if c.In == c.Out {
		responses = 1
	}
	var response *signal.Response
	for range responses {
		h := r.take(c.Field)
		if step != 1 {
			h = signal.Resample(h, step)
			for i := range h {
				h[i] *= float32(step)
			}
		}
		l.taps = max(len(h), 1)
		response = signal.NewPlan(0, len(h)).Prepare(h)
		l.paths = append(l.paths, signal.NewConvolver(response))
	}
	for len(l.paths) < max(c.In, c.Out) {
		l.paths = append(l.paths, signal.NewConvolver(response))
	}
	if c.Bias {
		if c.In == c.Out {
			v := r.take(1)[0]
			for i := range l.bias {
				l.bias[i] = v
			}
		} else {
			copy(l.bias, r.take(c.Out))
		}
	}
	return l, r.check()
}

func (l *linear) run(x []float32, xs int, y []float32, ys, n int) {
	for i := range l.out {
		out := l.y[i*MaxFrames:][:n]
		for t := range out {
			out[t] = l.bias[i]
		}
	}
	for i, p := range l.paths {
		in, out := l.x[:n], l.y[min(i, l.out-1)*MaxFrames:][:n]
		copy(in, x[min(i, l.in-1)*xs:])
		p.Process(in)
		for t, v := range in {
			out[t] += v
		}
	}
	for i := range l.out {
		copy(y[i*ys:i*ys+n], l.y[i*MaxFrames:])
	}
}

func (l *linear) memory() [][]float32 { return nil }
func (l *linear) follow(net) bool     { return false }

func (l *linear) inputs() int  { return l.in }
func (l *linear) outputs() int { return l.out }

func (l *linear) settle(x []float32) []float32 {
	return hold(l, x, l.taps, nil)
}

// reset leaves the past, which the response forgets in its time.
func (l *linear) reset() {}

// hold plays x to a network for frames, or until done says it is, and returns
// what comes last.
func hold(n net, x []float32, frames int, done func() bool) []float32 {
	const block = 16
	in, out := make([]float32, len(x)*block), make([]float32, n.outputs()*block)
	for i := range in {
		in[i] = x[i/block]
	}
	for t := 0; t < frames; t += block {
		n.run(in, block, out, block, block)
		if done != nil && done() {
			break
		}
	}
	last := make([]float32, n.outputs())
	for i := range last {
		last[i] = out[i*block+block-1]
	}
	return last
}

// sequence is networks after one another.
type sequence struct {
	nets []net
	x, y []float32
}

func (l *loader) sequence(config json.RawMessage) (net, error) {
	var c struct {
		Models []json.RawMessage `json:"models"`
	}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if len(c.Models) == 0 {
		return nil, errors.New("a sequence without models")
	}
	s, widest := &sequence{}, 0
	for i, data := range c.Models {
		n, err := l.whole(data)
		if err != nil {
			return nil, fmt.Errorf("model %d: %w", i, err)
		}
		if i > 0 && n.inputs() != s.nets[i-1].outputs() {
			return nil, fmt.Errorf("model %d does not fit the one before", i)
		}
		s.nets = append(s.nets, n)
		widest = max(widest, n.outputs())
	}
	s.x, s.y = make([]float32, widest*MaxFrames), make([]float32, widest*MaxFrames)
	return s, nil
}

func (s *sequence) run(x []float32, xs int, y []float32, ys, n int) {
	for i, m := range s.nets {
		if i == len(s.nets)-1 {
			m.run(x, xs, y, ys, n)
			return
		}
		m.run(x, xs, s.y, MaxFrames, n)
		s.x, s.y = s.y, s.x
		x, xs = s.x, MaxFrames
	}
}

func (s *sequence) memory() (all [][]float32) {
	for _, n := range s.nets {
		all = append(all, n.memory()...)
	}
	return all
}

func (s *sequence) follow(from net) bool {
	other, _ := from.(*sequence)
	all := true
	for i, n := range s.nets {
		if other == nil {
			all = n.follow(nil) && all
		} else {
			n.follow(other.nets[i])
		}
	}
	return all
}

func (s *sequence) inputs() int  { return s.nets[0].inputs() }
func (s *sequence) outputs() int { return s.nets[len(s.nets)-1].outputs() }

func (s *sequence) settle(x []float32) []float32 {
	for _, n := range s.nets {
		x = n.settle(x)
	}
	return x
}

func (s *sequence) reset() {
	for _, n := range s.nets {
		n.reset()
	}
}
