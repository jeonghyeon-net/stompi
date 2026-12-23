package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("fuzz-reverb", "Fuzz Reverb", "Your clean guitar in front of a burning wall of sound", -2, newFuzzReverb,
		Parameter{Name: "fuzz", Title: "Fuzz", Unit: "dB", Max: 40, Default: 34},
		Parameter{Name: "tone", Title: "Tone", Unit: "Hz", Min: 500, Max: 9000, Default: 4000, Log: true},
		percentKnob("scoop", "Scoop", 0, 45),
		secondsKnob("decay", "Decay", 0.3, 14, 7),
		percentKnob("damping", "Damping", 0, 35),
		percentKnob("modulation", "Modulation", 0, 40),
		preDelayKnob(0), lowKnob(70), highKnob(12000, 9000), mixKnob(58))
}

// fuzzReverb puts the fuzz behind the reverb, where no chain can: the tail burns
// and holds on, and the guitar stays clean. The tail is measured against how loud you
// play, so that it burns as much for a soft hand, and the wall is as loud as you play.
// A second, short smear behind the fuzz makes it a wall again.
type fuzzReverb struct {
	first *diffuser
	tank  *tank
	fuzz  [2]preamplifier
	thin  [2]signal.OnePole
	tone  [2]signal.StateVariable
	scoop [2]signal.StateVariable
	part  float32
	now   float32 // how loud you play
	hand  float32 // and played, held while the tail lasts
	open  float32 // the gains before the tank, and before and behind the fuzz
	down  float32
	up    float32
	last  *diffuser
}

const fuzzLoad = 0.6 // how loud the tail goes into the fuzz

func newFuzzReverb() space {
	reverb := &fuzzReverb{first: newDiffuser(37), tank: newTank(40, 140), last: newDiffuser(23)}
	for side := range reverb.fuzz {
		reverb.fuzz[side] = newPreamplifier(0.25)
		reverb.thin[side].Tune(80)
		reverb.scoop[side].Tune(600, 0.3)
	}
	return reverb
}

// color is the weight of the wall.
func (f *fuzzReverb) color() [2]signal.Curve {
	return [2]signal.Curve{signal.LowShelf.At(200, 0.7, 8), {1}}
}

func (f *fuzzReverb) play(left, right, knobs []float32, _ *Context) {
	f.now = strength(f.now, left, right, 0.005, 0.1)
	// a hand that plays on softly is followed sooner than one that has muted the strings
	f.hand = strength(f.hand, left, right, 0.1, 6-4.5*f.open)
	// hiss between the notes would burn as loud as they do
	open := f.now * f.now / (f.now*f.now + 0.005*f.hand*f.hand + 1e-12)
	ramp(left, right, f.open, open)
	f.open = open
	f.first.play(left, right, 0.7, knobs[3])
	f.tank.play(left, right, tuning{size: 1, decay: knobs[3], bass: 0.9, damp: damping(knobs[4]), depth: moving(knobs[5]), rate: 0.8, blur: 0.6})
	gain := signal.Gain(knobs[0])
	part := f.part + 0.1*(fuzzScoop(knobs[2])-f.part)
	step := (part - f.part) / float32(len(left))
	down := fuzzLoad / (f.hand + 0.0001)
	ramp(left, right, f.down, down)
	f.down = down
	// a dull tail stays dull however it burns
	tone := min(knobs[1]*signal.Exp2(0.9-0.026*knobs[4]), 12000)
	for side, samples := range [2][]float32{left, right} {
		f.thin[side].HighPass(samples)
		f.tone[side].Tune(tone, 0.6)
		scoop := f.part
		for i, v := range f.fuzz[side].drive(samples, gain) {
			v, _, _ = f.tone[side].Process(v)
			_, band, _ := f.scoop[side].Process(v)
			scoop += step
			samples[i] = v - scoop/0.3*band
		}
	}
	f.part = part
	// whatever the fuzz adds goes again, for a tail a little softer than the hand
	middle := 1 - part
	up := 2.27 / sqrt(1+middle*middle) * f.hand * root(0.6*fuzzLoad*gain) / (fuzzLoad * (0.1*gain + 0.9))
	ramp(left, right, f.up, up)
	f.up = up
	f.last.play(left, right, 0.55, 1)
}

// fuzzScoop returns how much of the middle is taken away: it goes from 9 dB more
// of it to 21 dB less.
func fuzzScoop(percent float32) float32 { return 1 - signal.Gain(9-0.3*percent) }

// strength returns how loud a sound is, which rises and falls in some seconds.
func strength(level float32, left, right []float32, rise, fall float32) float32 {
	var power float32
	for i, v := range left {
		power += v*v + right[i]*right[i]
	}
	now, seconds := sqrt(power/float32(2*len(left))), rise
	if now < level {
		seconds = fall
	}
	return level + float32(len(left))/(seconds*Rate)*(now-level)
}
