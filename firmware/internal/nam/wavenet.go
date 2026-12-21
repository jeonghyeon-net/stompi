package nam

import (
	"encoding/json"
	"errors"
	"fmt"
)

// graph is a network of steps over lines in memory, as WaveNets, ConvNets
// and Linear filters are made.
type graph struct {
	m         memory
	input     *line
	condition *line // what conditions a WaveNet: the input, or what the condition network makes of it
	inner     net   // the condition network
	steps     []func(tiles int)
	out       place
	outs      int
	warm      int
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
	Slim json.RawMessage `json:"slimmable"`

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
}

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
	if n == 0 || a.Channels < 1 {
		return errors.New("a layer array without layers")
	}
	if len(a.Slim) > 0 && string(a.Slim) != "null" {
		return errors.New("slimmable WaveNets are not supported")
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
	if len(a.SecondaryActivation) > 0 {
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

func (a *array) field() int {
	f := a.headD * (a.headK - 1)
	for _, l := range a.layers {
		f += l.d * (l.k - 1)
	}
	return f
}

// newWaveNet makes the WaveNet of NeuralAmpModelerCore, which A1 and A2
// models are: layer arrays of dilated convolutions, with the gating, FiLM,
// grouped and 1x1 options of its files from 0.6 on. A layer without the
// options takes three calls of the kernels.
// https://github.com/sdatkinson/NeuralAmpModelerCore/blob/main/NAM/wavenet/model.cpp
func newWaveNet(config json.RawMessage, w []float32) (*graph, error) {
	var c struct {
		Layers    []*array        `json:"layers"`
		Head      json.RawMessage `json:"head"`
		Channels  *int            `json:"in_channels"`
		Condition json.RawMessage `json:"condition_dsp"`
	}
	if err := json.Unmarshal(config, &c); err != nil {
		return nil, err
	}
	if len(c.Layers) == 0 {
		return nil, errors.New("a WaveNet without layers")
	}
	if c.Channels != nil && *c.Channels != 1 {
		return nil, errors.New("only models of one input channel are supported")
	}
	if len(w) == 0 {
		return nil, errors.New("a WaveNet without weights")
	}
	n := &graph{}
	m := &n.m
	n.input = m.line(1, 0)
	n.condition = n.input
	if len(c.Condition) > 0 && string(c.Condition) != "null" {
		inner, _, err := parseFile(c.Condition)
		if err != nil {
			return nil, fmt.Errorf("its condition network: %w", err)
		}
		n.inner = inner
		n.condition = m.line(inner.outputs(), 0)
	}
	for i, a := range c.Layers {
		if err := a.parse(); err != nil {
			return nil, fmt.Errorf("layer array %d: %w", i, err)
		}
		if a.ConditionSize != n.condition.rows {
			return nil, fmt.Errorf("layer array %d takes %d conditions, not %d", i, a.ConditionSize, n.condition.rows)
		}
		if i == 0 && a.InputSize != 1 {
			return nil, errors.New("the first layer array takes more than the input")
		}
		if i > 0 && (a.InputSize != c.Layers[i-1].Channels || a.Channels != c.Layers[i-1].headOut) {
			return nil, fmt.Errorf("layer array %d does not fit the one before", i)
		}
	}
	var post *postHead
	if len(c.Head) > 0 && string(c.Head) != "null" {
		if err := json.Unmarshal(c.Head, &post); err != nil {
			return nil, err
		}
		if len(post.KernelSizes) == 0 {
			return nil, errors.New("a head without kernels")
		}
	}

	r := &weights{w: w[:len(w)-1]}
	scale := w[len(w)-1]
	last := c.Layers[len(c.Layers)-1]
	sums := make([]*line, len(c.Layers))
	for i, a := range c.Layers {
		sums[i] = m.line(a.sum, a.headD*(a.headK-1))
		n.warm += a.field()
	}
	n.outs = last.headOut
	var postLines []*line
	var postAct *activation
	if post != nil {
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
			n.warm += k - 1
		}
		n.outs = post.OutChannels
	}
	n.out = scratchPlace(m.scratch(n.outs))
	if n.inner != nil {
		n.warm += n.inner.warmup()
	} else {
		n.warm++
	}

	var from *line
	for i, a := range c.Layers {
		next := n.out
		switch {
		case i+1 < len(c.Layers):
			next = sums[i+1].place()
		case post != nil:
			next = postLines[0].place()
		}
		if i == 0 {
			from = n.input
		}
		var err error
		if from, err = n.build(a, from, sums[i], i == 0, next, r, scale, a == last); err != nil {
			return nil, fmt.Errorf("layer array %d: %w", i, err)
		}
	}
	if post == nil {
		return n, r.check()
	}
	for i, k := range post.KernelSizes {
		in := postLines[i]
		rows, y := post.Channels, n.out
		if i+1 < len(postLines) {
			y = postLines[i+1].place()
		} else {
			rows = post.OutChannels
		}
		conv, err := r.conv(rows, in.rows, k, 1)
		if err != nil {
			return nil, err
		}
		p := newProduct(y, rows, taps(in, k, 1), true, flat(conv, k, 1), r.bias(rows, true))
		n.steps = append(n.steps, func(tiles int) {
			for row := range in.rows {
				postAct.apply(in.place().row(m, row, tiles*tile), row)
			}
			p.run(m, tiles)
		})
	}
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

// taps are the sources of a dilated convolution over a line: input i at tap
// t is source i*k+t, the oldest tap first.
func taps(in *line, k, d int) []int {
	var src []int
	for i := range in.rows {
		for t := range k {
			src = append(src, in.place().source(i, (k-1-t)*d))
		}
	}
	return src
}

// flat gives the weights of a convolution by source, as taps lists them,
// times scale.
func flat(w func(o, i, t int) float32, k int, scale float32) func(o, j int) float32 {
	return func(o, j int) float32 { return scale * w(o, j/k, j%k) }
}

func scaled(b func(int) float32, scale float32) func(int) float32 {
	if b == nil {
		return nil
	}
	return func(i int) float32 { return scale * b(i) }
}

func (n *graph) step(s func(tiles int)) { n.steps = append(n.steps, s) }

// build adds the steps of a layer array, which takes its input from a line,
// adds up its layers in sum, and writes its head to next. It returns the line
// of its output.
func (n *graph) build(a *array, from, sum *line, first bool, next place, r *weights, scale float32, last bool) (*line, error) {
	m := &n.m
	c, b, cond := a.Channels, a.Bottleneck, n.condition
	xs := make([]*line, len(a.layers)+1)
	ins := make([]*line, len(a.layers))
	for i, l := range a.layers {
		back := l.d * (l.k - 1)
		if a.films[convPre].active {
			xs[i], ins[i] = m.line(c, 0), m.line(c, back)
		} else {
			xs[i] = m.line(c, back)
			ins[i] = xs[i]
		}
	}
	xs[len(a.layers)] = m.line(c, 0)
	scratch := map[string]place{}
	temp := func(name string, rows int) place {
		if p, ok := scratch[name]; ok {
			return p
		}
		scratch[name] = scratchPlace(m.scratch(rows))
		return scratch[name]
	}
	wide := max(c, 2*b, cond.rows, a.sum)
	z := temp("z", 2*b)
	var conditions []int
	for i := range cond.rows {
		conditions = append(conditions, cond.place().source(i, 0))
	}
	// film applies a FiLM of the condition to rows of x, into y.
	film := func(f film, dim int, x, y place) (func(tiles int), error) {
		rows := dim
		if f.shift {
			rows *= 2
		}
		w, err := r.conv(rows, cond.rows, 1, f.groups)
		if err != nil {
			return nil, err
		}
		ss := temp("film", 2*wide)
		p := newProduct(ss, rows, conditions, true, flat(w, 1, 1), r.bias(rows, true))
		return func(tiles int) {
			p.run(m, tiles)
			frames := tiles * tile
			for i := range dim {
				in, out, s := x.row(m, i, frames), y.row(m, i, frames), ss.row(m, i, frames)
				if f.shift {
					shift := ss.row(m, dim+i, frames)
					for t := range out {
						out[t] = in[t]*s[t] + shift[t]
					}
				} else {
					for t := range out {
						out[t] = in[t] * s[t]
					}
				}
			}
		}, nil
	}

	re, err := r.conv(c, from.rows, 1, 1)
	if err != nil {
		return nil, err
	}
	p := newProduct(xs[0].place(), c, taps(from, 1, 1), true, flat(re, 1, 1), nil)
	n.step(func(tiles int) { p.run(m, tiles) })
	if first {
		n.step(func(tiles int) {
			for i := range sum.rows {
				clear(sum.place().row(m, i, tiles*tile))
			}
		})
	}
	for i, l := range a.layers {
		if err := n.layer(a, l, xs[i], ins[i], xs[i+1], sum, z, temp, film, conditions, r); err != nil {
			return nil, fmt.Errorf("layer %d: %w", i, err)
		}
	}
	hw, err := r.conv(a.headOut, a.sum, a.headK, 1)
	if err != nil {
		return nil, err
	}
	s := float32(1)
	if last {
		s = scale
	}
	h := newProduct(next, a.headOut, taps(sum, a.headK, a.headD), true, flat(hw, a.headK, s), scaled(r.bias(a.headOut, a.headBias), s))
	n.step(func(tiles int) { h.run(m, tiles) })
	return xs[len(a.layers)], nil
}

func (n *graph) layer(a *array, l layer, x, in, out, sum *line, z place, temp func(string, int) place,
	film func(film, int, place, place) (func(int), error), conditions []int, r *weights) error {
	m := &n.m
	c, b, cond := a.Channels, a.Bottleneck, n.condition
	zs := b
	if l.mode != none {
		zs = 2 * b
	}
	conv, err := r.conv(zs, c, l.k, a.GroupsIn)
	if err != nil {
		return err
	}
	bias := r.bias(zs, true)
	mix, err := r.conv(zs, cond.rows, 1, a.GroupsMix)
	if err != nil {
		return err
	}
	var res, headMix func(o, i, t int) float32
	var resBias, headMixBias func(int) float32
	if a.residual {
		if res, err = r.conv(c, b, 1, a.residualGroups); err != nil {
			return err
		}
		resBias = r.bias(c, true)
	}
	if a.headMix {
		if headMix, err = r.conv(a.sum, b, 1, a.headMixGroups); err != nil {
			return err
		}
		headMixBias = r.bias(a.sum, true)
	}
	// The FiLMs take their weights last, in this order.
	films := [8]func(int){}
	for i, f := range a.films {
		if !f.active {
			continue
		}
		dim, from, to := [8]int{c, zs, cond.rows, zs, zs, b, c, a.sum}[i], z, z
		switch i {
		case convPre:
			from, to = x.place(), in.place()
		case mixPre:
			from, to = cond.place(), temp("condition", cond.rows)
		case mixPost:
			from, to = temp("mix", 2*b), temp("mix", 2*b)
		case residualPost:
			from, to = temp("residual", c), temp("residual", c)
		case headMixPost:
			from, to = temp("head", a.sum), temp("head", a.sum)
		}
		if films[i], err = film(f, dim, from, to); err != nil {
			return err
		}
	}
	step := func(f func(int)) {
		if f != nil {
			n.step(f)
		}
	}
	run := func(p *product) { n.step(func(tiles int) { p.run(m, tiles) }) }
	add := func(to, from place, rows int) {
		n.step(func(tiles int) {
			for i := range rows {
				y, v := to.row(m, i, tiles*tile), from.row(m, i, tiles*tile)
				for t := range y {
					y[t] += v[t]
				}
			}
		})
	}
	var bottleneck []int
	for i := range b {
		bottleneck = append(bottleneck, z.source(i, 0))
	}

	ok, tanh, slope := l.act.kernel()
	fast := ok && l.mode == none && !a.films[actPost].active && !a.headMix
	fold := !a.films[convPost].active && !a.films[mixPre].active && !a.films[mixPost].active
	step(films[convPre])
	src, weight := taps(in, l.k, l.d), flat(conv, l.k, 1)
	if fold {
		n := len(src)
		src = append(src, conditions...)
		weight = func(o, j int) float32 {
			if j < n {
				return conv(o, j/l.k, j%l.k)
			}
			return mix(o, j-n, 0)
		}
	}
	run(newProduct(z, zs, src, true, weight, bias))
	if !fold {
		step(films[convPost])
		src, moves := conditions, true
		if films[mixPre] != nil {
			step(films[mixPre])
			src, moves = nil, false
			for i := range cond.rows {
				src = append(src, temp("condition", cond.rows).source(i, 0))
			}
		}
		mt := temp("mix", 2*b)
		run(newProduct(mt, zs, src, moves, flat(mix, 1, 1), nil))
		step(films[mixPost])
		add(z, mt, zs)
	}
	step(films[actPre])
	if fast {
		k := newConstants(slope)
		n.step(func(tiles int) {
			act(m.f, z.offset(m), width, sum.place().offset(m), sum.stride, b, tiles, tanh, k)
		})
	} else {
		keep := temp("keep", b)
		n.step(func(tiles int) {
			frames := tiles * tile
			for i := range b {
				v := z.row(m, i, frames)
				if l.mode == none {
					l.act.apply(v, i)
					continue
				}
				g, k := z.row(m, b+i, frames), keep.row(m, i, frames)
				copy(k, v)
				l.act.apply(v, i)
				l.secondary.apply(g, i)
				for t := range v {
					if l.mode == gated {
						v[t] *= g[t]
					} else {
						v[t] = g[t]*v[t] + (1-g[t])*k[t]
					}
				}
			}
		})
		step(films[actPost])
	}
	switch {
	case !a.residual:
		n.step(func(tiles int) {
			for i := range c {
				copy(out.place().row(m, i, tiles*tile), x.place().row(m, i, tiles*tile))
			}
		})
	case films[residualPost] != nil:
		rt := temp("residual", c)
		run(newProduct(rt, c, bottleneck, false, flat(res, 1, 1), resBias))
		step(films[residualPost])
		n.step(func(tiles int) {
			for i := range c {
				copy(out.place().row(m, i, tiles*tile), x.place().row(m, i, tiles*tile))
			}
		})
		add(out.place(), rt, c)
	default:
		p := newProduct(out.place(), c, bottleneck, false, flat(res, 1, 1), resBias)
		p.c, p.add = x.place(), true
		run(p)
	}
	switch {
	case fast:
	case a.headMix:
		ht := temp("head", a.sum)
		run(newProduct(ht, a.sum, bottleneck, false, flat(headMix, 1, 1), headMixBias))
		step(films[headMixPost])
		add(sum.place(), ht, a.sum)
	default:
		add(sum.place(), z, b)
	}
	return nil
}

func (n *graph) run(x, y []float32, ys int) {
	m := &n.m
	frames := len(x)
	tiles := (frames + tile - 1) / tile
	m.begin(tiles * tile)
	u := n.input.place().row(m, 0, tiles*tile)
	copy(u, x)
	clear(u[frames:])
	if n.inner != nil {
		n.inner.run(x, m.f[n.condition.place().offset(m):], n.condition.stride)
	}
	for _, s := range n.steps {
		s(tiles)
	}
	for r := range n.outs {
		copy(y[r*ys:r*ys+frames], n.out.row(m, r, frames))
	}
	m.pos += frames
}

func (n *graph) outputs() int { return n.outs }
func (n *graph) warmup() int  { return n.warm }

func (n *graph) settle() {
	n.m.settle()
	if n.inner != nil {
		n.inner.settle()
	}
}

func (n *graph) reset() {
	n.m.reset()
	if n.inner != nil {
		n.inner.reset()
	}
}
