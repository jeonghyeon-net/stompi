package signal

import (
	"runtime"
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
)

// Convolver runs a sound through an impulse response of any length, such as of
// a cabinet or a hall, with no delay. The first taps are a plain filter; the
// rest goes through partitions which grow along the response (Gardner,
// "Efficient convolution without input-output delay", JAES 43(3), 1995), as
// overlap-save with the spectra of the past in a delay line. A partition of n
// frames starts 2n into the response or later, so it has the time of n frames
// for its work, which is spread evenly over them. What comes out does not
// depend on how many frames Process takes at a time.
type Convolver struct {
	response *Response // what is, or will be, played
	head     [2][]float32
	fade     int // frames into the change from head[0] to head[1]
	past     []float32
	at       int // in past
	fill     int // frames into a partition of the smallest size
	levels   []*level
	out      [smallest]float32
}

const (
	smallest = 64           // the frames of the smallest partitions
	headTaps = 2 * smallest // of the plain filter
	largest  = 16384
	change   = 512 // the frames that a fade to another response takes at least
)

// Plan is how responses are cut up.
type Plan struct {
	sizes []size
	least int // taps that the past is always kept for
}

// size is partitions of n frames, the first of them 2n into the response.
type size struct{ n, parts int }

// Response is an impulse response made ready for any number of convolvers.
type Response struct {
	sizes  []size // with as many partitions as it needs of the past
	head   []float32
	levels [][]float32 // the spectra of its partitions, sixteen bins of each after another
}

// NewPlan finds the cheapest partitions for responses of up to room taps, and
// often of up to least. Going to a longer one than that, the sound from longer
// ago than was kept is missing.
func NewPlan(least, room int) Plan { return Plan{cut(room, smallest).sizes, least} }

// NewConvolver makes a convolver that plays a response.
func NewConvolver(r *Response) *Convolver {
	c := &Convolver{response: r, past: make([]float32, headTaps+1024), at: headTaps}
	c.head[0] = r.head
	for i, past := range r.Past(nil) {
		c.levels = append(c.levels, newLevel(r.sizes[i], past, r.levels[i]))
	}
	return c
}

// Past makes room for the spectra of the past that a response needs, where the
// one before it needs more or less.
func (r *Response) Past(before *Response) [][]float32 {
	all := make([][]float32, len(r.sizes))
	for i, s := range r.sizes {
		if before == nil || before.sizes[i] != s {
			all[i] = gentle.Make[float32](s.parts * 2 * s.n)
		}
	}
	return all
}

// needed is the partitions of the past for a response of some taps, in quarters
// of them all, so that a slightly longer one finds its room.
func (p Plan) needed(taps int) []size {
	all := slices.Clone(p.sizes)
	for i, s := range all {
		quarter := (s.parts + 3) / 4
		parts := (s.partsOf(max(taps, p.least)) + quarter - 1) / quarter * quarter
		all[i].parts = min(max(parts, 1), s.parts)
	}
	return all
}

// partsOf is how many of the partitions a response of some taps fills.
func (s size) partsOf(taps int) int { return min(max(taps-s.n-1, 0)/s.n, s.parts) }

// Size returns the bytes of a response of some taps, those that each convolver
// of it has for itself, and how many of both it goes through in frames.
func (p Plan) Size(taps, frames int) (response, own, streamed int) {
	for i, s := range p.needed(taps) {
		parts := p.sizes[i].partsOf(taps)
		response += parts * 8 * s.n
		own += (s.parts + 8) * 8 * s.n
		// the products, two FFTs whose passes read and write, and what is around them
		around := (4*passes(2*s.n) + 4) * 8 * s.n
		streamed += (2*parts*8*s.n + around) * min(frames, s.n) / s.n
	}
	return response, own, streamed
}

type division struct {
	sizes []size
	cost  int
}

// cut finds the cheapest partitions for a response, from those of n frames
// on.
func cut(taps, n int) (best division) {
	if taps <= 2*n {
		return best
	}
	cost := func(parts int) int { return 6*(2*passes(2*n)+3) + parts }
	parts := (taps - n - 1) / n
	best = division{[]size{{n, parts}}, cost(parts)}
	for next := 2 * n; next <= largest && 2*next < taps; next *= 2 {
		rest := cut(taps, next)
		parts := 2*next/n - 2
		if c := cost(parts) + rest.cost; c < best.cost {
			best = division{append([]size{{n, parts}}, rest.sizes...), c}
		}
	}
	return best
}

// Prepare makes a response ready. It may take a while, outside of the audio
// loop.
func (p Plan) Prepare(ir []float32) *Response {
	r := &Response{sizes: p.needed(len(ir)), head: make([]float32, headTaps)}
	copy(r.head, ir)
	for _, s := range p.sizes {
		n := 2 * s.n
		rest := ir[min(len(ir), n):]
		parts := s.partsOf(len(ir))
		h := gentle.Make[float32](parts * n)
		fft, frame, spectrum := NewFFT(n), make([]float32, n), make([]float32, n)
		for p := range parts {
			clear(frame)
			for i, v := range rest[p*s.n : min(len(rest), (p+1)*s.n)] {
				frame[i] = v / float32(n) // the inverse FFT makes it n times as loud
			}
			fft.Forward(spectrum, frame)
			for b := 0; b < n; b += 32 {
				copy(h[b*parts+p*32:], spectrum[b:b+32])
			}
			runtime.Gosched()
		}
		r.levels = append(r.levels, h)
	}
	return r
}

// Use goes over to another response of the same plan, with the Past that it
// needs after the last one, while the sound rings on: each partition fades to
// the new one as its turn comes.
func (c *Convolver) Use(r *Response, past [][]float32) {
	c.response = r
	for i, room := range past {
		if room != nil {
			c.levels[i].wanted = room
		}
	}
}

// Process convolves x in place.
func (c *Convolver) Process(x []float32) {
	for len(x) > 0 {
		m := min(len(x), smallest-c.fill)
		chunk := x[:m]
		x = x[m:]
		if c.at+m > len(c.past) {
			copy(c.past, c.past[c.at-headTaps:c.at])
			c.at = headTaps
		}
		copy(c.past[c.at:], chunk)
		for _, l := range c.levels {
			l.write(chunk)
		}
		out := c.out[:m]
		clear(out)
		fir(&out[0], &c.past[c.at], &c.head[0][0], m, headTaps)
		if c.head[1] == nil && &c.head[0][0] != &c.response.head[0] {
			c.head[1], c.fade = c.response.head, 0
		}
		if c.head[1] != nil {
			var to [smallest]float32
			fir(&to[0], &c.past[c.at], &c.head[1][0], m, headTaps)
			for i, v := range out {
				c.fade = min(c.fade+1, change)
				out[i] = v + (to[i]-v)*float32(c.fade)/change
			}
			if c.fade == change {
				c.head[0], c.head[1] = c.head[1], nil
			}
		}
		c.at += m
		for i, l := range c.levels {
			l.play(out)
			if l.fill == l.n {
				l.next(c.response.levels[i])
			}
		}
		copy(chunk, out)
		c.fill = (c.fill + m) % smallest
	}
}

// level is the partitions of one size.
type level struct {
	size
	fft      *FFT
	past     []float32    // the spectra of the last parts blocks, kept as those of a Response
	at       int          // the newest of them
	wanted   []float32    // the room to keep them in from when it can be
	before   []float32    // the room they were in, while they move from it
	start    int          // the newest in there
	frames   [3][]float32 // the block before and the one coming in; the next one; the one in work
	now      int          // which of frames comes in
	fill     int          // frames of it
	spectrum []float32
	from, to []float32    // the response in work, and the one it fades to or nil
	making   [2][]float32 // what comes of each, for the block after this
	playing  [2][]float32 // what comes out now
	fades    [2]int       // how many blocks of a fade making and playing are, or 0
	step     int          // of the work
	unit     int          // of the step
	done     int          // what the work has cost
	total    int
}

func newLevel(s size, past, h []float32) *level {
	n := 2 * s.n
	l := &level{size: s, fft: NewFFT(n), past: past, wanted: past, spectrum: make([]float32, n), from: h}
	for i := range l.frames {
		l.frames[i] = make([]float32, n)
	}
	for i := range l.making {
		l.making[i], l.playing[i] = make([]float32, s.n), make([]float32, s.n)
	}
	return l
}

func (l *level) write(x []float32) {
	copy(l.frames[l.now][l.n+l.fill:], x)
	copy(l.frames[(l.now+1)%3][l.fill:], x)
}

// play adds what comes out to y, and does as much of the work as the frames
// give time for.
func (l *level) play(y []float32) {
	a, b := l.playing[0][l.fill:], l.playing[1][l.fill:]
	if l.fades[1] > 0 {
		at, scale := (l.fades[1]-1)*l.n+l.fill, 1/float32(max(l.n, change))
		for i := range y {
			y[i] += a[i] + (b[i]-a[i])*float32(at+i)*scale
		}
	} else {
		accumulate(&y[0], &a[0], len(y))
	}
	l.fill += len(y)
	l.work(l.total * l.fill / l.n)
}

// next starts on the block that has come in, towards a response.
func (l *level) next(h []float32) {
	l.making, l.playing = l.playing, l.making
	l.fades[1] = l.fades[0]
	if l.fades[0]*l.n >= change {
		l.from, l.fades[0] = l.to, 0
	}
	if l.fades[0] > 0 {
		l.fades[0]++
	} else if len(h) != len(l.from) || len(h) > 0 && &h[0] != &l.from[0] {
		l.to, l.fades[0] = h, 1
	}
	l.now, l.fill = (l.now+1)%3, 0
	l.at = (l.at + l.parts - 1) % l.parts
	l.before = nil
	// less room has to wait until nothing longer plays
	if more := len(l.wanted) - len(l.past); more > 0 || more < 0 && l.fades[0] == 0 {
		l.before, l.start = l.past, l.at
		l.past, l.at, l.parts = l.wanted, 0, len(l.wanted)/(2*l.n)
	}
	l.step, l.unit, l.done, l.total = 0, 0, 0, 0
	for i := range l.steps() {
		l.total += l.cost(i) * l.fft.units
	}
}

// The work is the FFT of the block, its passes and its last part, and then,
// for each response, the sum of the products, the inverse FFT and the copy of
// what it makes.
func (l *level) steps() int {
	each := l.fft.passes() + 3
	if l.fades[0] > 0 {
		return l.fft.passes() + 1 + 2*each
	}
	return l.fft.passes() + 1 + each
}

// kind tells which response a step is for and its place among the steps of it.
func (l *level) kind(step int) (side, i int, h []float32) {
	step -= l.fft.passes() + 1
	each := l.fft.passes() + 3
	if step < each {
		return 0, step, l.from
	}
	return 1, step - each, l.to
}

// cost is roughly what a unit of a step takes: the product with a partition
// is 1.
func (l *level) cost(step int) int {
	passes := l.fft.passes()
	if step < passes {
		return 3
	}
	if step == passes {
		return 6 + len(l.before)/(4*l.n)
	}
	_, i, h := l.kind(step)
	switch {
	case i == 0:
		return 1 + len(h)/(2*l.n)
	case len(h) == 0:
		return 0
	case i == 1:
		return 4
	case i == passes+2:
		return 1
	}
	return 3
}

func (l *level) work(target int) {
	units := l.fft.units
	for l.done < target {
		cost := l.cost(l.step)
		n := min(((target-l.done)/max(cost, 1)+8)&^7, units-l.unit)
		if cost > 0 {
			l.run(l.unit, l.unit+n)
		} else {
			n = units
		}
		l.done += n * cost
		if l.unit += n; l.unit == units {
			l.step++
			l.unit = 0
		}
	}
}

// run does units from to to of a step.
func (l *level) run(from, to int) {
	f, passes := l.fft, l.fft.passes()
	block := l.frames[(l.now+2)%3]
	switch {
	case l.step < passes:
		f.pass(l.step, block, from, to)
		return
	case l.step == passes:
		f.part(l.spectrum, from, to)
		for b := from * 8; b < to*8; b += 32 {
			if l.before != nil {
				l.move(b)
			}
			copy(l.past[b*l.parts+l.at*32:], l.spectrum[b:b+32])
		}
		return
	}
	side, i, h := l.kind(l.step)
	switch parts := len(h) / (2 * l.n); {
	case parts == 0:
		clear(l.making[side][from*4 : to*4])
	case i == 0:
		at := from * 8
		multiply(&l.spectrum[at], &l.past[at*l.parts], &h[at*parts], (to-from)/4, l.parts, l.at, parts)
		if from == 0 {
			// bin 0 holds two real bins, which multiply takes for a complex one
			var low, top float32
			for p := range parts {
				x := l.past[(l.at+p)%l.parts*32:]
				low += x[0] * h[p*32]
				top += x[4] * h[p*32+4]
			}
			l.spectrum[0], l.spectrum[4] = low, top
		}
	case i == 1:
		f.join(l.spectrum, from, to)
	case i < passes+2:
		f.pass(i-2, f.work[0], from, to)
	default:
		// the first half is of the block before
		if from = max(from, f.units/2); from < to {
			swap(&l.making[side][8*from-l.n], &f.result()[8*from], to-from)
		}
	}
}

// move copies sixteen bins of the past from the room before, but for the newest,
// which is still to come. In more room the oldest come in quieter, or what a late
// tap makes of them would start with a click.
func (l *level) move(b int) {
	parts := len(l.before) / (2 * l.n)
	quieter := min(16, parts)
	if l.parts <= parts {
		quieter = 0
	}
	for i := 1; i < min(parts, l.parts); i++ {
		to := l.past[b*l.parts+i*32:][:32]
		copy(to, l.before[b*parts+(l.start+i)%parts*32:])
		if left := parts - i; left < quieter {
			for bin := range to {
				to[bin] *= float32(left) / float32(quieter)
			}
		}
	}
}

// These are in convolver_arm64.s.

// multiply puts the products of parts spectra in x and in h, added up, in sum,
// for blocks of sixteen bins. x is a ring of room spectra which starts at at.
//
//go:noescape
func multiply(sum, x, h *float32, blocks, room, at, parts int)

// fir adds x through a filter to n frames of y: y[t] += h[k]·x[t-k].
//
//go:noescape
func fir(y, x, h *float32, n, taps int)

// accumulate adds n frames of x to y.
//
//go:noescape
func accumulate(y, x *float32, n int)

// dot returns the sum of the products of n frames, a multiple of 4.
//
//go:noescape
func dot(x, h *float32, n int) float32
