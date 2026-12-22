package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// What the filters that move share. They hear both sides as one and move the
// filters of both alike, so that the image stays where it is.

func resonanceKnob(name, title string, most, normal float32) Param {
	return Param{Name: name, Title: title, Min: 0.7, Max: most, Default: normal, Log: true}
}

func hzKnob(name, title string, least, most, normal float32) Param {
	return Param{Name: name, Title: title, Unit: "Hz", Min: least, Max: most, Default: normal, Log: true}
}

func msKnob(name, title string, least, most, normal float32) Param {
	return Param{Name: name, Title: title, Unit: "ms", Min: least, Max: most, Default: normal, Log: true}
}

// center returns what both sides have in common at a frame.
func center(sides [][]float32, i int) float32 {
	if len(sides) == 1 {
		return sides[0][i]
	}
	return 0.5 * (sides[0][i] + sides[1][i])
}

// follower follows the level of the playing. It hears little below 100 Hz, so
// that bass notes do not take it over.
type follower struct {
	listen          signal.OnePole
	envelope        signal.Envelope
	attack, release float32
}

func newFollower() (f follower) {
	f.listen.Tune(100)
	return f
}

// times sets how fast it rises and falls, in ms.
func (f *follower) times(attack, release float32) {
	if attack != f.attack || release != f.release {
		f.attack, f.release = attack, release
		f.envelope.Times(attack/1000, release/1000)
	}
}

func (f *follower) next(x float32) float32 {
	_, heard := f.listen.Process(x)
	return f.envelope.Next(heard)
}

// window is the range of levels, in octaves of amplitude, that opened spans:
// 40 dB, up to full scale.
const window = 40 / 6.0206

// opened is how far a level opens a filter, from 0 to 1, evenly in dB.
func opened(level float32) float32 { return min(max(signal.Log2(level)/window+1, 0), 1) }

// motion moves a filter with the playing and with an LFO, each as far as its
// knob says. Its knobs are the last ones of a kind.
type motion struct {
	follower
	lfo           lfo
	amount, depth signal.Smooth
}

func motionKnobs(envelope, decay, depth, rate float32) []Param {
	return []Param{
		{Name: "envelope", Title: "Envelope", Unit: "%", Min: -100, Max: 100, Default: envelope},
		msKnob("attack", "Attack", 1, 400, 4),
		msKnob("decay", "Decay", 20, 2000, decay),
		percentKnob("oscillator", "Oscillator", 0, depth),
		sweepRate(0.05, 12, rate),
		sweepSync,
	}
}

func newMotion() motion { return motion{follower: newFollower(), lfo: newLFO(1)} }

// aim takes the knobs at the start of a block and returns the rate.
func (m *motion) aim(p []float32, c *Context) float32 {
	m.times(p[1], p[2])
	return sweepTarget(p[4], p[5], c)
}

// next returns where the filter is against its rest: 1 is as far as the
// envelope takes it, and the LFO swings by half as much each way.
func (m *motion) next(x float32, p []float32, hz float32) float32 {
	return m.amount.Next(p[0]/100)*opened(2.5*m.follower.next(x)) +
		0.5*m.depth.Next(p[3]/100)*signal.Sine(m.lfo.next(hz))
}

var filterTypes = []string{"low pass", "band pass", "high pass"}

// makeup keeps a sound as loud when it is driven harder into a curve like
// tanh, so that the drive changes its color, not its level: 1 without drive.
func makeup(drive float32) float32 {
	const loud = 0.12 // how loud a guitar is played
	return float32(math.Sqrt(float64((1+loud*loud*drive*drive)/(1+loud*loud)))) / drive
}

// typed is a state variable filter for both sides whose type is a switch,
// which fades from one to the next.
type typed struct {
	sides [2]signal.StateVariable
	parts [3]signal.Smooth
	q     signal.Smooth
	level float32
}

func newTyped(kind int, q float32) (f typed) {
	f.parts[kind].Value, f.q.Value = 1, q
	return f
}

// tune moves a frame on towards a type and a resonance.
func (f *typed) tune(hz, q float32, kind int) {
	for i := range f.parts {
		want := float32(0)
		if i == kind {
			want = 1
		}
		f.parts[i].Next(want)
	}
	q = f.q.Next(q)
	// a high peak stands out, but does not get louder and louder
	f.level = 1.2 / float32(math.Sqrt(float64(q)))
	f.sides[0].Tune(hz, q)
	f.sides[1].Follow(&f.sides[0])
}

func (f *typed) process(side int, x float32) float32 {
	low, band, high := f.sides[side].Process(x)
	return f.level * (f.parts[0].Value*low + f.parts[1].Value*band + f.parts[2].Value*high)
}

// mixDown brings a sound back from twice the rate, and blends it with the dry.
func mixDown(t *signal.Twice, x, doubled, wets []float32) {
	var out [MaxFrames]float32
	t.Down(out[:len(x)], doubled)
	for i, v := range x {
		x[i] = blend(v, out[i], wets[i])
	}
}

// ladder is four low passes in a row with the last fed back into the first,
// without a delay, after V. Zavalishin, "The Art of VA Filter Design". The
// first bends like a transistor pair, so that the feedback cannot run away;
// below 4 it dies out by itself.
type ladder struct{ s [4]float32 }

// rung is how a ladder is tuned.
type rung struct {
	g, rest         float32 // and 1 - g
	g2, g3, g4      float32 // its powers
	feedback, scale float32
}

// tuneLadder tunes a ladder that runs at twice the rate.
func tuneLadder(hz, feedback float32) rung {
	g := signal.AllpassGain(0.5 * min(max(hz, 30), 16000))
	g2 := g * g
	return rung{g, 1 - g, g2, g2 * g, g2 * g2, feedback, 1 / (1 + feedback*g2*g2)}
}

func (l *ladder) process(x float32, r rung) float32 {
	// what each filter gives by itself, and with it what comes from those before
	a := r.rest * l.s[0]
	b := r.g*a + r.rest*l.s[1]
	c := r.g*b + r.rest*l.s[2]
	d := r.g*c + r.rest*l.s[3]
	// the feedback takes from the lows, and half of it more gives them back
	x = signal.Tanh((x*(1+0.5*r.feedback) - r.feedback*d) * r.scale)
	a, b, c, d = a+r.g*x, b+r.g2*x, c+r.g3*x, d+r.g4*x
	l.s = [4]float32{2*a - l.s[0], 2*b - l.s[1], 2*c - l.s[2], 2*d - l.s[3]}
	return d
}

// retune changes the notes of a block while its sound is out, over 5 ms.
type retune struct {
	now   int
	level float32
	ready bool
}

// next moves one frame towards a choice and returns the choice to play, the
// level to play it at, and whether it has just changed.
func (s *retune) next(want int) (int, float32, bool) {
	const step = 1.0 / (Rate / 200)
	if !s.ready {
		s.now, s.level, s.ready = want, 1, true
		return want, 1, true
	}
	changed := false
	if want != s.now {
		s.level -= step
		if s.level <= 0 {
			s.level, s.now, changed = 0, want, true
		}
	} else if s.level < 1 {
		s.level = min(s.level+step, 1)
	}
	return s.now, s.level, changed
}
