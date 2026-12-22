package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

// slab is how many frames the reverbs work on at a time. No loop in them is
// shorter, so each step runs over a whole block at once, which is what makes
// them cheap.
const slab = 32

// A tank is what rings in a reverb: eight lines that feed each other through
// a Hadamard matrix, after Signalsmith Audio's "Let's Write A Reverb" (MIT):
// https://signalsmith-audio.co.uk/writing/2021/lets-write-a-reverb/
// An allpass in each line makes the echoes dense soon. The left side goes in
// and comes out at the even lines, the right side at the odd ones.
type tank struct {
	lines   [8]*dsp.Ring
	smears  [8]*dsp.Ring
	lengths [8]float32 // frames, at a size of 1
	at      [8]float32 // frames, of the lines as they move
	smear   [8]int
	size    float32
	sweep   float32
	bright  [8]float32 // the damping filters
	low     [8]float32
	y       [8][slab]float32 // what comes out of the lines
	n       int
	tuning
	level  float32
	louder float32 // a frame
	swirl  swirl
}

// tuning is what the knobs make of a tank.
type tuning struct {
	size  float32 // times the lengths of its lines, up to 1
	decay float32 // seconds to fall by 60 dB
	bass  float32 // times the decay that the lows take
	damp  float32 // Hz above which the highs die sooner
	depth float32 // frames that the lines move by
	rate  float32 // Hz, about
	blur  float32 // gain of the allpasses
}

const deepest = 0.007 * Rate // of the tuning's depth

// scatter returns n numbers from least to most, spread evenly in ratio with
// some chance, always the same for a seed.
func scatter(n int, least, most float32, seed uint32) []float32 {
	all := make([]float32, n)
	for i := range all {
		seed = seed*1664525 + 1013904223
		at := (float32(i) + 0.7*float32(seed>>8)/(1<<24)) / float32(n)
		all[i] = least * hertz(at*octaves(most/least))
	}
	return all
}

// newTank makes a tank with lines between two lengths in ms.
func newTank(shortest, longest float32) *tank {
	t := &tank{}
	// neighbours in length go to different sides
	for i, ms := range scatter(8, shortest, longest, 7) {
		c := i * 3 % 8
		t.lengths[c] = ms * Rate / 1000
		t.lines[c] = dsp.NewRing(int(t.lengths[c] + 2*deepest))
	}
	for c, ms := range scatter(8, 1.7, min(9, shortest/2), 11) {
		t.smear[c] = int(ms * Rate / 1000)
		t.smears[c] = dsp.NewRing(t.smear[c])
	}
	return t
}

// read takes the next n frames out of the lines, into y.
func (t *tank) read(n int, u tuning) {
	if t.size == 0 {
		t.size = u.size
		for c := range t.at {
			t.at[c] = t.lengths[c] * u.size
		}
	}
	const fastest = 0.3 * slab / (0.3 * Rate) // so that a turned size bends the pitch by little
	t.size += min(max(0.02*(u.size-t.size), -fastest), fastest)
	t.n, t.tuning = n, u
	// ten turns, after which every line is where it began
	t.sweep = 10 * cycle(t.sweep/10, u.rate*float32(n)/Rate/10)
	for c, l := range t.lines {
		move := 1 + dsp.Sine(t.sweep*(1+0.1*float32(c))+0.4*float32(c))
		to := max(t.lengths[c]*t.size, 2*slab) + u.depth*move
		l.Read(t.y[c][:n], t.at[c]-float32(n), to-float32(n))
		t.at[c] = to
	}
	// long tails pile up: keep most of that away from the level
	once := float64(pass(0.5*(t.lengths[0]+t.lengths[3])*t.size, u.decay))
	level := 0.9 * float32(math.Pow(1-once*once, 0.3))
	if t.level == 0 {
		t.level = level
	}
	t.louder = (level - t.level) / float32(n)
}

// pass is the gain with which a sound that comes round every so many frames
// falls by 60 dB in a time.
func pass(frames, seconds float32) float32 { return dsp.Exp2(-9.965784 * frames / (seconds * Rate)) }

// smoothing is the gain of a low pass y += pole (x - y).
func smoothing(hz float32) float32 { return 1 - dsp.Exp2(-9.064720*hz/Rate) }

// write mixes the lines, damps them and puts them back with l and r, and
// then puts what came out of the tank in l and r.
func (t *tank) write(l, r []float32) {
	y, n := &t.y, t.n
	var out [2][slab]float32
	const scale = 0.35355339 // 1/√8
	for i := range n {
		a, b, c, d := y[0][i], y[1][i], y[2][i], y[3][i]
		e, f, g, h := y[4][i], y[5][i], y[6][i], y[7][i]
		t.level += t.louder
		out[0][i], out[1][i] = t.level*(a-c+e-g), t.level*(b-d+f-h)
		a, b, c, d, e, f, g, h = a+b, a-b, c+d, c-d, e+f, e-f, g+h, g-h
		a, b, c, d, e, f, g, h = a+c, b+d, a-c, b-d, e+g, f+h, e-g, f-h
		y[0][i], y[1][i], y[2][i], y[3][i] = scale*(a+e), scale*(b+f), scale*(c+g), scale*(d+h)
		y[4][i], y[5][i], y[6][i], y[7][i] = scale*(a-e), scale*(b-f), scale*(c-g), scale*(d-h)
	}
	damp, split := smoothing(t.damp), smoothing(400)
	for c, line := range t.lines {
		in, v := l, y[c][:n]
		if c&1 == 1 {
			in = r
		}
		frames := t.at[c] + float32(t.smear[c])
		gain := pass(frames, t.decay)
		lows := pass(frames, t.decay*t.bass) - gain
		bright, low := t.bright[c], t.low[c]
		for i := range v {
			bright += damp * (v[i] - bright)
			low += split * (bright - low)
			v[i] = gain*bright + lows*low + in[i]
		}
		t.bright[c], t.low[c] = bright, low
		t.smears[c].Allpass(v, t.smear[c], t.blur)
		line.Write(v)
	}
	copy(l, out[0][:n])
	copy(r, out[1][:n])
	t.swirl.play(l, r, t.depth/deepest, t.rate)
}

// play sends l and r through the tank.
func (t *tank) play(l, r []float32, u tuning) {
	t.read(len(l), u)
	t.write(l, r)
}

// diffuser smears each sound into many echoes, apart on each side.
type diffuser struct {
	rings  [2][4]*dsp.Ring
	frames [2][4]int
}

// newDiffuser makes one whose echoes are up to longest ms apart.
func newDiffuser(longest float32) *diffuser {
	d := &diffuser{}
	for side := range d.rings {
		for i, ms := range scatter(4, max(longest/8, 0.8), longest, uint32(3+side)) {
			d.frames[side][i] = int(ms * Rate / 1000)
			d.rings[side][i] = dsp.NewRing(d.frames[side][i])
		}
	}
	return d
}

func (d *diffuser) play(l, r []float32, gain float32) {
	for side, x := range [2][]float32{l, r} {
		for i, ring := range d.rings[side] {
			ring.Allpass(x, d.frames[side][i], gain)
		}
	}
}

// crowd is a wall of single echoes over a time, each side with its own: too
// many to count and in no order, like the "velvet noise" of Karjalainen and
// Järveläinen (AES 30th Conference, 2007). How loud each is makes the shape
// of the sound: a swell, a wall, the corners of a room.
type crowd struct {
	in   [2]*dsp.Ring
	at   [2][]float32 // parts of the time
	sign [2][]float32
	from int // frames of the time, before and after it changed
	to   int
	fade float32
}

func newCrowd(n int, seconds float32) *crowd {
	e := &crowd{}
	for side := range e.in {
		e.in[side] = dsp.NewRing(int(seconds * Rate))
		e.at[side] = make([]float32, n)
		e.sign[side] = make([]float32, n)
		for i, v := range scatter(n, 1, 2, uint32(21+side)) {
			e.at[side][i] = octaves(v)
			e.sign[side][i] = float32(1 - 2*((i*7+side*3)>>1&1))
		}
	}
	return e
}

// turn follows a time in frames: the echoes jump to a new one by a crossfade.
func (e *crowd) turn(frames float32) {
	if e.fade == 0 {
		if e.to = int(frames); e.from == 0 {
			e.from = e.to
		}
	}
	if e.from != e.to {
		if e.fade += slab / (0.1 * Rate); e.fade >= 1 {
			e.from, e.fade = e.to, 0
		}
	}
}

// write takes l and r in, and with them a part of what went in a time ago.
func (e *crowd) write(l, r []float32, again float32) {
	next := curve(e.fade)
	for side, x := range [2][]float32{l, r} {
		if again > 0 {
			e.in[side].Tap(x, e.from-len(x), again*(1-next))
			e.in[side].Tap(x, e.to-len(x), again*next)
		}
		e.in[side].Write(x)
	}
}

// play turns l and r into the echoes, each as loud as the shape has it at its
// part of the time, from 0 to 1.
func (e *crowd) play(l, r []float32, shape func(at float32) float32) {
	next := curve(e.fade)
	for side, out := range [2][]float32{l, r} {
		clear(out)
		for i, at := range e.at[side] {
			gain := e.sign[side][i] * shape(at)
			e.in[side].Tap(out, int(at*float32(e.from)), (1-next)*gain)
			if next > 0 {
				e.in[side].Tap(out, int(at*float32(e.to)), next*gain)
			}
		}
	}
}

// swirl lets a tail that moves breathe too, the sides one after the other.
type swirl struct {
	phase float32
	at    [2]float32
}

func (s *swirl) play(l, r []float32, depth, hz float32) {
	s.phase = cycle(s.phase, hz*float32(len(l))/Rate)
	for side, x := range [2][]float32{l, r} {
		from, to := s.at[side], 0.7*depth*dsp.Sine(s.phase+0.2*float32(side))
		by := (to - from) / float32(len(x))
		for i := range x {
			x[i] *= 1 + from + by*float32(i)
		}
		s.at[side] = to
	}
}

// cycle moves a phase from 0 to 1 on by a part of a turn.
func cycle(phase, by float32) float32 {
	if phase += by; phase >= 1 {
		phase -= float32(int(phase))
	}
	return phase
}

// ramp turns l and r from one level to another.
func ramp(l, r []float32, from, to float32) {
	by := (to - from) / float32(len(l))
	for i := range l {
		g := from + by*float32(i)
		l[i] *= g
		r[i] *= g
	}
}

// rising is the shape of echoes that rise by so many dB.
func rising(db float32) func(at float32) float32 {
	return func(at float32) float32 { return dsp.Exp2(db * (at - 1) / 6.0206) }
}
