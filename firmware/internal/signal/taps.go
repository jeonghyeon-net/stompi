package signal

import "math"

// Taps is a plain filter with a response of so many taps and no delay, which
// can fade to another response.
type Taps struct {
	responses [2][]float32
	past      []float32
	at        int
	fade      int // frames until the second response is all that is heard, or 0
	over      int // frames that the fade takes
	out       [2][smallest]float32
}

func NewTaps(taps int) *Taps {
	return &Taps{responses: [2][]float32{make([]float32, taps), make([]float32, taps)}, past: make([]float32, taps+2048), at: taps}
}

// Next is where to put the response that comes next, while none fades.
func (t *Taps) Next() []float32 { return t.responses[1] }

// Turn goes over to the next response in so many frames.
func (t *Taps) Turn(frames int) {
	if t.fade, t.over = frames, frames; frames == 0 {
		t.responses[0], t.responses[1] = t.responses[1], t.responses[0]
	}
}

func (t *Taps) Turning() bool { return t.fade > 0 }

func (t *Taps) Process(samples []float32) {
	taps := len(t.responses[0])
	for len(samples) > 0 {
		count := min(len(samples), smallest)
		if t.fade > 0 {
			count = min(count, t.fade)
		}
		if t.at+count > len(t.past) {
			copy(t.past, t.past[t.at-taps:t.at])
			t.at = taps
		}
		copy(t.past[t.at:], samples[:count])
		play := func(which int) []float32 {
			out := t.out[which][:count]
			clear(out)
			convolve(&out[0], &t.past[t.at], &t.responses[which][0], count, taps)
			return out
		}
		copy(samples, play(0))
		if t.fade > 0 {
			for i, v := range play(1) {
				part := 1 - float32(t.fade-i-1)/float32(t.over)
				samples[i] += part * (v - samples[i])
			}
			if t.fade -= count; t.fade == 0 {
				t.Turn(0)
			}
		}
		t.at += count
		samples = samples[count:]
	}
}

// Bins are the frequencies that Minimum works with, from 0 to half the rate.
const Bins = 1025

// Minimum makes responses whose energy comes as early as it can, as
// MinimumPhase does, from how loud each bin is.
type Minimum struct {
	transform        *Transform
	frames, spectrum [2 * (Bins - 1)]float32
}

func NewMinimum() *Minimum { return &Minimum{transform: NewTransform(2 * (Bins - 1))} }

// Phases finds the angle of each bin from the octaves by which it is louder than 1.
func (m *Minimum) Phases(phases, octaves *[Bins]float32) {
	const size = 2 * (Bins - 1)
	m.set(func(bin int) (float32, float32) { return octaves[bin] * (math.Ln2 / size), 0 })
	m.transform.Inverse(m.frames[:], m.spectrum[:])
	for i := 1; i < size/2; i++ {
		m.frames[i] *= 2
	}
	clear(m.frames[size/2+1:])
	m.transform.Forward(m.spectrum[:], m.frames[:])
	for bin := 1; bin < size/2; bin++ {
		_, imaginary := place(bin)
		phases[bin] = m.spectrum[imaginary]
	}
}

// Response puts the response of a spectrum in taps, whose second half fades out.
func (m *Minimum) Response(taps []float32, spectrum *[Bins][2]float32, gain float32) {
	gain /= 2 * (Bins - 1)
	m.set(func(bin int) (float32, float32) { return gain * spectrum[bin][0], gain * spectrum[bin][1] })
	m.transform.Inverse(m.frames[:], m.spectrum[:])
	copy(taps, m.frames[:])
	half := len(taps) / 2
	for i := range half {
		part := float32(i) / float32(half)
		taps[len(taps)-1-i] *= part * part * (3 - 2*part)
	}
}

func (m *Minimum) set(at func(bin int) (real, imaginary float32)) {
	m.spectrum[0], _ = at(0)
	m.spectrum[4], _ = at(Bins - 1)
	for bin := 1; bin < Bins-1; bin++ {
		real, imaginary := place(bin)
		m.spectrum[real], m.spectrum[imaginary] = at(bin)
	}
}
