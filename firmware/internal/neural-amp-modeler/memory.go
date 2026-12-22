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
	f        []float32 // made when all lines are known
	size     int       // of f
	w        []float32 // the weights and biases of the products
	lines    []*line
	products []*product
}

// line is rows of a signal over time, the rows of a frame next to each other,
// step numbers from those of the next frame. It is a ring of span frames when it keeps back frames of the past, and a
// tile longer, where its start is once more: so any tile is in one piece.
type line struct {
	at, rows, step, back, span, pos int
	steady                          []float32
}

func (m *memory) line(rows, back int) *line {
	if rows < 1 || back < 0 || back > most || rows > most/(back+MaxFrames+3) {
		panic(errTooBig)
	}
	// the kernels write four rows at a time, so up to three frames too far
	l := &line{at: m.size, rows: rows, step: rows, back: back, span: back + MaxFrames + 3, steady: make([]float32, rows)}
	if back < 64 || rows > 4 {
		l.step = (rows + 3) &^ 3 // what a kernel has just written is quicker to read in whole fours
	}
	size := l.span * l.step
	if back > 0 {
		size += tile * l.step
	}
	if m.size+size > most {
		panic(errTooBig)
	}
	m.size += size + 4
	m.lines = append(m.lines, l)
	return l
}

// tile returns where tile i of the block is.
func (l *line) tile(i int) int {
	p := l.pos + i*tile
	if p >= l.span {
		p -= l.span
	}
	return l.at + p*l.step
}

// frames returns tile i of the block.
func (l *line) frames(m *memory, i int) []float32 {
	at := l.tile(i)
	return m.f[at : at+tile*l.step]
}

// weave puts in a block of rows of x, which are xs apart.
func (l *line) weave(m *memory, x []float32, xs, frames int) {
	for i := 0; i*tile < frames; i++ {
		y := l.frames(m, i)
		clear(y)
		for r := range l.rows {
			for t, v := range x[r*xs+i*tile : r*xs+min((i+1)*tile, frames)] {
				y[t*l.step+r] = v
			}
		}
	}
}

// join keeps the start of the ring and its copy after the end the same, once
// tile i is written.
func (l *line) join(m *memory, i int) {
	at := l.tile(i)
	start, end := m.f[l.at:l.at+tile*l.step], m.f[l.at+l.span*l.step:][:tile*l.step]
	if p := at - l.at; p < len(start) {
		copy(end[p:], start[p:])
	} else if p += tile*l.step - l.span*l.step; p > 0 {
		copy(start[:p], end)
	}
}

// advance moves every line on by frames.
func (m *memory) advance(frames int) {
	for _, l := range m.lines {
		if l.back > 0 {
			if l.pos += frames; l.pos >= l.span {
				l.pos -= l.span
			}
		}
	}
}

// still fills the past of the lines with their first frame, in which steps of
// the network left something new.
func (m *memory) still() {
	for _, l := range m.lines {
		if now := m.f[l.at : l.at+l.rows]; !slices.Equal(now, l.steady) {
			copy(l.steady, now)
			l.fill(m)
		}
	}
}

func (l *line) fill(m *memory) {
	past := m.f[l.at+(l.span-l.back)*l.step:][:l.back*l.step]
	copy(past, l.steady)
	for n := l.step; n < len(past); n *= 2 {
		copy(past[n:], past[:n])
	}
}

// reset brings back the state that still left.
func (m *memory) reset() {
	for _, l := range m.lines {
		l.pos = 0
		l.fill(m)
	}
}

// product is y = W·x + b (+ c), done by the kernel gemm. x is n rows of a
// line at each of its taps, which are frames before now, and then the rows of
// another line, if there is one.
type product struct {
	y, c, from, with *line
	rows, n          int
	taps             []int32 // times the step of the line

	w, b  int
	shape []run
	runs  int     // what the kernel reads for a tile, and
	at    []int32 // where, for each tile of the block
	next  *product
	dot   bool // it is done by dots

	sum   *line // for a whole layer, as gemm does it
	slope float32
}

// run is rows of a line over a tile: how many, and the bytes between frames.
type run struct{ stride, n int32 }

// product makes a product with weights from input i at tap t to row r, those
// of the other line, and biases, which may be nil.
func (m *memory) product(p product, taps []int, w, with func(r, i, t int) float32, b func(r int) float32) *product {
	for _, d := range taps {
		p.taps = append(p.taps, int32(d*p.from.step))
		p.shape = append(p.shape, run{int32(4 * p.from.step), int32(p.n)})
	}
	if p.with != nil {
		p.shape = append(p.shape, run{int32(4 * p.with.step), int32(p.with.rows)})
	}
	p.runs = len(p.shape)
	p.dot = p.rows == 1 && p.c == nil && p.sum == nil
	p.b, p.w = m.pack(p.rows, p.dot, p.shape, func(r, i, j int) float32 {
		if j < len(taps) {
			return w(r, i, j)
		}
		return with(r, i, 0)
	}, b)
	m.products = append(m.products, &p)
	return &p
}

// pack puts biases and weights in the order of gemm, or of dots, and says where.
func (m *memory) pack(rows int, dot bool, shape []run, w func(r, i, j int) float32, b func(r int) float32) (int, int) {
	biases := len(m.w)
	inputs := 1
	for _, s := range shape {
		inputs += int(s.n)
	}
	if len(m.w)+rows*inputs > mostWeights {
		panic(errTooBig)
	}
	for r := range (rows + 3) &^ 3 {
		if r < rows && b != nil {
			m.w = append(m.w, b(r))
		} else {
			m.w = append(m.w, 0)
		}
	}
	weights := len(m.w)
	if dot {
		for j, s := range shape {
			for i := range int(s.n+3) &^ 3 {
				if i < int(s.n) {
					m.w = append(m.w, w(0, i, j))
				} else {
					m.w = append(m.w, 0)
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
		for j, s := range shape {
			for i := range int(s.n) {
				for r := from; r < from+wide; r++ {
					if r < rows {
						m.w = append(m.w, w(r, i, j))
					} else {
						m.w = append(m.w, 0)
					}
				}
			}
		}
	}
	return biases, weights
}

// follow tells that q comes after p: then p fetches what q reads into the
// cache on its way.
func (p *product) follow(q *product) {
	p.next = q
	q.runs = max(q.runs, len(p.shape))
}

// ready ends the making of the network.
func (m *memory) ready() {
	m.w = share(append(m.w, 0, 0, 0, 0)) // for the kernel to read four at a time
	m.f = gentle.Make[float32](m.size)
	for _, p := range m.products {
		p.at = make([]int32, MaxFrames/tile*p.runs)
		p.locate(MaxFrames / tile)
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

func (p *product) run(m *memory, i int) {
	if p.from.back > 0 {
		p.from.join(m, i)
	}
	at := &p.at[i*p.runs]
	if p.dot {
		dots(&m.f[p.y.tile(i)], p.y.step, &m.f[0], at, &p.shape[0], len(p.shape), &m.w[p.w], &m.w[p.b])
		return
	}
	ahead := at
	if p.next != nil {
		ahead = &p.next.at[i*p.next.runs]
	}
	var y, c, sum *float32
	ys, cs := 0, 0
	if p.y != nil {
		y, ys = &m.f[p.y.tile(i)], p.y.step
	}
	if p.c != nil {
		c, cs = &m.f[p.c.tile(i)], p.c.step
	}
	if p.sum != nil {
		sum = &m.f[p.sum.tile(i)]
	}
	gemm(y, ys, c, cs, &m.f[0], at, ahead, &p.shape[0], len(p.shape), &m.w[p.w], &m.w[p.b], p.rows, sum, p.slope)
}

// taps are those of a convolution of k frames, the oldest first.
func taps(k, dilation int) []int {
	t := make([]int, k)
	for i := range t {
		t[i] = (k - 1 - i) * dilation
	}
	return t
}

// shared finds weights by a hash, as long as a model has them.
var shared struct {
	sync.Mutex
	seed maphash.Seed
	w    map[uint64]weak.Pointer[float32]
}

// share returns weights that are the same as w: those of another model, if one
// has them already.
func share(w []float32) []float32 {
	if len(w) == 0 {
		return w
	}
	w = slices.Clip(slices.Clone(w))
	shared.Lock()
	defer shared.Unlock()
	if shared.w == nil {
		shared.w, shared.seed = map[uint64]weak.Pointer[float32]{}, maphash.MakeSeed()
	}
	for key, p := range shared.w {
		if p.Value() == nil {
			delete(shared.w, key)
		}
	}
	// the length is part of the key, so what is found is as long
	key := maphash.Bytes(shared.seed, unsafe.Slice((*byte)(unsafe.Pointer(&w[0])), 4*len(w)))
	key = key&^(1<<24-1) | uint64(len(w))&(1<<24-1)
	if p := shared.w[key].Value(); p != nil && len(w) < 1<<24 {
		if same := unsafe.Slice(p, len(w)); slices.Equal(same, w) {
			return same
		}
	}
	shared.w[key] = weak.Make(&w[0])
	return w
}
