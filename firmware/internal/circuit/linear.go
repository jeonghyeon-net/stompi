package circuit

import (
	"cmp"
	"math"
	"math/cmplx"
	"slices"
	"sync/atomic"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

const (
	middling = 2 * math.Pi * 700 // radians a second, in the middle of the circle on which roots are looked for
	far      = 2 * math.Pi * 2e5 // a root from here on changes nothing
)

// A Filter plays a circuit that does not bend as sections, at one step a frame. Its amplifiers are parts E with a gain
// of a million.
type Filter struct {
	name     string
	network  *network
	sections []*signal.Section
	now, to  []signal.Curve
	places   []float32 // of the knobs
	busy     atomic.Bool
}

// NewFilter takes a design, NAME.net.
func NewFilter(name string) *Filter { return &Filter{name: name} }

func (f *Filter) turn() {
	copy(f.to, f.network.curves(double(f.places)))
	f.busy.Store(false)
}

// Process plays samples through the circuit, with its knobs as a Voice has them.
func (f *Filter) Process(samples []float32, places ...float32) {
	if f.sections == nil {
		turners()
		if f.places = slices.Clone(places); f.network == nil {
			f.network = design(f.name)
		}
		f.to = f.network.curves(double(places))
		f.now = slices.Clone(f.to)
		for range f.now {
			f.sections = append(f.sections, &signal.Section{})
		}
		for i, curve := range f.now {
			f.sections[i].Set(curve)
		}
	}
	if !f.busy.Load() {
		part := min(float32(len(samples))/128, 1)
		for i, section := range f.sections {
			for j := range f.now[i] {
				f.now[i][j] += part * (f.to[i][j] - f.now[i][j])
			}
			section.Move(f.now[i], len(samples))
		}
		ask(f, f.places, places, &f.busy)
	}
	signal.Filter(samples, f.sections...)
}

// curves makes a section of every two states, whose roots stand where those of the circuit do, and one more for what is
// then missing in the highs.
func (c *network) curves(knobs []float64) []signal.Curve {
	n := c.solve(middling/2, knobs)
	answer := func(s complex128) complex128 {
		inverse := n.inverse(len(c.states), 1, (middling+s)/(middling-s))
		return 1 / inverse[len(inverse)-1]
	}
	poles, zeros := n.roots(len(c.states), 0), n.roots(len(c.states), 1)
	for i := len(poles) - 1; i >= 0; i-- { // what no sound reaches, as in a supply
		if j := slices.IndexFunc(zeros, func(zero complex128) bool { return cmplx.Abs(zero-poles[i]) < 1e-6*cmplx.Abs(poles[i]) }); j >= 0 {
			poles, zeros = slices.Delete(poles, i, i+1), slices.Delete(zeros, j, j+1)
		}
	}
	for ; len(zeros) < len(poles)+len(poles)%2; zeros = append(zeros, -far) {
		if len(poles)%2 > 0 {
			poles = append(poles, -far)
		}
	}
	below, above := pairs(poles), pairs(zeros)
	for i := range below {
		for j := i + 1; j < len(below); j++ { // the zeros that are nearest
			if below[i].apart(above[j])+below[j].apart(above[i]) < below[i].apart(above[i])+below[j].apart(above[j]) {
				above[i], above[j] = above[j], above[i]
			}
		}
	}
	const point = middling / 3 // where there is no root
	gain := real(answer(point))
	of := func(tangent complex128) complex128 {
		product := complex(gain, 0)
		for i := range below {
			product *= above[i].at(tangent) / below[i].at(tangent)
		}
		return product
	}
	for i := range below {
		gain *= real(below[i].at(point)/above[i].at(point)) * above[i].turn() / below[i].turn()
	}
	missing := func(angle float64) float64 {
		part := cmplx.Abs(answer(complex(0, 2*signal.Rate*angle)) / of(complex(0, math.Tan(angle))))
		return part * part
	}
	half, most := missing(math.Pi/4), missing(math.Pi/2)
	slope := 0.0
	if math.Abs(most-half) > 1e-6 {
		slope = min(max((half-1)/(most-half), 0), 100)
	}
	curves := make([]signal.Curve, (len(c.states)+3)/2)
	for i := range curves {
		curves[i] = signal.Curve{1}
		if i < len(below) {
			a, b := above[i].polynomial(), below[i].polynomial()
			if lows := a[0] / b[0]; lows != 0 { // each leaves them as they are, so that nothing jumps when roots change places
				a[0], a[1], a[2], gain = a[0]/lows, a[1]/lows, a[2]/lows, gain*lows
			}
			curves[i] = signal.Fraction(a, b)
		}
	}
	up, down := math.Sqrt(slope*most), math.Sqrt(slope)
	curves[len(curves)-1] = signal.Curve{float32(gain)}
	if slope > 0 {
		curves[len(curves)-1] = signal.Fraction([3]float64{gain, gain * (1 + up), gain * up}, [3]float64{1, 1 + down, down})
	}
	return curves
}

// inverse of what a turn by z leaves of the states, bordered by the input and the output if wanted.
func (n *numbers) inverse(states, border int, z complex128) []complex128 {
	size := states + border
	cells := make([]complex128, 2*size*size)
	for r := range size {
		row := cells[2*size*r:][:2*size]
		row[size+r] = 1
		sign := complex128(-1)
		from := n.row(r) // the output comes right behind the states where nothing bends
		if r == states {
			sign = 1
		} else {
			row[r] = z
		}
		for s := range states {
			row[s] += sign * complex(from[s], 0)
		}
		if border > 0 {
			row[states] = sign * complex(from[states], 0)
		}
	}
	eliminate(cells, size, 2*size)
	out := make([]complex128, 0, size*size)
	for r := range size {
		out = append(out, cells[2*size*r+size:][:size]...)
	}
	return out
}

// roots are the poles of the circuit, or the zeros of the bordered one, in radians a second, found all at once after
// Oliver Aberth, "Iteration methods for finding all zeros of a polynomial simultaneously" (1973).
func (n *numbers) roots(states, border int) []complex128 {
	at := make([]complex128, states)
	for i := range at {
		at[i] = cmplx.Rect(.8, .4+2*math.Pi*float64(i)/float64(states))
	}
	for range 200 {
		most := 0.0
		for i := range at {
			var trace, others complex128
			inverse := n.inverse(states, border, at[i])
			for s := range states {
				trace += inverse[s*(states+border+1)]
			}
			for j := range at {
				if j != i {
					others += 1 / (at[i] - at[j])
				}
			}
			if move := 1 / (trace - others); !cmplx.IsNaN(move) && !cmplx.IsInf(move) {
				at[i] -= move
				most = max(most, cmplx.Abs(move))
			}
		}
		if most < 1e-13 {
			break
		}
	}
	var out []complex128
	for _, z := range at {
		if s := middling * (z - 1) / (z + 1); border > 0 && cmplx.Abs(s) < 1 { // a capacitor in the way, or several
			out = append(out, 0)
		} else if cmplx.Abs(s) < far {
			out = append(out, s)
		}
	}
	return out
}

// A pair of roots is real or one of each other's mirror, the slower first.
type pair [2]complex128

func pairs(roots []complex128) (out []pair) {
	var single []complex128
	for _, s := range roots {
		if math.Abs(imag(s)) <= 1e-6*cmplx.Abs(s) {
			single = append(single, complex(real(s), 0))
		} else if imag(s) > 0 {
			out = append(out, pair{s, cmplx.Conj(s)})
		}
	}
	slices.SortFunc(single, func(a, b complex128) int { return cmp.Compare(cmplx.Abs(a), cmplx.Abs(b)) })
	for ; len(single) > 1; single = single[2:] {
		out = append(out, pair{single[0], single[1]})
	}
	slices.SortFunc(out, func(a, b pair) int { return cmp.Compare(cmplx.Abs(a[0]*a[1]), cmplx.Abs(b[0]*b[1])) })
	return out
}

func (p pair) polynomial() [3]float64 {
	return [3]float64{real(p[0] * p[1]), -real(p[0] + p[1]), 1}
}

func (p pair) at(s complex128) complex128 { return (s - p[0]) * (s - p[1]) }

// turn takes the roots to where they stand for a rate of frames, and returns by how much that divides the lows.
func (p *pair) turn() float64 {
	part := complex(1, 0)
	for i, s := range p {
		if p[i] = cmplx.Tanh(s / (2 * signal.Rate)); s != 0 {
			part *= s / p[i]
		} else {
			part *= 2 * signal.Rate
		}
	}
	return real(part)
}

// apart is by how many octaves, of each.
func (p pair) apart(other pair) (sum float64) {
	for i := range p {
		sum += math.Abs(math.Log2((cmplx.Abs(p[i]) + 1) / (cmplx.Abs(other[i]) + 1)))
	}
	return sum
}
