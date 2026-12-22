package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// What the kinds with strings of their own share.

var (
	noteNames     = []string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
	noteParameter = Parameter{Name: "note", Title: "Note", Choices: noteNames, Max: 11, Default: 4}
)

// c2 is the pitch of a low C, in octaves above 1 Hz.
const c2 = 6.0313597

// resonator is a string that whatever sounds at its pitch makes ring: a delay as
// long as a period, fed back through a low pass, after Karplus and Strong.
type resonator struct {
	line           *signal.Delay
	soft           signal.OnePole
	frequency      float32
	decay, damping float32
	period         float32
	want           float32 // how much of a wave comes back
	back           float32
}

func newResonator() resonator { return resonator{line: signal.NewDelay(Rate / 25), frequency: 440} }

// tune stops the string and tunes it to a pitch, in octaves above 1 Hz.
func (r *resonator) tune(pitch float32) {
	r.frequency = signal.Exp2(pitch)
	r.line.Clear()
	r.soft.Reset()
	r.decay = 0
}

// aim sets the time to die out by 60 dB, in seconds, and the low pass, at the
// start of a block.
func (r *resonator) aim(decay, damping float32) {
	r.back += 0.12 * (r.want - r.back)
	if decay == r.decay && damping == r.damping {
		return
	}
	r.decay, r.damping = decay, damping
	r.soft.Tune(damping)
	// the low pass delays the note by some of the period, and the line by a frame
	w := float64(math.Pi * r.frequency / Rate)
	late := math.Atan(math.Tan(w)/math.Tan(math.Pi*float64(damping)/Rate)) / (2 * w)
	r.period = Rate/r.frequency - 1 - float32(late)
	r.want = signal.Exp2(-9.9657843 / (decay * r.frequency))
}

// next sends a frame in and returns what rings. With sign -1 the wave comes
// back upside down.
func (r *resonator) next(sample, sign float32) float32 {
	y, _ := r.soft.Process(r.line.Read(r.period))
	r.line.Write(sample + sign*r.back*y)
	return y
}
