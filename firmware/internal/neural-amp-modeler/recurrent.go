package neural_amp_modeler

import (
	"fmt"
	"slices"
)

// recurrent is what a layer of recurrent cells and a dense one after it are
// made of, whatever order their file has it in. Rows are those of each gate in
// turn: the input, forget, candidate and output of an LSTM, and the update,
// reset and candidate of a GRU.
type recurrent struct {
	inputs, hidden, outputs int
	input, state            func(row, i int) float32
	bias                    []float32
	stateBias               []float32 // of a GRU, whose candidates take those after the reset
	head                    func(o, i, t int) float32
	headBias                func(int) float32
}

// newLongShortTermMemory makes the LSTM of a .nam file that is the same.
func newLongShortTermMemory(from *recurrent) (net, error) {
	if 4*from.hidden*(from.inputs+from.hidden) > mostWeights {
		return nil, errTooBig
	}
	var all []float32
	for row := range 4 * from.hidden {
		for i := range from.inputs {
			all = append(all, from.input(row, i))
		}
		for i := range from.hidden {
			all = append(all, from.state(row, i))
		}
	}
	all = append(all, from.bias...)
	all = append(all, make([]float32, 2*from.hidden)...) // the state that it starts with
	for o := range from.outputs {
		for i := range from.hidden {
			all = append(all, from.head(o, i, 0))
		}
	}
	for o := range from.outputs {
		all = append(all, from.headBiasOf(o))
	}
	config := fmt.Appendf(nil, `{"input_size":%d,"in_channels":%[1]d,"hidden_size":%d,"num_layers":1,"out_channels":%d}`,
		from.inputs, from.hidden, from.outputs)
	cells, err := newLSTM(config, all)
	if err != nil {
		return nil, err
	}
	cells.exact = true
	return cells, nil
}

func (from *recurrent) headBiasOf(o int) float32 {
	if from.headBias == nil {
		return 0
	}
	return from.headBias(o)
}

// gatedRecurrentUnit is a layer of a GRU and a linear head. As in Keras and
// PyTorch, the reset works on the product with the state, not on the state.
type gatedRecurrentUnit struct {
	in, out, hidden, cells int       // cells is hidden rounded up to a multiple of 4
	weights, products      []float32 // of the update, the reset, and the candidate from the input and from the state
	state, rest            []float32 // 1 for the biases, the input, and what the cells put out
	head                   []float32 // for each output, a weight for each cell, then a bias
}

func newGatedRecurrentUnit(from *recurrent) (net, error) {
	cells, columns := (from.hidden+3)&^3, 1+from.inputs+from.hidden
	if 4*cells*columns+from.hidden*from.outputs > mostWeights {
		return nil, errTooBig
	}
	g := &gatedRecurrentUnit{in: from.inputs, out: from.outputs, hidden: from.hidden, cells: cells,
		weights: make([]float32, 4*cells*columns), products: make([]float32, 4*cells), state: make([]float32, 1+from.inputs+cells)}
	g.state[0] = 1
	put := func(gate, cell, column int, v float32) {
		if gate < 2 { // a sigmoid
			v *= 0.5
		}
		row := gate*cells + cell
		g.weights[(row/16*columns+column)*16+row%16] = v
	}
	for row := range 3 * from.hidden {
		gate, cell := row/from.hidden, row%from.hidden
		fromState := gate
		if gate == 2 {
			fromState = 3
			put(2, cell, 0, from.bias[row])
			put(3, cell, 0, from.stateBias[row])
		} else {
			put(gate, cell, 0, from.bias[row]+from.stateBias[row])
		}
		for i := range from.inputs {
			put(gate, cell, 1+i, from.input(row, i))
		}
		for i := range from.hidden {
			put(fromState, cell, 1+from.inputs+i, from.state(row, i))
		}
	}
	for o := range from.outputs {
		for i := range from.hidden {
			g.head = append(g.head, from.head(o, i, 0))
		}
		g.head = append(g.head, from.headBiasOf(o))
	}
	return g, nil
}

func (g *gatedRecurrentUnit) run(x []float32, xs int, y []float32, ys, frames int) {
	n := g.cells
	update, reset, candidate, fromState := g.products[:n], g.products[n:2*n], g.products[2*n:3*n], g.products[3*n:]
	output := g.state[1+g.in:]
	for t := range frames {
		for i := range g.in {
			v := x[i*xs+t]
			if v-v != 0 {
				v = 0 // it would never forget it
			}
			g.state[1+i] = v
		}
		gates(&g.products[0], &g.weights[0], &g.state[0], 4*n, 1+g.in+g.hidden)
		tanh(&update[0], 2*n)
		for i, v := range fromState {
			candidate[i] += (0.5 + 0.5*reset[i]) * v
		}
		tanh(&candidate[0], n)
		for i, v := range candidate {
			output[i] = v + (0.5+0.5*update[i])*(output[i]-v)
		}
		for o := range g.out {
			head := g.head[o*(g.hidden+1):][:g.hidden+1]
			sum := head[g.hidden]
			for i, v := range output[:g.hidden] {
				sum += head[i] * v
			}
			y[o*ys+t] = sum
		}
	}
}

func (g *gatedRecurrentUnit) memory() [][]float32 { return [][]float32{g.weights} }

func (g *gatedRecurrentUnit) follow(from net) bool {
	if other, ok := from.(*gatedRecurrentUnit); ok {
		copy(g.state, other.state)
	}
	return true
}

func (g *gatedRecurrentUnit) inputs() int  { return g.in }
func (g *gatedRecurrentUnit) outputs() int { return g.out }

func (g *gatedRecurrentUnit) settle(x []float32) []float32 {
	return hold(g, x, Rate/2, func() bool {
		still := slices.Equal(g.state, g.rest)
		g.rest = append(g.rest[:0], g.state...)
		return still
	})
}

func (g *gatedRecurrentUnit) reset() { copy(g.state, g.rest) }
