package neural_amp_modeler

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// graph is a network of steps over lines in memory, as WaveNets, ConvNets
// and Linear filters are made.
type graph struct {
	m         memory
	input     *line
	condition *line // what conditions a WaveNet: the input, or what the condition network makes of it
	inner     net   // the condition network
	steps     []step
	out       *line
	planar    []float32 // what comes out of the condition network
}

// step works on tile i of the block: a product or something else.
type step struct {
	p *product
	f func(i int)
}

type arrayConfig struct {
	InputSize           int             `json:"input_size"`
	ConditionSize       int             `json:"condition_size"`
	Channels            int             `json:"channels"`
	Bottleneck          int             `json:"bottleneck"`
	KernelSize          int             `json:"kernel_size"`
	KernelSizes         []int           `json:"kernel_sizes"`
	Dilations           []int           `json:"dilations"`
	Activation          json.RawMessage `json:"activation"`
	GatingMode          json.RawMessage `json:"gating_mode"`
	Gated               bool            `json:"gated"`
	SecondaryActivation json.RawMessage `json:"secondary_activation"`
	Head                *struct {
		OutChannels int  `json:"out_channels"`
		KernelSize  int  `json:"kernel_size"`
		Bias        bool `json:"bias"`
		Dilation    int  `json:"head_dilation"`
	} `json:"head"`
	HeadSize  int  `json:"head_size"`
	HeadBias  bool `json:"head_bias"`
	GroupsIn  int  `json:"groups_input"`
	GroupsMix int  `json:"groups_input_mixin"`
	Residual  *struct {
		Active bool `json:"active"`
		Groups int  `json:"groups"`
	} `json:"layer1x1"`
	HeadMix *struct {
		Active      bool `json:"active"`
		OutChannels int  `json:"out_channels"`
		Groups      int  `json:"groups"`
	} `json:"head1x1"`
	Slim *struct {
		Method string `json:"method"`
		Args   struct {
			Channels []int `json:"allowed_channels"`
		} `json:"kwargs"`
	} `json:"slimmable"`

	ConvPre      json.RawMessage `json:"conv_pre_film"`
	ConvPost     json.RawMessage `json:"conv_post_film"`
	MixPre       json.RawMessage `json:"input_mixin_pre_film"`
	MixPost      json.RawMessage `json:"input_mixin_post_film"`
	ActPre       json.RawMessage `json:"activation_pre_film"`
	ActPost      json.RawMessage `json:"activation_post_film"`
	ResidualPost json.RawMessage `json:"layer1x1_post_film"`
	HeadMixPost  json.RawMessage `json:"head1x1_post_film"`
}

type film struct {
	active, shift bool
	groups        int
}

func parseFilm(raw json.RawMessage) (film, error) {
	var on bool
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &on) == nil {
		return film{}, nil
	}
	o := struct {
		Active *bool `json:"active"`
		Shift  *bool `json:"shift"`
		Groups int   `json:"groups"`
	}{}
	if err := json.Unmarshal(raw, &o); err != nil {
		return film{}, err
	}
	f := film{active: o.Active == nil || *o.Active, shift: o.Shift == nil || *o.Shift, groups: max(o.Groups, 1)}
	return f, nil
}

// list reads a value or a list of one value for each of n layers.
func list(raw json.RawMessage, n int) ([]json.RawMessage, error) {
	var l []json.RawMessage
	if len(raw) > 0 && raw[0] == '[' {
		if err := json.Unmarshal(raw, &l); err != nil {
			return nil, err
		}
		if len(l) != n {
			return nil, fmt.Errorf("%d values for %d layers", len(l), n)
		}
		return l, nil
	}
	for range n {
		l = append(l, raw)
	}
	return l, nil
}

const (
	none = iota
	gated
	blended
)

type layer struct {
	k, d           int
	act, secondary *activation
	mode           int
}

type array struct {
	arrayConfig
	layers                        []layer
	headOut, headK, headD         int
	headBias                      bool
	sum                           int // rows that the layers add up for the head
	residual, headMix             bool
	residualGroups, headMixGroups int
	films                         [8]film
	allowed                       []int // the channels that it may be slimmed to, ascending
	slim                          shape
}

// shape is what is left of an array when it is slimmed: the first of its
// input, channels, bottleneck, head and sum.
type shape struct{ in, c, b, head, sum int }

const (
	convPre = iota
	convPost
	mixPre
	mixPost
	actPre
	actPost
	residualPost
	headMixPost
)

func (a *array) parse() error {
	n := len(a.Dilations)
	if n == 0 || a.Channels < 1 || a.Channels > 4096 {
		return errors.New("a layer array without layers, or too large")
	}
	if s := a.Slim; s != nil && s.Method != "" {
		if s.Method != "slice_channels_uniform" {
			return fmt.Errorf("unknown way %q to make it slimmer", s.Method)
		}
		if a.allowed = s.Args.Channels; a.allowed == nil {
			for c := range a.Channels {
				a.allowed = append(a.allowed, c+1)
			}
		}
		if n := len(a.allowed); n == 0 || !slices.IsSorted(a.allowed) || a.allowed[0] < 1 || a.allowed[n-1] != a.Channels {
			return fmt.Errorf("slimmer channels %v of %d", a.allowed, a.Channels)
		}
	}
	if a.Bottleneck == 0 {
		a.Bottleneck = a.Channels
	}
	a.GroupsIn, a.GroupsMix = max(a.GroupsIn, 1), max(a.GroupsMix, 1)
	kernels := a.KernelSizes
	if kernels == nil {
		for range n {
			kernels = append(kernels, a.KernelSize)
		}
	}
	if len(kernels) != n {
		return fmt.Errorf("%d kernel sizes for %d layers", len(kernels), n)
	}
	acts, err := list(a.Activation, n)
	if err != nil {
		return err
	}
	modes := make([]json.RawMessage, n)
	if len(a.GatingMode) > 0 {
		if modes, err = list(a.GatingMode, n); err != nil {
			return err
		}
	} else if a.Gated {
		for i := range modes {
			modes[i] = json.RawMessage(`"gated"`)
		}
	}
	seconds := make([]json.RawMessage, n)
	if len(a.SecondaryActivation) > 0 && len(a.GatingMode) > 0 { // before there were modes, it was a sigmoid
		if seconds, err = list(a.SecondaryActivation, n); err != nil {
			return err
		}
	}
	for i := range n {
		l := layer{k: kernels[i], d: a.Dilations[i]}
		if l.k < 1 || l.d < 1 {
			return fmt.Errorf("a layer with kernel %d and dilation %d", l.k, l.d)
		}
		if l.act, err = parseActivation(acts[i]); err != nil {
			return err
		}
		mode := "none"
		if modes[i] != nil {
			if err := json.Unmarshal(modes[i], &mode); err != nil {
				return err
			}
		}
		switch mode {
		case "none":
		case "gated", "blended":
			l.mode = gated
			if mode == "blended" {
				l.mode = blended
			}
			second := seconds[i]
			if len(second) == 0 || string(second) == "null" {
				second = json.RawMessage(`"Sigmoid"`)
			}
			if l.secondary, err = parseActivation(second); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown gating mode %q", mode)
		}
		a.layers = append(a.layers, l)
	}
	if h := a.Head; h != nil {
		a.headOut, a.headK, a.headD, a.headBias = h.OutChannels, h.KernelSize, max(h.Dilation, 1), h.Bias
	} else {
		a.headOut, a.headK, a.headD, a.headBias = a.HeadSize, 1, 1, a.HeadBias
	}
	if a.headOut < 1 || a.headK < 1 {
		return errors.New("a layer array without a head")
	}
	a.residual, a.residualGroups = true, 1
	if r := a.Residual; r != nil {
		a.residual, a.residualGroups = r.Active, max(r.Groups, 1)
	}
	a.sum = a.Bottleneck
	if h := a.HeadMix; h != nil && h.Active {
		a.headMix, a.headMixGroups, a.sum = true, max(h.Groups, 1), h.OutChannels
	}
	for i, raw := range []json.RawMessage{a.ConvPre, a.ConvPost, a.MixPre, a.MixPost, a.ActPre, a.ActPost, a.ResidualPost, a.HeadMixPost} {
		if a.films[i], err = parseFilm(raw); err != nil {
			return err
		}
	}
	if a.films[residualPost].active && !a.residual {
		return errors.New("a FiLM after a layer1x1 that is off")
	}
	return nil
}

// waveNet makes the WaveNet of NeuralAmpModelerCore, which A1 and A2 models
// are: layer arrays of dilated convolutions, with the gating, FiLM, grouped and
// 1x1 options of its files from 0.6 on. A layer without the options takes three
// calls of the kernels. One that is slimmable comes in every size it can have,
// which are the first channels of the full one.
// https://github.com/sdatkinson/NeuralAmpModelerCore/tree/main/NAM/wavenet
func (l *loader) waveNet(config json.RawMessage, w []float32) ([]part, error) {
	c := waveNetConfig{In: 1}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if len(c.Layers) == 0 || c.In < 1 {
		return nil, errors.New("a WaveNet without layers or inputs")
	}
	if len(w) == 0 {
		return nil, errors.New("a WaveNet without weights")
	}
	ends := map[float64]bool{1: true}
	fixed := false // it has no first channels that would play alone
	for i, a := range c.Layers {
		if err := a.parse(); err != nil {
			return nil, fmt.Errorf("layer array %d: %w", i, err)
		}
		if i == 0 && a.InputSize != c.In {
			return nil, errors.New("the first layer array does not take the input")
		}
		if b := i - 1; b >= 0 && (a.InputSize != c.Layers[b].Channels || a.Channels != c.Layers[b].headOut || a.sum != a.Channels) {
			return nil, fmt.Errorf("layer array %d does not fit the one before", i)
		}
		fixed = fixed || a.GroupsIn*a.GroupsMix*a.residualGroups*max(a.headMixGroups, 1) > 1 || i > 0 && a.headMix
		for j := range a.allowed {
			ends[float64(j+1)/float64(len(a.allowed))] = true
		}
	}
	if fixed {
		ends = map[float64]bool{1: true}
	}
	var parts []part
	from := 0.0
	for _, end := range slices.Sorted(maps.Keys(ends)) {
		for i, a := range c.Layers {
			a.slim = shape{a.InputSize, a.Channels, a.Bottleneck, a.headOut, a.sum}
			if n := len(a.allowed); n > 0 {
				a.slim.c = a.allowed[int((from+end)/2*float64(n))]
			}
			if a.slim.b = max(1, a.Bottleneck*a.slim.c/a.Channels); !a.residual {
				a.slim.b = a.slim.c
			}
			if !a.headMix {
				a.slim.sum = a.slim.b
			}
			if i > 0 {
				a.slim.in, c.Layers[i-1].slim.head = c.Layers[i-1].slim.c, a.slim.c
			}
		}
		n, err := l.newWaveNet(&c, w)
		if err != nil {
			return nil, err
		}
		parts = append(parts, part{net: n, most: end})
		from = end
	}
	return parts, nil
}

type waveNetConfig struct {
	Layers    []*array        `json:"layers"`
	Head      *postHead       `json:"head"`
	In        int             `json:"in_channels"`
	Condition json.RawMessage `json:"condition_dsp"`
}

func (l *loader) newWaveNet(c *waveNetConfig, w []float32) (*graph, error) {
	n := &graph{}
	m := &n.m
	n.input = m.line(c.In, 0)
	n.condition = n.input
	if len(c.Condition) > 0 && string(c.Condition) != "null" {
		inner, err := l.whole(c.Condition)
		if err != nil {
			return nil, fmt.Errorf("its condition network: %w", err)
		}
		if inner.inputs() != c.In {
			return nil, errors.New("its condition network does not take its input")
		}
		n.inner = inner
		n.condition = m.line(inner.outputs(), 0)
		n.planar = make([]float32, inner.outputs()*MaxFrames)
	}
	r := &weights{w: w[:len(w)-1]}
	scale := w[len(w)-1]
	last := c.Layers[len(c.Layers)-1]
	sums := make([]*line, len(c.Layers))
	for i, a := range c.Layers {
		if a.ConditionSize != n.condition.rows {
			return nil, fmt.Errorf("layer array %d takes %d conditions, not %d", i, a.ConditionSize, n.condition.rows)
		}
		sums[i] = m.line(a.slim.sum, a.headD*(a.headK-1))
	}
	outs := last.headOut
	post := c.Head
	var postLines []*line
	var postAct *activation
	if post != nil {
		if len(post.KernelSizes) == 0 || post.Channels < 1 || post.OutChannels < 1 {
			return nil, errors.New("a head without kernels or channels")
		}
		var err error
		if postAct, err = parseActivation(post.Activation); err != nil {
			return nil, err
		}
		rows := last.headOut
		for _, k := range post.KernelSizes {
			if k < 1 {
				return nil, errors.New("a head kernel under 1")
			}
			postLines = append(postLines, m.line(rows, k-1))
			rows = post.Channels
		}
		outs = post.OutChannels
	}
	n.out = m.line(outs, 0)

	from := n.input
	var conv *product
	for i, a := range c.Layers {
		next := n.out
		switch {
		case i+1 < len(c.Layers):
			next = sums[i+1]
		case post != nil:
			next = postLines[0]
		}
		var err error
		if from, err = n.build(a, from, sums[i], i == 0, next, r, scale, a == last, &conv); err != nil {
			return nil, fmt.Errorf("layer array %d: %w", i, err)
		}
	}
	if post == nil {
		m.ready()
		return n, r.check()
	}
	for i, k := range post.KernelSizes {
		in := postLines[i]
		rows, y := post.Channels, n.out
		if i+1 < len(postLines) {
			y = postLines[i+1]
		} else {
			rows = post.OutChannels
		}
		conv, err := r.conv(rows, in.rows, k, 1)
		if err != nil {
			return nil, err
		}
		p := m.product(product{y: y, rows: rows, from: in, n: in.rows}, taps(k, 1), conv, nil, r.bias(rows, true))
		n.step(func(i int) { postAct.apply(in.frames(m, i), in.step) })
		n.multiply(p)
	}
	m.ready()
	return n, r.check()
}

// postHead is the head after the layer arrays that some 0.6 and later
// files have.
type postHead struct {
	Channels    int             `json:"channels"`
	OutChannels int             `json:"out_channels"`
	KernelSizes []int           `json:"kernel_sizes"`
	Activation  json.RawMessage `json:"activation"`
}

func scale(w func(o, i, t int) float32, by float32) func(o, i, t int) float32 {
	return func(o, i, t int) float32 { return w(o, i, t) * by }
}

func scaled(b func(int) float32, scale float32) func(int) float32 {
	if b == nil {
		return nil
	}
	return func(i int) float32 { return scale * b(i) }
}

func (n *graph) step(f func(i int)) { n.steps = append(n.steps, step{f: f}) }

func (n *graph) multiply(p *product) { n.steps = append(n.steps, step{p: p}) }

// build adds the steps of a layer array, which takes its input from a line,
// adds up its layers in sum, and writes its head to next. It returns the line
// of its output.
func (n *graph) build(a *array, from, sum *line, first bool, next *line, r *weights, headScale float32, last bool, before **product) (*line, error) {
	m := &n.m
	c, cond, slim := a.Channels, n.condition, a.slim
	xs := make([]*line, len(a.layers)+1)
	ins := make([]*line, len(a.layers))
	for i, l := range a.layers {
		back := l.d * (l.k - 1)
		if a.films[convPre].active {
			xs[i], ins[i] = m.line(slim.c, 0), m.line(slim.c, back)
		} else {
			xs[i] = m.line(slim.c, back)
			ins[i] = xs[i]
		}
	}
	if !last { // the layers of the last array go to the head alone
		xs[len(a.layers)] = m.line(slim.c, 0)
	}
	type key struct {
		name string
		rows int
	}
	scratch := map[key]*line{}
	temp := func(name string, rows int) *line {
		k := key{name, rows}
		if scratch[k] == nil {
			scratch[k] = m.line(rows, 0)
		}
		return scratch[k]
	}
	// film applies a FiLM of the condition to dim rows of x, of full before they
	// were slimmed, into y.
	film := func(f film, full, dim int, x, y *line) (func(i int), error) {
		rows, shift := full, dim
		if f.shift {
			rows, shift = 2*full, 2*dim
		}
		w, err := r.conv(rows, cond.rows, 1, f.groups)
		if err != nil {
			return nil, err
		}
		s := temp("film", shift)
		p := m.product(product{y: s, rows: shift, from: cond, n: cond.rows}, taps(1, 1), w, nil, r.bias(rows, true))
		return func(i int) {
			p.run(m, i)
			in, out, by := x.frames(m, i), y.frames(m, i), s.frames(m, i)
			for t := range tile {
				in, out, by := in[t*x.step:][:dim], out[t*y.step:][:dim], by[t*s.step:][:shift]
				for j := range out {
					out[j] = in[j] * by[j]
					if f.shift {
						out[j] += by[dim+j]
					}
				}
			}
		}, nil
	}

	re, err := r.conv(c, a.InputSize, 1, 1)
	if err != nil {
		return nil, err
	}
	p := m.product(product{y: xs[0], rows: slim.c, from: from, n: slim.in}, taps(1, 1), re, nil, nil)
	n.multiply(p)
	if first {
		n.step(func(i int) { clear(sum.frames(m, i)) })
	}
	for i, l := range a.layers {
		conv, err := n.layer(a, l, xs[i], ins[i], xs[i+1], sum, temp, film, r)
		if err != nil {
			return nil, fmt.Errorf("layer %d: %w", i, err)
		}
		if *before != nil {
			(*before).follow(conv)
		}
		*before = conv
	}
	hw, err := r.conv(a.headOut, a.sum, a.headK, 1)
	if err != nil {
		return nil, err
	}
	s := float32(1)
	if last {
		s = headScale
	}
	h := m.product(product{y: next, rows: slim.head, from: sum, n: slim.sum}, taps(a.headK, a.headD), scale(hw, s), nil, scaled(r.bias(a.headOut, a.headBias), s))
	n.multiply(h)
	return xs[len(a.layers)], nil
}

// layer adds the steps of a layer, and returns its convolution.
func (n *graph) layer(a *array, l layer, x, in, out, sum *line, temp func(string, int) *line,
	film func(film, int, int, *line, *line) (func(int), error), r *weights) (*product, error) {
	m := &n.m
	cond, slim := n.condition, a.slim
	c, b := a.Channels, a.Bottleneck
	both, slimBoth := b, slim.b // with the gates
	if l.mode != none {
		both, slimBoth = 2*b, 2*slim.b
	}
	conv, err := r.conv(both, c, l.k, a.GroupsIn)
	if err != nil {
		return nil, err
	}
	bias := r.bias(both, true)
	mix, err := r.conv(both, cond.rows, 1, a.GroupsMix)
	if err != nil {
		return nil, err
	}
	var res, headMix func(o, i, t int) float32
	var resBias, headMixBias func(int) float32
	if a.residual {
		if res, err = r.conv(c, b, 1, a.residualGroups); err != nil {
			return nil, err
		}
		resBias = r.bias(c, true)
	}
	if a.headMix {
		if headMix, err = r.conv(a.sum, b, 1, a.headMixGroups); err != nil {
			return nil, err
		}
		headMixBias = r.bias(a.sum, true)
	}
	y := temp("y", slimBoth) // of the convolution
	z, gate := y, y          // of the activations
	if l.mode != none {
		z, gate = temp("z", slim.b), temp("gate", slim.b)
	}
	// The FiLMs take their weights last, in this order.
	films := [8]func(int){}
	for i, f := range a.films {
		if !f.active || i == headMixPost && !a.headMix {
			continue
		}
		full := [8]int{c, both, cond.rows, both, both, b, c, a.sum}[i]
		dim := [8]int{slim.c, slimBoth, cond.rows, slimBoth, slimBoth, slim.b, slim.c, slim.sum}[i]
		from, to := y, y
		switch i {
		case convPre:
			from, to = x, in
		case mixPre:
			from, to = cond, temp("condition", cond.rows)
		case mixPost:
			from = temp("mix", slimBoth)
			to = from
		case actPost:
			from, to = z, z
		case residualPost:
			from = temp("residual", slim.c)
			to = from
		case headMixPost:
			from = temp("head", slim.sum)
			to = from
		}
		if films[i], err = film(f, full, dim, from, to); err != nil {
			return nil, err
		}
	}
	step := func(f func(int)) {
		if f != nil {
			n.step(f)
		}
	}
	multiply := func(p product, taps []int, w, with func(r, i, t int) float32, b func(int) float32) *product {
		q := m.product(p, taps, w, with, b)
		n.multiply(q)
		return q
	}
	add := func(to, from *line) {
		n.step(func(i int) {
			y, x := to.frames(m, i), from.frames(m, i)
			for t := range tile {
				for j, v := range x[t*from.step:][:from.rows] {
					y[t*to.step+j] += v
				}
			}
		})
	}

	step(films[convPre])
	first := product{y: y, rows: slimBoth, from: in, n: slim.c}
	if films[convPost] == nil && films[mixPre] == nil && films[mixPost] == nil {
		first.with = cond
	}
	ok, tanh, slope := l.act.kernel()
	plain := ok && l.mode == none && films[actPost] == nil && !a.headMix && sum.step == z.step
	if plain && !tanh && first.with != nil && films[actPre] == nil && films[residualPost] == nil && a.residual &&
		(slim.b+3)/4 == (slim.c+3)/4 && slim.b <= 8 {
		first.y, first.c, first.sum, first.slope = out, x, sum, slope
		q := multiply(first, taps(l.k, l.d), conv, mix, bias)
		m.pack(slim.c, false, []run{{n: int32(slim.b)}}, res, resBias)
		return q, nil
	}
	q := multiply(first, taps(l.k, l.d), conv, mix, bias)
	if first.with == nil {
		step(films[convPost])
		from := cond
		if films[mixPre] != nil {
			step(films[mixPre])
			from = temp("condition", cond.rows)
		}
		mixed := temp("mix", slimBoth)
		multiply(product{y: mixed, rows: slimBoth, from: from, n: cond.rows}, taps(1, 1), mix, nil, nil)
		step(films[mixPost])
		add(y, mixed)
	}
	step(films[actPre])
	if plain {
		k := newConstants(slope)
		n.step(func(i int) { activate(&m.f[z.tile(i)], &m.f[sum.tile(i)], tile*z.step, k, tanh) })
	} else {
		n.step(func(i int) {
			v := z.frames(m, i)
			if l.mode == none {
				l.act.apply(v, z.step)
				return
			}
			both, g := y.frames(m, i), gate.frames(m, i)
			for t := range tile {
				copy(v[t*z.step:][:slim.b], both[t*y.step:])
				copy(g[t*z.step:][:slim.b], both[t*y.step+slim.b:])
			}
			l.act.apply(v, z.step)
			l.secondary.apply(g, z.step)
			for j := range v {
				if v[j] *= g[j]; l.mode == blended {
					v[j] += (1 - g[j]) * both[j/z.step*y.step+j%z.step]
				}
			}
		})
		step(films[actPost])
	}
	pass := func(i int) {
		y, x := out.frames(m, i), x.frames(m, i)
		for t := range tile {
			copy(y[t*out.step:][:slim.c], x[t*len(x)/tile:])
		}
	}
	switch {
	case out == nil:
	case !a.residual:
		n.step(pass)
	case films[residualPost] != nil:
		mixed := temp("residual", slim.c)
		multiply(product{y: mixed, rows: slim.c, from: z, n: slim.b}, taps(1, 1), res, nil, resBias)
		step(films[residualPost])
		n.step(pass)
		add(out, mixed)
	default:
		multiply(product{y: out, c: x, rows: slim.c, from: z, n: slim.b}, taps(1, 1), res, nil, resBias)
	}
	switch {
	case plain:
	case a.headMix:
		mixed := temp("head", slim.sum)
		multiply(product{y: mixed, rows: slim.sum, from: z, n: slim.b}, taps(1, 1), headMix, nil, headMixBias)
		step(films[headMixPost])
		add(sum, mixed)
	default:
		add(sum, z)
	}
	return q, nil
}

func (n *graph) run(x []float32, xs int, y []float32, ys, frames int) {
	m := &n.m
	n.input.weave(m, x, xs, frames)
	if n.inner != nil {
		n.inner.run(x, xs, n.planar, MaxFrames, frames)
		n.condition.weave(m, n.planar, MaxFrames, frames)
	}
	tiles := (frames + tile - 1) / tile
	for _, p := range m.products {
		if p.from.back > 0 {
			p.locate(tiles)
		}
	}
	for i := range n.steps {
		s := &n.steps[i]
		for i := range tiles {
			if s.p != nil {
				s.p.run(m, i)
			} else {
				s.f(i)
			}
		}
	}
	out := m.f[n.out.tile(0):]
	for r := range n.out.rows {
		for t := range frames {
			y[r*ys+t] = out[t*n.out.step+r]
		}
	}
	m.advance(frames)
}

func (n *graph) memory() [][]float32 {
	all := [][]float32{n.m.f, n.m.w}
	if n.inner != nil {
		all = append(all, n.inner.memory()...)
	}
	return all
}

func (n *graph) follow(from net) bool {
	other, _ := from.(*graph)
	if other != nil {
		copy(n.m.f, other.m.f)
		for i, l := range other.m.lines {
			n.m.lines[i].pos = l.pos
		}
	}
	if n.inner == nil {
		return true
	}
	if other == nil {
		return n.inner.follow(nil)
	}
	return n.inner.follow(other.inner)
}

func (n *graph) inputs() int  { return n.input.rows }
func (n *graph) outputs() int { return n.out.rows }

// settle runs each step once: when what it reads has always been the same, so
// is what it writes.
func (n *graph) settle(x []float32) []float32 {
	m := &n.m
	set := func(l *line, to []float32) {
		for t := range tile {
			copy(m.f[l.at+t*l.step:][:l.rows], to)
		}
	}
	set(n.input, x)
	if n.inner != nil {
		set(n.condition, n.inner.settle(x))
	}
	m.still()
	for _, s := range n.steps {
		if s.p != nil {
			s.p.run(m, 0)
		} else {
			s.f(0)
		}
		m.still()
	}
	return slices.Clone(m.f[n.out.at:][:n.out.rows])
}

func (n *graph) reset() {
	n.m.reset()
	if n.inner != nil {
		n.inner.reset()
	}
}
