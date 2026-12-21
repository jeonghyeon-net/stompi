package nam

// MaxFrames is the most frames that Process takes at a time.
const MaxFrames = 256

// span is the frames that lines hold beyond what they look back on; when
// they are full, what they look back on moves to their start.
const span = 2 * (MaxFrames + tile)

// width is the frames of a row of scratch, which holds one block.
const width = MaxFrames + tile

// memory holds the numbers of a network: lines, which keep the past of a
// signal, and scratch, which is used within a block. Rows go in fours, as
// the kernels take them.
type memory struct {
	f     []float32
	pos   int // frame 0 of the block in every line
	lines []*line
}

// line is rows of a signal over time: frame t of the block in row r is at
// f[at+r*stride+pos+t], and back frames before it are kept.
type line struct {
	at, rows, stride, back int
	steady                 []float32
}

func groups(rows int) int { return (rows + 3) / 4 }

func (m *memory) grow(n int) int {
	at := len(m.f)
	m.f = append(m.f, make([]float32, n)...)
	return at
}

func (m *memory) line(rows, back int) *line {
	l := &line{rows: rows, back: back, stride: back + span, steady: make([]float32, rows)}
	l.at = m.grow(groups(rows)*4*l.stride) + back
	m.lines = append(m.lines, l)
	return l
}

// scratch returns rows of scratch, width apart.
func (m *memory) scratch(rows int) int { return m.grow(groups(rows) * 4 * width) }

// begin makes room for n frames in every line.
func (m *memory) begin(n int) {
	if m.pos+n <= span {
		return
	}
	for _, l := range m.lines {
		for r := range l.rows {
			row := l.at + r*l.stride
			copy(m.f[row-l.back:row], m.f[row+m.pos-l.back:row+m.pos])
		}
	}
	m.pos = 0
}

// settle takes the last frame of each line as the state of silence, which
// reset brings back.
func (m *memory) settle() {
	for _, l := range m.lines {
		for r := range l.rows {
			l.steady[r] = m.f[l.at+r*l.stride+m.pos-1]
		}
	}
}

func (m *memory) reset() {
	for _, l := range m.lines {
		for r := range l.rows {
			row := l.at + r*l.stride + m.pos
			s := m.f[row-l.back : row]
			for i := range s {
				s[i] = l.steady[r]
			}
		}
	}
}

// place is where rows are: in a line, which moves with pos, or in scratch.
type place struct {
	at, stride int
	moves      bool
}

func (l *line) place() place { return place{l.at, l.stride, true} }

func scratchPlace(at int) place { return place{at, width, false} }

func (p place) offset(m *memory) int {
	if p.moves {
		return p.at + m.pos
	}
	return p.at
}

// row returns frames 0 to n of a row.
func (p place) row(m *memory, r, n int) []float32 {
	at := p.offset(m) + r*p.stride
	return m.f[at : at+n]
}

// source is a row as the kernel reads it, from frames ago.
func (p place) source(r, ago int) int { return p.at + r*p.stride - ago }

// product is y = W·sources + b (+ c), done by the kernel gemm.
type product struct {
	y, c   place
	add    bool
	moves  bool // the sources are in lines
	src    []int
	w, b   []float32
	groups int
}

// newProduct packs weights w[r][j] and biases b[r], which may be nil, for
// rows of y from sources that are all in lines or all in scratch.
func newProduct(y place, rows int, src []int, moves bool, w func(r, j int) float32, b func(r int) float32) *product {
	p := &product{y: y, moves: moves, src: src, groups: groups(rows)}
	p.w = make([]float32, p.groups*4*len(src))
	p.b = make([]float32, p.groups*4)
	for r := range rows {
		for j := range src {
			p.w[((r/4)*len(src)+j)*4+r%4] = w(r, j)
		}
		if b != nil {
			p.b[r] = b(r)
		}
	}
	return p
}

func (p *product) run(m *memory, tiles int) {
	base, c := 0, -1
	if p.moves {
		base = m.pos
	}
	if p.add {
		c = p.c.offset(m)
	}
	mul(m.f, p.y.offset(m), p.y.stride, c, p.c.stride, base, p.src, p.w, p.b, p.groups, tiles)
}
