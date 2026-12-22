package signal

import "math"

// Rate is the number of frames a second.
const Rate = 48000

// StateVariable is a state variable filter in the topology-preserving form of Vadim
// Zavalishin's "The Art of VA Filter Design", which stays stable and quiet
// while its frequency moves at audio rate, as in a wah or a phaser.
type StateVariable struct {
	damping, a1, a2, a3 float32
	s1, s2              float32
}

// Tune sets the frequency and the resonance (quality 0.5 to 20).
func (f *StateVariable) Tune(frequency, quality float32) {
	g, k := Tan(math.Pi/Rate*min(frequency, Rate*0.49)), 1/quality
	a := 1 / (1 + g*(g+k))
	f.damping, f.a1, f.a2, f.a3 = k, a, g*a, g*g*a
}

// Follow takes the frequency and the resonance of another filter.
func (f *StateVariable) Follow(other *StateVariable) {
	f.damping, f.a1, f.a2, f.a3 = other.damping, other.a1, other.a2, other.a3
}

// Process filters a frame and returns its low, band and high pass outputs.
func (f *StateVariable) Process(sample float32) (low, band, high float32) {
	v3 := sample - f.s2
	v1 := f.a1*f.s1 + f.a2*v3
	v2 := f.s2 + f.a2*f.s1 + f.a3*v3
	f.s1, f.s2 = 2*v1-f.s1, 2*v2-f.s2
	return v2, v1, sample - f.damping*v1 - v2
}

func (f *StateVariable) Reset() { f.s1, f.s2 = 0, 0 }

// Tan is math.Tan from 0 to 1.54 (the frequencies up to 0.49 of the rate),
// to 0.1%, and cheap enough for every frame: Lambert's continued fraction.
func Tan(x float32) float32 {
	x2 := x * x
	return x * (135135 - x2*(17325-x2*(378-x2))) / (135135 - x2*(62370-x2*(3150-28*x2)))
}

// OnePole is a filter of first order, in the topology-preserving form.
type OnePole struct{ gain, state float32 }

func (f *OnePole) Tune(frequency float32) {
	g := Tan(math.Pi * min(frequency, Rate*0.49) / Rate)
	f.gain = g / (1 + g)
}

// Process returns the low and the high pass of a frame.
func (f *OnePole) Process(sample float32) (low, high float32) {
	v := f.gain * (sample - f.state)
	low = v + f.state
	f.state = low + v
	return low, sample - low
}

func (f *OnePole) Reset() { f.state = 0 }

// OffsetBlocker takes away what does not move, below about 5 Hz.
type OffsetBlocker struct{ x1, y1 float32 }

// Settle takes a level as what does not move, as if it had always come in.
func (d *OffsetBlocker) Settle(level float32) { d.x1, d.y1 = level, 0 }

func (d *OffsetBlocker) Process(sample float32) float32 {
	output := sample - d.x1 + 0.99935*d.y1
	d.x1, d.y1 = sample, output
	return output
}
