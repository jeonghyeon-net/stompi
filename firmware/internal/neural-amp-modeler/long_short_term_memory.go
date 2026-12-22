package neural_amp_modeler

import (
	"encoding/json"
	"errors"
	"slices"
)

// longShortTermMemory is the LSTM of NeuralAmpModelerCore, with the fast tanh and sigmoid
// of its plugin.
// https://github.com/sdatkinson/NeuralAmpModelerCore/blob/main/NAM/lstm.cpp
type longShortTermMemory struct {
	in, out int
	layers  []*longShortTermLayer
	exact   bool      // it plays with the real tanh and sigmoid
	head    []float32 // for each output, a weight for each cell, then a bias
}

// longShortTermLayer is a layer of cells, their number rounded up to a multiple of 4.
type longShortTermLayer struct {
	inputs, hidden, cells int
	weights, products     []float32
	state                 []float32 // 1 for the biases, the input, and what the cells put out
	kept                  []float32
	restState, restKept   []float32
}

func loadLongShortTermMemory(configuration json.RawMessage, weights []float32) (*longShortTermMemory, error) {
	settings := struct {
		InputSize  int `json:"input_size"`
		HiddenSize int `json:"hidden_size"`
		Layers     int `json:"num_layers"`
		In         int `json:"in_channels"`
		Out        int `json:"out_channels"`
	}{In: 1, Out: 1}
	if err := json.Unmarshal(configuration, &settings); err != nil {
		return nil, err
	}
	if settings.HiddenSize < 1 || settings.HiddenSize > 4096 || settings.Layers < 1 || settings.InputSize != settings.In || settings.In < 1 || settings.Out < 1 {
		return nil, errors.New("an LSTM without cells or inputs, or too large")
	}
	if len(weights) > mostWeights || 4*settings.HiddenSize*(settings.In+settings.HiddenSize) > mostWeights {
		return nil, errTooBig
	}
	source := &weightReader{values: weights}
	made := &longShortTermMemory{in: settings.In, out: settings.Out}
	hidden, inputs := settings.HiddenSize, settings.In
	for range settings.Layers {
		layer := &longShortTermLayer{inputs: inputs, hidden: hidden, cells: (hidden + 3) &^ 3}
		layer.products, layer.kept, layer.state = make([]float32, 4*layer.cells), make([]float32, layer.cells), make([]float32, 1+inputs+layer.cells)
		columns := 1 + inputs + hidden
		layer.weights = make([]float32, 4*layer.cells*columns)
		put := func(row, column int, value float32) {
			if row/hidden != 2 { // a sigmoid
				value *= 0.5
			}
			place := row/hidden*layer.cells + row%hidden
			layer.weights[(place/16*columns+column)*16+place%16] = value
		}
		raw, bias := source.take(4*hidden*(inputs+hidden)), source.take(4*hidden)
		for g := range 4 * hidden {
			put(g, 0, bias[g])
			for i := range inputs + hidden {
				put(g, 1+i, raw[g*(inputs+hidden)+i])
			}
		}
		layer.state[0] = 1
		copy(layer.state[1+inputs:], source.take(hidden))
		copy(layer.kept, source.take(hidden))
		made.layers = append(made.layers, layer)
		inputs = hidden
	}
	heads := source.take(settings.Out * hidden)
	biases := source.take(settings.Out)
	for o := range settings.Out {
		made.head = append(append(made.head, heads[o*hidden:(o+1)*hidden]...), biases[o])
	}
	return made, source.check()
}

func (l *longShortTermMemory) run(input []float32, inputStep int, output []float32, outputStep, frames int) {
	for t := range frames {
		first := l.layers[0]
		for i := range l.in {
			v := input[i*inputStep+t]
			if v-v != 0 {
				v = 0 // it would never forget it
			}
			first.state[1+i] = v
		}
		for i, layer := range l.layers {
			if i > 0 {
				before := l.layers[i-1]
				copy(layer.state[1:1+layer.inputs], before.state[1+before.inputs:])
			}
			gates(&layer.products[0], &layer.weights[0], &layer.state[0], len(layer.products), 1+layer.inputs+layer.hidden)
			if l.exact {
				layer.exactCells()
			} else {
				cells(&layer.products[0], &layer.kept[0], &layer.state[1+layer.inputs], layer.cells, tanhConstants)
			}
		}
		last := l.layers[len(l.layers)-1]
		outputs := last.state[1+last.inputs:][:last.hidden]
		for channel := range l.out {
			weights := l.head[channel*(len(outputs)+1):][:len(outputs)+1]
			sum := weights[len(outputs)]
			for i, v := range outputs {
				sum += weights[i] * v
			}
			output[channel*outputStep+t] = sum
		}
	}
}

// exactCells is cells without its approximation.
func (l *longShortTermLayer) exactCells() {
	count := l.cells
	tanh(&l.products[0], 4*count)
	input, forget, candidate, output := l.products[:count], l.products[count:2*count], l.products[2*count:3*count], l.products[3*count:]
	for i, state := range l.kept {
		l.kept[i] = (0.5+0.5*forget[i])*state + (0.5+0.5*input[i])*candidate[i]
	}
	state := l.state[1+l.inputs:]
	copy(state, l.kept)
	tanh(&state[0], count)
	for i, v := range output {
		state[i] *= 0.5 + 0.5*v
	}
}

func (l *longShortTermMemory) memory() (all [][]float32) {
	for _, layer := range l.layers {
		all = append(all, layer.weights)
	}
	return all
}

func (l *longShortTermMemory) follow(from neuralNetwork) bool {
	if other, ok := from.(*longShortTermMemory); ok {
		for i, layer := range other.layers {
			copy(l.layers[i].state, layer.state)
			copy(l.layers[i].kept, layer.kept)
		}
	}
	return true
}

func (l *longShortTermMemory) inputs() int  { return l.in }
func (l *longShortTermMemory) outputs() int { return l.out }

// settle takes up to half a second, as in NeuralAmpModelerCore: an LSTM comes
// to rest only slowly.
func (l *longShortTermMemory) settle(input []float32) []float32 {
	return hold(l, input, Rate/2, func() bool {
		still := true
		for _, layer := range l.layers {
			still = still && slices.Equal(layer.kept, layer.restKept) && slices.Equal(layer.state, layer.restState)
			layer.restState, layer.restKept = append(layer.restState[:0], layer.state...), append(layer.restKept[:0], layer.kept...)
		}
		return still
	})
}

func (l *longShortTermMemory) reset() {
	for _, layer := range l.layers {
		copy(layer.state, layer.restState)
		copy(layer.kept, layer.restKept)
	}
}
