package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "slap", Title: "Slap Bass Amp", Group: "amplifier",
		About: "Hollow middles, and lows and snap squeezed apart",
		New:   newSlap,
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 30), percentKnob("shape", "Shape", 0, 85),
			percentKnob("low-compression", "Low compression", 0, 65), percentKnob("high-compression", "High compression", 0, 65),
			percentKnob("bass", "Bass", 0, 50), percentKnob("middle", "Middle", 0, 50), percentKnob("treble", "Treble", 0, 50), levelParameter,
		}})
}

// slap presses the lows and the highs apart at 320 Hz, so that a thumb on the
// string does not duck the note under it, up to 15:1 and 5:1, and plays both
// through a clean amp.
type slap struct {
	split
	*amplifier
	low, high       detector
	lowest, highest ease
}

func newSlap() Block { return &slap{amplifier: newAmplifier(&slapAmplifier)} }

var slapAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 5, high: 22000, up: 1, down: 1.5},
	},
	sag: 0.005, recover: 0.05, low: 40, high: 7900, resonance: 50, clean: true, trim: -11.2,
	face: [4]amplifierBell{{99, 1.5, 9}, {480, 0.6, -6}, {1300, 1.5, 6}, {3900, 1.5, 7.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		// the shape in full: 12 dB up at 50 Hz and 4 kHz, and 18 down at 400 Hz
		shape := knobs[1] / 100
		amplifier.front[0].aim(signal.LowShelf, 80, 0.7071, 12*shape)
		amplifier.back[0].aim(signal.LowShelf, 150, 0.7071, 0.3*(knobs[4]-50))
		amplifier.back[1].aim(signal.Bell, 400, 0.5, -18*shape+0.3*(knobs[5]-50))
		amplifier.back[2].aim(signal.Bell, 4000, 0.5, 13*shape+0.24*(knobs[6]-50))
		return amplifierSettings{gain: taper(knobs[0], -4, 36), drive: 1.5, bias: 0.1, sag: 0.05, depth: 0.3, level: knobs[7] + 0.01*(knobs[6]-50) + levelled(knobs[0], 12.9, -3.9)}
	},
}

func (s *slap) Process(samples, knobs []float32, context *Context) {
	if s.at.aim(320) {
		s.tune()
	}
	attack, release, quick := pace(3), pace(100), pace(1)
	for i, v := range samples {
		low, high := s.parts(v)
		samples[i] = pressed(low, &s.low, s.lowest.next(knobs[2]/100*(14.0/15)), attack, release) +
			pressed(high, &s.high, s.highest.next(knobs[3]/100*(4.0/5)), quick, release)
	}
	s.amplifier.Process(samples, knobs, context)
}

// pressed is a band turned down from -50 dB on by a slope, and up by what that
// takes from it as a rule. Below, it lets go, so that it does not lift the noise
// between the notes.
func pressed(sample float32, band *detector, slope, attack, release float32) float32 {
	over := band.next(max(decibels(max(sample, -sample))+50, -20), attack, release)
	return sample * fromDecibels(slope*min(32-over, 32+1.6*over))
}
