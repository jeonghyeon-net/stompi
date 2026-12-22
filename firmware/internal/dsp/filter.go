package dsp

import "math"

// Rate is the number of frames a second.
const Rate = 48000

// SVF is a state variable filter in the topology-preserving form of Vadim
// Zavalishin's "The Art of VA Filter Design", which stays stable and quiet
// while its frequency moves at audio rate, as in a wah or a phaser.
type SVF struct {
	g, k, a1, a2, a3 float32
	s1, s2           float32
}

// Tune sets the frequency and the resonance (q 0.5 to 20).
func (f *SVF) Tune(hz, q float32) {
	f.g = Tan(math.Pi * min(hz, Rate*0.49) / Rate)
	f.k = 1 / q
	f.a1 = 1 / (1 + f.g*(f.g+f.k))
	f.a2 = f.g * f.a1
	f.a3 = f.g * f.a2
}

// Follow takes the frequency and the resonance of another filter.
func (f *SVF) Follow(other *SVF) {
	f.g, f.k, f.a1, f.a2, f.a3 = other.g, other.k, other.a1, other.a2, other.a3
}

// Process filters a frame and returns its low, band and high pass outputs.
func (f *SVF) Process(x float32) (low, band, high float32) {
	v3 := x - f.s2
	v1 := f.a1*f.s1 + f.a2*v3
	v2 := f.s2 + f.a2*f.s1 + f.a3*v3
	f.s1, f.s2 = 2*v1-f.s1, 2*v2-f.s2
	return v2, v1, x - f.k*v1 - v2
}

func (f *SVF) Reset() { f.s1, f.s2 = 0, 0 }

// Tan is math.Tan from 0 to 1.54 (the frequencies up to 0.49 of the rate),
// to 0.1%, and cheap enough for every frame: Lambert's continued fraction.
func Tan(x float32) float32 {
	x2 := x * x
	return x * (135135 - x2*(17325-x2*(378-x2))) / (135135 - x2*(62370-x2*(3150-28*x2)))
}

// OnePole is a filter of first order, in the topology-preserving form.
type OnePole struct{ g, s float32 }

func (f *OnePole) Tune(hz float32) {
	g := Tan(math.Pi * min(hz, Rate*0.49) / Rate)
	f.g = g / (1 + g)
}

// Process returns the low and the high pass of a frame.
func (f *OnePole) Process(x float32) (low, high float32) {
	v := f.g * (x - f.s)
	low = v + f.s
	f.s = low + v
	return low, x - low
}

func (f *OnePole) Reset() { f.s = 0 }

// DCBlocker takes away what does not move, below about 5 Hz.
type DCBlocker struct{ x1, y1 float32 }

// Settle takes x as what does not move, as if it had always come in.
func (d *DCBlocker) Settle(x float32) { d.x1, d.y1 = x, 0 }

func (d *DCBlocker) Process(x float32) float32 {
	y := x - d.x1 + 0.99935*d.y1
	d.x1, d.y1 = x, y
	return y
}
