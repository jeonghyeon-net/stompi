package signal

import "math"

// Hilbert splits a sound into two that are a quarter of a turn apart at every
// frequency from about 20 Hz up: two chains of allpass filters by Olli
// Niemitalo, https://yehar.com/blog/?p=368
type Hilbert struct {
	first, second [5][2]float32 // the last two frames before and after each filter
	delay         float32
}

var quarters = [2][4]float32{
	{0.6923878 * 0.6923878, 0.9360654322959 * 0.9360654322959, 0.9882295226860 * 0.9882295226860, 0.9987488452737 * 0.9987488452737},
	{0.4021921162426 * 0.4021921162426, 0.8561710882420 * 0.8561710882420, 0.9722909545651 * 0.9722909545651, 0.9952884791278 * 0.9952884791278},
}

// quarter runs a sample through a chain of the allpasses (k - 1/z²) / (1 - k/z²).
func quarter(last *[5][2]float32, coefficients *[4]float32, sample float32) float32 {
	a := coefficients[0]*(sample+last[1][1]) - last[0][1]
	b := coefficients[1]*(a+last[2][1]) - last[1][1]
	c := coefficients[2]*(b+last[3][1]) - last[2][1]
	d := coefficients[3]*(c+last[4][1]) - last[3][1]
	last[0][0], last[0][1] = sample, last[0][0]
	last[1][0], last[1][1] = a, last[1][0]
	last[2][0], last[2][1] = b, last[2][0]
	last[3][0], last[3][1] = c, last[3][0]
	last[4][0], last[4][1] = d, last[4][0]
	return d
}

// Process returns the cosine and the sine part of a frame.
func (h *Hilbert) Process(sample float32) (cosine, sine float32) {
	first, second := quarter(&h.first, &quarters[0], sample), quarter(&h.second, &quarters[1], sample)
	cosine, h.delay = h.delay, first
	return cosine, -second
}

// Spin is a pure sine and cosine, cheap enough for a carrier.
type Spin struct{ Cosine, Sine, stepCosine, stepSine float32 }

// Tune sets how fast it turns. Call it every few hundred frames at least,
// which also keeps its level at 1.
func (o *Spin) Tune(frequency float32) {
	s, c := math.Sincos(2 * math.Pi * float64(frequency) / Rate)
	o.stepSine, o.stepCosine = float32(s), float32(c)
	size := o.Cosine*o.Cosine + o.Sine*o.Sine
	if size == 0 {
		o.Cosine, size = 1, 1
	}
	o.Cosine *= 1.5 - 0.5*size
	o.Sine *= 1.5 - 0.5*size
}

func (o *Spin) Next() {
	o.Cosine, o.Sine = o.Cosine*o.stepCosine-o.Sine*o.stepSine, o.Cosine*o.stepSine+o.Sine*o.stepCosine
}
