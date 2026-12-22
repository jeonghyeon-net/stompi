package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

const (
	same  = 0.99              // how alike two places have to be for a jump that nobody hears
	known = Rate * 120 / 1000 // how long the partials of a new chord take
)

// chordTape is a tape that also knows the partials of what is on it.
func newChordTape() pitchTape {
	tape := newPitchTape()
	tape.partials = signal.NewPartials()
	return tape
}

func (t *pitchTape) settled() bool {
	return t.partials != nil && t.since > known && t.whole > 1e-9 && !t.fell()
}

// fell tells when strings are muted, which the partials know too late.
func (p *picks) fell() bool { return p.whole < 0.15*p.lately }

// pitchVoice plays a tape at another pitch: with a head at first, which has the
// attack at once, and as soon as that would have to jump within a chord, by the
// partials, which take over at the same phase and stay until the next pick.
type pitchVoice struct {
	head       pitchHead
	shifted    *signal.Shifted
	stretch    [signal.Stretch]float32
	part, step float32 // of the partials in what is heard
	onsets     int
}

func newPitchVoice(tape *pitchTape) pitchVoice {
	return pitchVoice{shifted: signal.NewShifted(tape.partials)}
}

func (v *pitchVoice) next(tape *pitchTape, ratio float32) float32 {
	if v.part > 0 && v.step >= 0 && (v.onsets != tape.onsets || tape.fell()) {
		if v.part == 1 {
			v.head = pitchHead{at: tapeSize, onsets: tape.onsets}
			v.head.pick(tape, 1-ratio)
			v.head.step = 0
		}
		v.head.spent = false
		v.step = -1.0 / onsetFade
	}
	v.onsets = tape.onsets
	if tape.count == 0 {
		if v.head.spent && v.part == 0 && v.step == 0 {
			fade := float32(jumpFade)
			if ratio > 1 {
				fade = min(fade, max((v.head.at-nearest)/(ratio-1), onsetFade))
			}
			v.shifted.Align(tape.partials, v.head.at, ratio)
			v.step = 1 / fade
		}
		if v.step > 0 || v.part > 0 {
			v.shifted.Play(&v.stretch, tape.partials, ratio)
		}
	}
	if v.step == 0 && v.part == 1 {
		return v.stretch[tape.count]
	}
	output := v.head.next(tape, ratio)
	if v.step == 0 {
		return output
	}
	v.part = min(max(v.part+v.step, 0), 1)
	g := curve(v.part)
	output = g*v.stretch[tape.count] + (1-g)*output
	if v.step < 0 {
		output /= float32(math.Sqrt(float64(1 - 2*g*(1-g))))
	}
	if v.part == 0 || v.part == 1 {
		v.step = 0
	}
	return output
}
