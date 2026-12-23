package neural_amp_modeler

import (
	"hash/maphash"
	"slices"
	"sync"
	"unsafe"
	"weak"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
)

// MaxFrames is the most frames that a network takes at a time.
const MaxFrames = 32

// most is the most numbers of a line or a list of weights, far more than any
// model has: a broken file may ask for anything.
const most = 1 << 24

// memory holds the numbers of a network. They are few, and those that are used
// together lie together: many models play at once, and the caches of the
// processor are small.
type memory struct {
	numbers  []float32 // made when all lines are known
	size     int       // of numbers
	weights  []float32 // the weights and biases of the products
	lines    []*line
	products []*product
}

// line is rows of a signal over time, the rows of a frame next to each other,
// step numbers from those of the next frame. It is a ring of span frames when
// it keeps back frames of the past, and a tile longer, where its start is once
// more: so any tile is in one piece.
type line struct {
	at, rows, step, back, span, position int
	steady                               []float32
}

func (m *memory) line(rows, back int) *line {
	if rows < 1 || back < 0 || back > most || rows > most/(back+MaxFrames+3) {
		panic(errTooBig)
	}
	// the kernels write four rows at a time, so up to three frames too far
	line := &line{at: m.size, rows: rows, step: rows, back: back, span: back + MaxFrames + 3, steady: make([]float32, rows)}
	if back < 64 || rows > 4 {
		line.step = (rows + 3) &^ 3 // what a kernel has just written is quicker to read in whole fours
	}
	size := line.span * line.step
	if back > 0 {
		size += tile * line.step
	}
	if m.size+size > most {
		panic(errTooBig)
	}
	m.size += size + 4
	m.lines = append(m.lines, line)
	return line
}

// tile returns where a tile of the block is.
func (l *line) tile(index int) int {
	p := l.position + index*tile
	if p >= l.span {
		p -= l.span
	}
	return l.at + p*l.step
}

// frames returns a tile of the block.
func (l *line) frames(memory *memory, index int) []float32 {
	at := l.tile(index)
	return memory.numbers[at : at+tile*l.step]
}

// weave puts in a block of rows of input, which are inputStep apart.
func (l *line) weave(memory *memory, input []float32, inputStep, frames int) {
	for i := 0; i*tile < frames; i++ {
		output := l.frames(memory, i)
		clear(output)
		for r := range l.rows {
			for t, v := range input[r*inputStep+i*tile : r*inputStep+min((i+1)*tile, frames)] {
				output[t*l.step+r] = v
			}
		}
	}
}

// join keeps the start of the ring and its copy after the end the same, once
// a tile is written.
func (l *line) join(memory *memory, index int) {
	at := l.tile(index)
	start, end := memory.numbers[l.at:l.at+tile*l.step], memory.numbers[l.at+l.span*l.step:][:tile*l.step]
	if p := at - l.at; p < len(start) {
		copy(end[p:], start[p:])
	} else if p += tile*l.step - l.span*l.step; p > 0 {
		copy(start[:p], end)
	}
}

// advance moves every line on by frames.
func (m *memory) advance(frames int) {
	for _, line := range m.lines {
		if line.back > 0 {
			if line.position += frames; line.position >= line.span {
				line.position -= line.span
			}
		}
	}
}

// still fills the past of the lines with their first frame, in which steps of
// the network left something new.
func (m *memory) still() {
	for _, line := range m.lines {
		if now := m.numbers[line.at : line.at+line.rows]; !slices.Equal(now, line.steady) {
			copy(line.steady, now)
			line.fill(m)
		}
	}
}

func (l *line) fill(memory *memory) {
	past := memory.numbers[l.at+(l.span-l.back)*l.step:][:l.back*l.step]
	copy(past, l.steady)
	for n := l.step; n < len(past); n *= 2 {
		copy(past[n:], past[:n])
	}
}

// reset brings back the state that still left.
func (m *memory) reset() {
	for _, line := range m.lines {
		line.position = 0
		line.fill(m)
	}
}

// product is to = weights·input + biases (+ carry), done by the kernel
// multiplyTile. The input is rows of a line at each of its taps, which are
// frames before now, and then the rows of another line, if there is one.
type product struct {
	to, carry, from, with *line
	rows, inputs          int
	taps                  []int32 // times the step of the line

	weights, biases int
	shape           []run
	runs            int     // what the kernel reads for a tile, and
	at              []int32 // where, for each tile of the block
	next            *product
	dot             bool // it is done by dots

	sum       *line // for a whole layer, as multiplyTile does it
	constants *constants
	tanh      bool
}

// run is rows of a line over a tile: how many, and the bytes between frames.
type run struct{ stride, rows int32 }

// product makes a product with weights from each input at each tap to each row, those
// of the other line, and biases, which may be nil.
func (m *memory) product(product product, taps []int, weight, with func(row, input, tap int) float32, bias func(row int) float32) *product {
	for _, d := range taps {
		product.taps = append(product.taps, int32(d*product.from.step))
		product.shape = append(product.shape, run{int32(4 * product.from.step), int32(product.inputs)})
	}
	if product.with != nil {
		product.shape = append(product.shape, run{int32(4 * product.with.step), int32(product.with.rows)})
	}
	product.runs = len(product.shape)
	product.dot = product.rows == 1 && product.carry == nil && product.sum == nil
	product.biases, product.weights = m.pack(product.rows, product.dot, product.shape, func(row, input, part int) float32 {
		if part < len(taps) {
			return weight(row, input, part)
		}
		return with(row, input, 0)
	}, bias)
	m.products = append(m.products, &product)
	return &product
}

// pack puts biases and weights in the order of multiplyTile, or of dots, and
// says where.
func (m *memory) pack(rows int, dot bool, shape []run, weight func(row, input, part int) float32, bias func(row int) float32) (int, int) {
	biases := len(m.weights)
	inputs := 1
	for _, run := range shape {
		inputs += int(run.rows)
	}
	if len(m.weights)+rows*inputs > mostWeights {
		panic(errTooBig)
	}
	for r := range (rows + 3) &^ 3 {
		if r < rows && bias != nil {
			m.weights = append(m.weights, bias(r))
		} else {
			m.weights = append(m.weights, 0)
		}
	}
	weights := len(m.weights)
	if dot {
		for j, run := range shape {
			for i := range int(run.rows+3) &^ 3 {
				if i < int(run.rows) {
					m.weights = append(m.weights, weight(0, i, j))
				} else {
					m.weights = append(m.weights, 0)
				}
			}
		}
		return biases, weights
	}
	for from := 0; from < rows; from += 8 {
		wide := 8
		if rows-from <= 4 {
			wide = 4
		}
		for j, run := range shape {
			for i := range int(run.rows) {
				for r := from; r < from+wide; r++ {
					if r < rows {
						m.weights = append(m.weights, weight(r, i, j))
					} else {
						m.weights = append(m.weights, 0)
					}
				}
			}
		}
	}
	return biases, weights
}

// follow tells which product comes next: this one fetches what that reads into the
// cache on its way.
func (p *product) follow(next *product) {
	p.next = next
	next.runs = max(next.runs, len(p.shape))
}

// ready ends the making of the network.
func (m *memory) ready() {
	m.weights = share(append(m.weights, 0, 0, 0, 0)) // for the kernel to read four at a time
	m.numbers = gentle.Make[float32](m.size)
	for _, product := range m.products {
		product.at = make([]int32, MaxFrames/tile*product.runs)
		product.locate(MaxFrames / tile)
	}
}

func (p *product) locate(tiles int) {
	span := uint32(p.from.span * p.from.step)
	for i := range tiles {
		at := p.at[i*p.runs:][:p.runs]
		now := uint32(p.from.tile(i) - p.from.at)
		taps := at[:len(p.taps)]
		for j, d := range p.taps {
			d := now - uint32(d) // or, when that is before the start of the ring, a span later
			taps[j] = int32(uint32(p.from.at) + min(d, d+span))
		}
		for j := len(p.taps); j < len(at); j++ {
			if at[j] = at[j-1]; p.with != nil {
				at[j] = int32(p.with.tile(i))
			}
		}
	}
}

func (p *product) run(memory *memory, index int) {
	if p.from.back > 0 {
		p.from.join(memory, index)
	}
	at := &p.at[index*p.runs]
	if p.dot {
		dots(&memory.numbers[p.to.tile(index)], p.to.step, &memory.numbers[0], at, &p.shape[0], len(p.shape), &memory.weights[p.weights], &memory.weights[p.biases])
		return
	}
	ahead := at
	if p.next != nil {
		ahead = &p.next.at[index*p.next.runs]
	}
	var output, carry, sum *float32
	outputStep, carryStep := 0, 0
	if p.to != nil {
		output, outputStep = &memory.numbers[p.to.tile(index)], p.to.step
	}
	if p.carry != nil {
		carry, carryStep = &memory.numbers[p.carry.tile(index)], p.carry.step
	}
	if p.sum != nil {
		sum = &memory.numbers[p.sum.tile(index)]
	}
	multiplyTile(output, outputStep, carry, carryStep, &memory.numbers[0], at, ahead, &p.shape[0], len(p.shape), &memory.weights[p.weights], &memory.weights[p.biases], p.rows, sum, p.constants, p.tanh)
}

// taps are those of a convolution of so many frames, the oldest first.
func taps(kernel, dilation int) []int {
	all := make([]int, kernel)
	for i := range all {
		all[i] = (kernel - 1 - i) * dilation
	}
	return all
}

// shared finds weights by a hash, as long as a model has them.
var shared struct {
	sync.Mutex
	seed    maphash.Seed
	weights map[uint64]weak.Pointer[float32]
}

// share returns weights that are the same: those of another model, if one
// has them already.
func share(weights []float32) []float32 {
	if len(weights) == 0 {
		return weights
	}
	weights = slices.Clip(slices.Clone(weights))
	shared.Lock()
	defer shared.Unlock()
	if shared.weights == nil {
		shared.weights, shared.seed = map[uint64]weak.Pointer[float32]{}, maphash.MakeSeed()
	}
	for key, known := range shared.weights {
		if known.Value() == nil {
			delete(shared.weights, key)
		}
	}
	// the length is part of the key, so what is found is as long
	key := maphash.Bytes(shared.seed, unsafe.Slice((*byte)(unsafe.Pointer(&weights[0])), 4*len(weights)))
	key = key&^(1<<24-1) | uint64(len(weights))&(1<<24-1)
	if known := shared.weights[key].Value(); known != nil && len(weights) < 1<<24 {
		if same := unsafe.Slice(known, len(weights)); slices.Equal(same, weights) {
			return same
		}
	}
	shared.weights[key] = weak.Make(&weights[0])
	return weights
}
