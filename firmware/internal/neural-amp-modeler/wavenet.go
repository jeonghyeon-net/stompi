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
	store     memory
	input     *line
	condition *line         // what conditions a WaveNet: the input, or what the condition network makes of it
	inner     neuralNetwork // the condition network
	steps     []step
	out       *line
	planar    []float32 // what comes out of the condition network
}

// step works on a tile of the block: a product or something else.
type step struct {
	product *product
	work    func(index int)
}

type arrayConfiguration struct {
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
		Method    string `json:"method"`
		Arguments struct {
			Channels []int `json:"allowed_channels"`
		} `json:"kwargs"`
	} `json:"slimmable"`

	ConvolutionBefore json.RawMessage `json:"conv_pre_film"`
	ConvolutionPost   json.RawMessage `json:"conv_post_film"`
	MixBefore         json.RawMessage `json:"input_mixin_pre_film"`
	MixPost           json.RawMessage `json:"input_mixin_post_film"`
	ActivationBefore  json.RawMessage `json:"activation_pre_film"`
	ActivationPost    json.RawMessage `json:"activation_post_film"`
	ResidualPost      json.RawMessage `json:"layer1x1_post_film"`
	HeadMixPost       json.RawMessage `json:"head1x1_post_film"`
}

type modulation struct {
	active, shift bool
	groups        int
}

func parseModulation(raw json.RawMessage) (modulation, error) {
	var on bool
	if len(raw) == 0 || string(raw) == "null" || json.Unmarshal(raw, &on) == nil {
		return modulation{}, nil
	}
	options := struct {
		Active *bool `json:"active"`
		Shift  *bool `json:"shift"`
		Groups int   `json:"groups"`
	}{}
	if err := json.Unmarshal(raw, &options); err != nil {
		return modulation{}, err
	}
	made := modulation{active: options.Active == nil || *options.Active, shift: options.Shift == nil || *options.Shift, groups: max(options.Groups, 1)}
	return made, nil
}

// list reads a value or a list of one value for each of so many layers.
func list(raw json.RawMessage, count int) ([]json.RawMessage, error) {
	var all []json.RawMessage
	if len(raw) > 0 && raw[0] == '[' {
		if err := json.Unmarshal(raw, &all); err != nil {
			return nil, err
		}
		if len(all) != count {
			return nil, fmt.Errorf("%d values for %d layers", len(all), count)
		}
		return all, nil
	}
	for range count {
		all = append(all, raw)
	}
	return all, nil
}

const (
	none = iota
	gated
	blended
)

type layer struct {
	kernel, dilation      int
	activation, secondary *activation
	mode                  int
}

type array struct {
	arrayConfiguration
	layers                                []layer
	headOutputs, headKernel, headDilation int
	headBias                              bool
	sum                                   int // rows that the layers add up for the head
	residual, headMix                     bool
	residualGroups, headMixGroups         int
	modulations                           [8]modulation
	allowed                               []int // the channels that it may be slimmed to, ascending
	slim                                  shape
}

// shape is what is left of an array when it is slimmed: the first of its
// input, channels, bottleneck, head and sum.
type shape struct{ inputs, channels, bottleneck, head, sum int }

const (
	convolutionBefore = iota
	convolutionPost
	mixBefore
	mixPost
	activationBefore
	activationPost
	residualPost
	headMixPost
)

func (a *array) parse() error {
	layers := len(a.Dilations)
	if layers == 0 || a.Channels < 1 || a.Channels > 4096 {
		return errors.New("a layer array without layers, or too large")
	}
	if slim := a.Slim; slim != nil && slim.Method != "" {
		if slim.Method != "slice_channels_uniform" {
			return fmt.Errorf("unknown way %q to make it slimmer", slim.Method)
		}
		if a.allowed = slim.Arguments.Channels; a.allowed == nil {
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
		for range layers {
			kernels = append(kernels, a.KernelSize)
		}
	}
	if len(kernels) != layers {
		return fmt.Errorf("%d kernel sizes for %d layers", len(kernels), layers)
	}
	activations, err := list(a.Activation, layers)
	if err != nil {
		return err
	}
	modes := make([]json.RawMessage, layers)
	if len(a.GatingMode) > 0 {
		if modes, err = list(a.GatingMode, layers); err != nil {
			return err
		}
	} else if a.Gated {
		for i := range modes {
			modes[i] = json.RawMessage(`"gated"`)
		}
	}
	seconds := make([]json.RawMessage, layers)
	if len(a.SecondaryActivation) > 0 && len(a.GatingMode) > 0 { // before there were modes, it was a sigmoid
		if seconds, err = list(a.SecondaryActivation, layers); err != nil {
			return err
		}
	}
	for i := range layers {
		layer := layer{kernel: kernels[i], dilation: a.Dilations[i]}
		if layer.kernel < 1 || layer.dilation < 1 {
			return fmt.Errorf("a layer with kernel %d and dilation %d", layer.kernel, layer.dilation)
		}
		if layer.activation, err = parseActivation(activations[i]); err != nil {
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
			layer.mode = gated
			if mode == "blended" {
				layer.mode = blended
			}
			second := seconds[i]
			if len(second) == 0 || string(second) == "null" {
				second = json.RawMessage(`"Sigmoid"`)
			}
			if layer.secondary, err = parseActivation(second); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unknown gating mode %q", mode)
		}
		a.layers = append(a.layers, layer)
	}
	if head := a.Head; head != nil {
		a.headOutputs, a.headKernel, a.headDilation, a.headBias = head.OutChannels, head.KernelSize, max(head.Dilation, 1), head.Bias
	} else {
		a.headOutputs, a.headKernel, a.headDilation, a.headBias = a.HeadSize, 1, 1, a.HeadBias
	}
	if a.headOutputs < 1 || a.headKernel < 1 {
		return errors.New("a layer array without a head")
	}
	a.residual, a.residualGroups = true, 1
	if residual := a.Residual; residual != nil {
		a.residual, a.residualGroups = residual.Active, max(residual.Groups, 1)
	}
	a.sum = a.Bottleneck
	if mix := a.HeadMix; mix != nil && mix.Active {
		a.headMix, a.headMixGroups, a.sum = true, max(mix.Groups, 1), mix.OutChannels
	}
	for i, raw := range []json.RawMessage{a.ConvolutionBefore, a.ConvolutionPost, a.MixBefore, a.MixPost, a.ActivationBefore, a.ActivationPost, a.ResidualPost, a.HeadMixPost} {
		if a.modulations[i], err = parseModulation(raw); err != nil {
			return err
		}
	}
	if a.modulations[residualPost].active && !a.residual {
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
func (l *loader) waveNet(configuration json.RawMessage, weights []float32) ([]part, error) {
	waveNetConfiguration := waveNetConfiguration{In: 1}
	if err := json.Unmarshal(configuration, &waveNetConfiguration); err != nil {
		return nil, err
	}
	if len(waveNetConfiguration.Layers) == 0 || waveNetConfiguration.In < 1 {
		return nil, errors.New("a WaveNet without layers or inputs")
	}
	if len(weights) == 0 {
		return nil, errors.New("a WaveNet without weights")
	}
	ends := map[float64]bool{1: true}
	fixed := false // it has no first channels that would play alone
	for i, array := range waveNetConfiguration.Layers {
		if err := array.parse(); err != nil {
			return nil, fmt.Errorf("layer array %d: %w", i, err)
		}
		if i == 0 && array.InputSize != waveNetConfiguration.In {
			return nil, errors.New("the first layer array does not take the input")
		}
		if b := i - 1; b >= 0 && (array.InputSize != waveNetConfiguration.Layers[b].Channels || array.Channels != waveNetConfiguration.Layers[b].headOutputs || array.sum != array.Channels) {
			return nil, fmt.Errorf("layer array %d does not fit the one before", i)
		}
		fixed = fixed || array.GroupsIn*array.GroupsMix*array.residualGroups*max(array.headMixGroups, 1) > 1 || i > 0 && array.headMix
		for j := range array.allowed {
			ends[float64(j+1)/float64(len(array.allowed))] = true
		}
	}
	if fixed {
		ends = map[float64]bool{1: true}
	}
	var parts []part
	from := 0.0
	for _, end := range slices.Sorted(maps.Keys(ends)) {
		for i, array := range waveNetConfiguration.Layers {
			array.slim = shape{array.InputSize, array.Channels, array.Bottleneck, array.headOutputs, array.sum}
			if n := len(array.allowed); n > 0 {
				array.slim.channels = array.allowed[int((from+end)/2*float64(n))]
			}
			if array.slim.bottleneck = max(1, array.Bottleneck*array.slim.channels/array.Channels); !array.residual {
				array.slim.bottleneck = array.slim.channels
			}
			if !array.headMix {
				array.slim.sum = array.slim.bottleneck
			}
			if i > 0 {
				array.slim.inputs, waveNetConfiguration.Layers[i-1].slim.head = waveNetConfiguration.Layers[i-1].slim.channels, array.slim.channels
			}
		}
		graph, err := l.newWaveNet(&waveNetConfiguration, weights)
		if err != nil {
			return nil, err
		}
		parts = append(parts, part{network: graph, most: end})
		from = end
	}
	return parts, nil
}

type waveNetConfiguration struct {
	Layers    []*array        `json:"layers"`
	Head      *postHead       `json:"head"`
	In        int             `json:"in_channels"`
	Condition json.RawMessage `json:"condition_dsp"`
}

func (l *loader) newWaveNet(waveNetConfiguration *waveNetConfiguration, weights []float32) (*graph, error) {
	graph := &graph{}
	memory := &graph.store
	graph.input = memory.line(waveNetConfiguration.In, 0)
	graph.condition = graph.input
	if len(waveNetConfiguration.Condition) > 0 && string(waveNetConfiguration.Condition) != "null" {
		inner, err := l.whole(waveNetConfiguration.Condition)
		if err != nil {
			return nil, fmt.Errorf("its condition network: %w", err)
		}
		if inner.inputs() != waveNetConfiguration.In {
			return nil, errors.New("its condition network does not take its input")
		}
		graph.inner = inner
		graph.condition = memory.line(inner.outputs(), 0)
		graph.planar = make([]float32, inner.outputs()*MaxFrames)
	}
	source := &weightReader{values: weights[:len(weights)-1]}
	scale := weights[len(weights)-1]
	last := waveNetConfiguration.Layers[len(waveNetConfiguration.Layers)-1]
	sums := make([]*line, len(waveNetConfiguration.Layers))
	for i, array := range waveNetConfiguration.Layers {
		if array.ConditionSize != graph.condition.rows {
			return nil, fmt.Errorf("layer array %d takes %d conditions, not %d", i, array.ConditionSize, graph.condition.rows)
		}
		sums[i] = memory.line(array.slim.sum, array.headDilation*(array.headKernel-1))
	}
	outputs := last.headOutputs
	post := waveNetConfiguration.Head
	var postLines []*line
	var postActivation *activation
	if post != nil {
		if len(post.KernelSizes) == 0 || post.Channels < 1 || post.OutChannels < 1 {
			return nil, errors.New("a head without kernels or channels")
		}
		var err error
		if postActivation, err = parseActivation(post.Activation); err != nil {
			return nil, err
		}
		rows := last.headOutputs
		for _, k := range post.KernelSizes {
			if k < 1 {
				return nil, errors.New("a head kernel under 1")
			}
			postLines = append(postLines, memory.line(rows, k-1))
			rows = post.Channels
		}
		outputs = post.OutChannels
	}
	graph.out = memory.line(outputs, 0)

	from := graph.input
	var convolution *product
	for i, array := range waveNetConfiguration.Layers {
		next := graph.out
		switch {
		case i+1 < len(waveNetConfiguration.Layers):
			next = sums[i+1]
		case post != nil:
			next = postLines[0]
		}
		var err error
		if from, err = graph.build(array, from, sums[i], i == 0, next, source, scale, array == last, &convolution); err != nil {
			return nil, fmt.Errorf("layer array %d: %w", i, err)
		}
	}
	if post == nil {
		memory.ready()
		return graph, source.check()
	}
	for i, kernel := range post.KernelSizes {
		in := postLines[i]
		rows, line := post.Channels, graph.out
		if i+1 < len(postLines) {
			line = postLines[i+1]
		} else {
			rows = post.OutChannels
		}
		convolution, err := source.convolution(rows, in.rows, kernel, 1)
		if err != nil {
			return nil, err
		}
		product := memory.product(product{to: line, rows: rows, from: in, inputs: in.rows}, taps(kernel, 1), convolution, nil, source.bias(rows, true))
		graph.step(func(index int) { postActivation.apply(in.frames(memory, index), in.step) })
		graph.multiply(product)
	}
	memory.ready()
	return graph, source.check()
}

// postHead is the head after the layer arrays that some 0.6 and later
// files have.
type postHead struct {
	Channels    int             `json:"channels"`
	OutChannels int             `json:"out_channels"`
	KernelSizes []int           `json:"kernel_sizes"`
	Activation  json.RawMessage `json:"activation"`
}

func scale(weight func(output, input, tap int) float32, by float32) func(output, input, tap int) float32 {
	return func(output, input, tap int) float32 { return weight(output, input, tap) * by }
}

func scaled(bias func(int) float32, scale float32) func(int) float32 {
	if bias == nil {
		return nil
	}
	return func(index int) float32 { return scale * bias(index) }
}

func (n *graph) step(work func(index int)) { n.steps = append(n.steps, step{work: work}) }

func (n *graph) multiply(product *product) { n.steps = append(n.steps, step{product: product}) }

// build adds the steps of a layer array, which takes its input from a line,
// adds up its layers in sum, and writes its head to next. It returns the line
// of its output.
func (n *graph) build(array *array, from, sum *line, first bool, next *line, source *weightReader, headScale float32, last bool, before **product) (*line, error) {
	memory := &n.store
	channels, condition, slim := array.Channels, n.condition, array.slim
	inputs := make([]*line, len(array.layers)+1)
	taken := make([]*line, len(array.layers))
	for i, layer := range array.layers {
		back := layer.dilation * (layer.kernel - 1)
		if array.modulations[convolutionBefore].active {
			inputs[i], taken[i] = memory.line(slim.channels, 0), memory.line(slim.channels, back)
		} else {
			inputs[i] = memory.line(slim.channels, back)
			taken[i] = inputs[i]
		}
	}
	if !last { // the layers of the last array go to the head alone
		inputs[len(array.layers)] = memory.line(slim.channels, 0)
	}
	type key struct {
		name string
		rows int
	}
	scratch := map[key]*line{}
	temporary := func(name string, rows int) *line {
		wanted := key{name, rows}
		if scratch[wanted] == nil {
			scratch[wanted] = memory.line(rows, 0)
		}
		return scratch[wanted]
	}
	// modulation applies a FiLM of the condition to the rows that are kept, of full
	// before they were slimmed.
	modulation := func(options modulation, full, kept int, input, output *line) (func(index int), error) {
		rows, shift := full, kept
		if options.shift {
			rows, shift = 2*full, 2*kept
		}
		weight, err := source.convolution(rows, condition.rows, 1, options.groups)
		if err != nil {
			return nil, err
		}
		factors := temporary("modulation", shift)
		factor := memory.product(product{to: factors, rows: shift, from: condition, inputs: condition.rows}, taps(1, 1), weight, nil, source.bias(rows, true))
		return func(index int) {
			factor.run(memory, index)
			in, out, by := input.frames(memory, index), output.frames(memory, index), factors.frames(memory, index)
			for t := range tile {
				in, out, by := in[t*input.step:][:kept], out[t*output.step:][:kept], by[t*factors.step:][:shift]
				for j := range out {
					out[j] = in[j] * by[j]
					if options.shift {
						out[j] += by[kept+j]
					}
				}
			}
		}, nil
	}

	entry, err := source.convolution(channels, array.InputSize, 1, 1)
	if err != nil {
		return nil, err
	}
	entrance := memory.product(product{to: inputs[0], rows: slim.channels, from: from, inputs: slim.inputs}, taps(1, 1), entry, nil, nil)
	n.multiply(entrance)
	if first {
		n.step(func(index int) { clear(sum.frames(memory, index)) })
	}
	for i, layer := range array.layers {
		convolution, err := n.layer(array, layer, inputs[i], taken[i], inputs[i+1], sum, temporary, modulation, source)
		if err != nil {
			return nil, fmt.Errorf("layer %d: %w", i, err)
		}
		if *before != nil {
			(*before).follow(convolution)
		}
		*before = convolution
	}
	headWeight, err := source.convolution(array.headOutputs, array.sum, array.headKernel, 1)
	if err != nil {
		return nil, err
	}
	loudness := float32(1)
	if last {
		loudness = headScale
	}
	head := memory.product(product{to: next, rows: slim.head, from: sum, inputs: slim.sum}, taps(array.headKernel, array.headDilation), scale(headWeight, loudness), nil, scaled(source.bias(array.headOutputs, array.headBias), loudness))
	n.multiply(head)
	return inputs[len(array.layers)], nil
}

// layer adds the steps of a layer, and returns its convolution.
func (n *graph) layer(array *array, layer layer, input, taken, out, sum *line, temporary func(string, int) *line,
	modulation func(modulation, int, int, *line, *line) (func(int), error), source *weightReader) (*product, error) {
	memory := &n.store
	condition, slim := n.condition, array.slim
	channels, bottleneck := array.Channels, array.Bottleneck
	both, slimBoth := bottleneck, slim.bottleneck // with the gates
	if layer.mode != none {
		both, slimBoth = 2*bottleneck, 2*slim.bottleneck
	}
	convolution, err := source.convolution(both, channels, layer.kernel, array.GroupsIn)
	if err != nil {
		return nil, err
	}
	bias := source.bias(both, true)
	mix, err := source.convolution(both, condition.rows, 1, array.GroupsMix)
	if err != nil {
		return nil, err
	}
	var residual, headMix func(output, column, tap int) float32
	var residualBias, headMixBias func(int) float32
	if array.residual {
		if residual, err = source.convolution(channels, bottleneck, 1, array.residualGroups); err != nil {
			return nil, err
		}
		residualBias = source.bias(channels, true)
	}
	if array.headMix {
		if headMix, err = source.convolution(array.sum, bottleneck, 1, array.headMixGroups); err != nil {
			return nil, err
		}
		headMixBias = source.bias(array.sum, true)
	}
	convolved := temporary("y", slimBoth)   // of the convolution
	activated, gate := convolved, convolved // of the activations
	if layer.mode != none {
		activated, gate = temporary("z", slim.bottleneck), temporary("gate", slim.bottleneck)
	}
	// The FiLMs take their weights last, in this order.
	modulations := [8]func(int){}
	for i, options := range array.modulations {
		if !options.active || i == headMixPost && !array.headMix {
			continue
		}
		full := [8]int{channels, both, condition.rows, both, both, bottleneck, channels, array.sum}[i]
		kept := [8]int{slim.channels, slimBoth, condition.rows, slimBoth, slimBoth, slim.bottleneck, slim.channels, slim.sum}[i]
		from, to := convolved, convolved
		switch i {
		case convolutionBefore:
			from, to = input, taken
		case mixBefore:
			from, to = condition, temporary("condition", condition.rows)
		case mixPost:
			from = temporary("mix", slimBoth)
			to = from
		case activationPost:
			from, to = activated, activated
		case residualPost:
			from = temporary("residual", slim.channels)
			to = from
		case headMixPost:
			from = temporary("head", slim.sum)
			to = from
		}
		if modulations[i], err = modulation(options, full, kept, from, to); err != nil {
			return nil, err
		}
	}
	step := func(work func(int)) {
		if work != nil {
			n.step(work)
		}
	}
	multiply := func(product product, taps []int, weight, with func(row, input, tap int) float32, biases func(int) float32) *product {
		made := memory.product(product, taps, weight, with, biases)
		n.multiply(made)
		return made
	}
	add := func(to, from *line) {
		n.step(func(index int) {
			output, input := to.frames(memory, index), from.frames(memory, index)
			for t := range tile {
				for j, v := range input[t*from.step:][:from.rows] {
					output[t*to.step+j] += v
				}
			}
		})
	}

	step(modulations[convolutionBefore])
	first := product{to: convolved, rows: slimBoth, from: taken, inputs: slim.channels}
	if modulations[convolutionPost] == nil && modulations[mixBefore] == nil && modulations[mixPost] == nil {
		first.with = condition
	}
	simple, tanh, slope := layer.activation.kernel()
	constants := newConstants(slope)
	plain := simple && layer.mode == none && modulations[activationPost] == nil && !array.headMix && sum.step == activated.step
	if plain && first.with != nil && modulations[activationBefore] == nil && modulations[residualPost] == nil && array.residual &&
		(slim.bottleneck+3)/4 == (slim.channels+3)/4 && slim.bottleneck <= 8 {
		first.to, first.carry, first.sum, first.constants, first.tanh = out, input, sum, constants, tanh
		made := multiply(first, taps(layer.kernel, layer.dilation), convolution, mix, bias)
		memory.pack(slim.channels, false, []run{{rows: int32(slim.bottleneck)}}, residual, residualBias)
		return made, nil
	}
	made := multiply(first, taps(layer.kernel, layer.dilation), convolution, mix, bias)
	if first.with == nil {
		step(modulations[convolutionPost])
		from := condition
		if modulations[mixBefore] != nil {
			step(modulations[mixBefore])
			from = temporary("condition", condition.rows)
		}
		mixed := temporary("mix", slimBoth)
		multiply(product{to: mixed, rows: slimBoth, from: from, inputs: condition.rows}, taps(1, 1), mix, nil, nil)
		step(modulations[mixPost])
		add(convolved, mixed)
	}
	step(modulations[activationBefore])
	if plain {
		n.step(func(index int) {
			activate(&memory.numbers[activated.tile(index)], &memory.numbers[sum.tile(index)], tile*activated.step, constants, tanh)
		})
	} else {
		n.step(func(index int) {
			values := activated.frames(memory, index)
			if layer.mode == none {
				layer.activation.apply(values, activated.step)
				return
			}
			both, gains := convolved.frames(memory, index), gate.frames(memory, index)
			for t := range tile {
				copy(values[t*activated.step:][:slim.bottleneck], both[t*convolved.step:])
				copy(gains[t*activated.step:][:slim.bottleneck], both[t*convolved.step+slim.bottleneck:])
			}
			layer.activation.apply(values, activated.step)
			layer.secondary.apply(gains, activated.step)
			for j := range values {
				if values[j] *= gains[j]; layer.mode == blended {
					values[j] += (1 - gains[j]) * both[j/activated.step*convolved.step+j%activated.step]
				}
			}
		})
		step(modulations[activationPost])
	}
	pass := func(index int) {
		output, input := out.frames(memory, index), input.frames(memory, index)
		for t := range tile {
			copy(output[t*out.step:][:slim.channels], input[t*len(input)/tile:])
		}
	}
	switch {
	case out == nil:
	case !array.residual:
		n.step(pass)
	case modulations[residualPost] != nil:
		mixed := temporary("residual", slim.channels)
		multiply(product{to: mixed, rows: slim.channels, from: activated, inputs: slim.bottleneck}, taps(1, 1), residual, nil, residualBias)
		step(modulations[residualPost])
		n.step(pass)
		add(out, mixed)
	default:
		multiply(product{to: out, carry: input, rows: slim.channels, from: activated, inputs: slim.bottleneck}, taps(1, 1), residual, nil, residualBias)
	}
	switch {
	case plain:
	case array.headMix:
		mixed := temporary("head", slim.sum)
		multiply(product{to: mixed, rows: slim.sum, from: activated, inputs: slim.bottleneck}, taps(1, 1), headMix, nil, headMixBias)
		step(modulations[headMixPost])
		add(sum, mixed)
	default:
		add(sum, activated)
	}
	return made, nil
}

func (n *graph) run(input []float32, inputStep int, output []float32, outputStep, frames int) {
	memory := &n.store
	n.input.weave(memory, input, inputStep, frames)
	if n.inner != nil {
		n.inner.run(input, inputStep, n.planar, MaxFrames, frames)
		n.condition.weave(memory, n.planar, MaxFrames, frames)
	}
	tiles := (frames + tile - 1) / tile
	for _, product := range memory.products {
		if product.from.back > 0 {
			product.locate(tiles)
		}
	}
	for i := range n.steps {
		step := &n.steps[i]
		for i := range tiles {
			if step.product != nil {
				step.product.run(memory, i)
			} else {
				step.work(i)
			}
		}
	}
	out := memory.numbers[n.out.tile(0):]
	for r := range n.out.rows {
		for t := range frames {
			output[r*outputStep+t] = out[t*n.out.step+r]
		}
	}
	memory.advance(frames)
}

func (n *graph) memory() [][]float32 {
	all := [][]float32{n.store.numbers, n.store.weights}
	if n.inner != nil {
		all = append(all, n.inner.memory()...)
	}
	return all
}

func (n *graph) follow(from neuralNetwork) bool {
	other, _ := from.(*graph)
	if other != nil {
		copy(n.store.numbers, other.store.numbers)
		for i, line := range other.store.lines {
			n.store.lines[i].position = line.position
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
func (n *graph) settle(input []float32) []float32 {
	memory := &n.store
	set := func(line *line, to []float32) {
		for t := range tile {
			copy(memory.numbers[line.at+t*line.step:][:line.rows], to)
		}
	}
	set(n.input, input)
	if n.inner != nil {
		set(n.condition, n.inner.settle(input))
	}
	memory.still()
	for _, step := range n.steps {
		if step.product != nil {
			step.product.run(memory, 0)
		} else {
			step.work(0)
		}
		memory.still()
	}
	return slices.Clone(memory.numbers[n.out.at:][:n.out.rows])
}

func (n *graph) reset() {
	n.store.reset()
	if n.inner != nil {
		n.inner.reset()
	}
}
