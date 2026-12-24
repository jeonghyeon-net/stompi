package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// What the filters that move share. They hear both sides as one and move the
// filters of both alike, so that the image stays where it is.

func resonanceKnob(name, title string, most, normal float32) Parameter {
	return Parameter{Name: name, Title: title, Min: 0.7, Max: most, Default: normal, Log: true}
}

func frequencyKnob(name, title string, least, most, normal float32) Parameter {
	return Parameter{Name: name, Title: title, Unit: "Hz", Min: least, Max: most, Default: normal, Log: true}
}

// guitarLow and guitarHigh are where a guitar ends, in Hz: the cuts of delays, reverbs and
// modulation are off there.
const guitarLow, guitarHigh = 60, 8000

// lowCutKnob and highCutKnob are cuts that are off at one end.
func lowCutKnob(name string, least, most, normal float32) Parameter {
	knob := frequencyKnob(name, "Low cut", least, most, normal)
	knob.OffLeast = true
	return knob
}

func highCutKnob(name string, least, most, normal float32) Parameter {
	knob := frequencyKnob(name, "High cut", least, most, normal)
	knob.OffMost = true
	return knob
}

// passing is the frequency of a cut, or one past all that is heard at the end where it is off.
func passing(frequency, end float32) float32 {
	switch {
	case frequency != end:
		return frequency
	case end < 1000:
		return 10
	}
	return 22000
}

// loosened is where a cut is that lets go in the last octave of its knob, so that nothing jumps
// at the end where it is off.
func loosened(frequency, end, off float32) float32 {
	near := max(1-max(signal.Log2(frequency/end), signal.Log2(end/frequency)), 0)
	return frequency * signal.Exp2(near*near*signal.Log2(off/end))
}

func timeKnob(name, title string, least, most, normal float32) Parameter {
	return Parameter{Name: name, Title: title, Unit: "ms", Min: least, Max: most, Default: normal, Log: true}
}

// center returns what both sides have in common at a frame.
func center(sides [][]float32, index int) float32 {
	if len(sides) == 1 {
		return sides[0][index]
	}
	return 0.5 * (sides[0][index] + sides[1][index])
}

// follower follows the level of the playing. It hears little below 100 Hz, so
// that bass notes do not take it over.
type follower struct {
	listen          signal.OnePole
	envelope        signal.Envelope
	attack, release float32
}

func newFollower() (follower follower) {
	follower.listen.Tune(100)
	return follower
}

// times sets how fast it rises and falls, in ms.
func (f *follower) times(attack, release float32) {
	if attack != f.attack || release != f.release {
		f.attack, f.release = attack, release
		f.envelope.Times(attack/1000, release/1000)
	}
}

func (f *follower) next(sample float32) float32 {
	_, heard := f.listen.Process(sample)
	return f.envelope.Next(heard)
}

// window is the range of levels, in octaves of amplitude, that opened spans:
// 40 dB, up to full scale.
const window = 40 / 6.0206

// opened is how far a level opens a filter, from 0 to 1, evenly in dB.
func opened(level float32) float32 { return min(max(signal.Log2(level)/window+1, 0), 1) }

// gesture is what a hand does with every stroke, soft or hard, and also while the strings
// still ring from the last: it jumps back to where it rests, goes all the way out and comes
// back slowly.
type gesture struct {
	struck
	attack, decay float32 // ms
	rise, fall    float32
	swing         float32 // from 0, at rest, to 1
	rest          float32 // where it comes back to until the next stroke
	way           int     // 0 home, 1 back to where it starts, 2 out
}

func newGesture() gesture { return gesture{struck: newStruck()} }

// times sets how long it takes to go out, and to come back by 63%, in ms.
func (g *gesture) times(attack, decay float32) {
	if attack != g.attack || decay != g.decay {
		g.attack, g.decay = attack, decay
		g.rise, g.fall = pace(attack/2.4), pace(decay)
	}
}

func (g *gesture) next(sample float32) float32 {
	if g.struck.next(sample) == 0 {
		g.way = 1
	}
	switch g.way {
	case 0:
		g.swing -= g.fall * (g.swing - g.rest)
	case 1:
		if g.swing -= 0.01 * g.swing; g.swing < 0.05 {
			g.way = 2
		}
	default:
		if g.swing += g.rise * (1.1 - g.swing); g.swing >= 1 {
			g.swing, g.way = 1, 0
		}
	}
	return g.swing
}

// motion moves a filter with every stroke and with a slow oscillator, each as
// far as its knob says. Its knobs are the last ones of a kind.
type motion struct {
	gesture
	loud          follower
	oscillator    oscillator
	amount, depth signal.Smooth
	wave          float32 // where the oscillator has the filter
}

func motionKnobs(envelope, attack, decay, depth, rate float32) []Parameter {
	return []Parameter{
		{Name: "envelope", Title: "Envelope", Unit: "%", Min: -100, Max: 100, Default: envelope},
		timeKnob("attack", "Attack", 10, 1600, attack),
		timeKnob("decay", "Decay", 20, 2000, decay),
		percentKnob("oscillator", "Oscillator", 0, depth),
		sweepRate(0.05, 12, rate),
		sweepSync,
	}
}

func newMotion() motion {
	return motion{gesture: newGesture(), loud: newFollower(), oscillator: newOscillator(1)}
}

// aim takes the knobs at the start of a block and returns the rate.
func (m *motion) aim(knobs []float32, context *Context) float32 {
	m.deaf = context.New
	m.times(knobs[1], knobs[2])
	m.loud.times(0.5, 200)
	return sweepTarget(knobs[4], knobs[5], context)
}

// next returns where the filter is against its rest: 1 is as far as the
// envelope takes it, and the oscillator swings by half as much each way.
func (m *motion) next(sample float32, knobs []float32, frequency float32) float32 {
	m.wave = 0.5 * m.depth.Next(knobs[3]/100) * signal.Sine(m.oscillator.next(frequency))
	return m.amount.Next(knobs[0]/100)*m.gesture.next(sample) + m.wave
}

// lift is how far a stroke that opens the filter has to take the oscillator to its top, so
// that every note is heard, wherever that was.
func (m *motion) lift() float32 {
	return min(max(2.5*m.amount.Value, 0), 1) * m.swing * (0.5*m.depth.Value - m.wave)
}

// audible returns how loud a level is, in octaves, down to what is hardly heard.
func audible(level float32) float32 { return signal.Log2(level + 0.004) }

// restored returns the gain that takes back how much louder a drive into a curve like tanh
// makes a sound of a level, and most of how it evens it out: the harder the drive, the more
// loud playing is held. A little of the drive stays, as filters let less through of what is driven.
func restored(drive, level float32) float32 {
	const bend = 1.15 // the level at which the curve holds a sound back by 3 dB
	level *= level / bend / bend
	return float32(math.Sqrt(float64((1+drive*drive*level)/(1+drive*level)))) * signal.Exp2(-0.9*signal.Log2(drive))
}

var filterTypes = []string{"low pass", "band pass", "high pass"}

// makeup keeps a sound as loud when it is driven harder into a curve like
// tanh, so that the drive changes its color, not its level: 1 without drive.
func makeup(drive float32) float32 {
	const loud = 0.05 // how loud a guitar is played
	return float32(math.Sqrt(float64((1+loud*loud*drive*drive)/(1+loud*loud)))) / drive
}

// soft keeps a resonance that rings up from more than full scale; the playing
// itself stays well below the bend.
func soft(sample float32) float32 { return 0.8 * signal.Tanh(1.25*sample) }

// typed is a state variable filter for both sides whose type is a switch,
// which fades from one to the next.
type typed struct {
	sides   [2]signal.StateVariable
	parts   [3]signal.Smooth
	quality signal.Smooth
	level   float32
	loud    [3]float32 // each type
	body    float32    // how much of the lows the band pass lets through
}

func newTyped(kind int, quality float32) (typed typed) {
	typed.parts[kind].Value, typed.quality.Value, typed.loud = 1, quality, [3]float32{1, 1.6, 1}
	return typed
}

// tune moves a frame on towards a type and a resonance.
func (f *typed) tune(frequency, quality float32, kind int) {
	for i := range f.parts {
		want := float32(0)
		if i == kind {
			want = 1
		}
		f.parts[i].Next(want)
	}
	quality = f.quality.Next(quality)
	// a high peak stands out, but does not get louder and louder
	f.level = 1.2 / float32(math.Sqrt(float64(quality)))
	f.sides[0].Tune(frequency, quality)
	f.sides[1].Follow(&f.sides[0])
}

func (f *typed) process(side int, sample float32) float32 {
	low, band, high := f.sides[side].Process(sample)
	return f.level * ((f.loud[0]*f.parts[0].Value+f.body*f.parts[1].Value)*low + f.loud[1]*f.parts[1].Value*band + f.loud[2]*f.parts[2].Value*high)
}

// mixDown brings a sound back from twice the rate, and blends it with the dry.
func mixDown(twice *signal.Twice, samples, doubled, wets []float32) {
	var out [MaxFrames]float32
	twice.Down(out[:len(samples)], doubled)
	for i, v := range samples {
		samples[i] = blend(v, out[i], wets[i])
	}
}

// ladder is four low passes in a row with the last fed back into the first,
// without a delay, after V. Zavalishin, "The Art of VA Filter Design". The
// first bends like a transistor pair, so that the feedback cannot run away;
// below 4 it dies out by itself.
type ladder struct{ states [4]float32 }

// rung is how a ladder is tuned.
type rung struct {
	gain, rest      float32 // and what is left of 1
	g2, g3, g4      float32 // its powers
	feedback, scale float32
}

// tuneLadder tunes a ladder that runs at twice the rate.
func tuneLadder(frequency, feedback float32) rung {
	g := signal.AllpassGain(0.5 * min(max(frequency, 30), 16000))
	g2 := g * g
	return rung{g, 1 - g, g2, g2 * g, g2 * g2, feedback, 1 / (1 + feedback*g2*g2)}
}

func (l *ladder) process(sample float32, rung rung) float32 {
	// what each filter gives by itself, and with it what comes from those before
	first := rung.rest * l.states[0]
	second := rung.gain*first + rung.rest*l.states[1]
	third := rung.gain*second + rung.rest*l.states[2]
	fourth := rung.gain*third + rung.rest*l.states[3]
	// the feedback takes from the lows, and half of it more gives them back
	sample = signal.Tanh((sample*(1+0.5*rung.feedback) - rung.feedback*fourth) * rung.scale)
	first, second, third, fourth = first+rung.gain*sample, second+rung.g2*sample, third+rung.g3*sample, fourth+rung.g4*sample
	l.states = [4]float32{2*first - l.states[0], 2*second - l.states[1], 2*third - l.states[2], 2*fourth - l.states[3]}
	return fourth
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
