package dsp

// The pieces of a feedback delay network, after Signalsmith Audio's "Let's
// Write A Reverb" (MIT): https://signalsmith-audio.co.uk/writing/2021/lets-write-a-reverb/

// Hadamard mixes eight channels so that each reaches every other at once,
// keeping their energy.
func Hadamard(x *[8]float32) {
	for h := 1; h < 8; h *= 2 {
		for i := 0; i < 8; i += 2 * h {
			for j := i; j < i+h; j++ {
				a, b := x[j], x[j+h]
				x[j], x[j+h] = a+b, a-b
			}
		}
	}
	const scale = 0.35355339 // 1/√8
	for i := range x {
		x[i] *= scale
	}
}

// Householder reflects eight channels off their mean, which feeds each into
// every other without loss, for N adds and one multiply.
func Householder(x *[8]float32) {
	var sum float32
	for _, v := range x {
		sum += v
	}
	sum *= 2.0 / 8
	for i := range x {
		x[i] -= sum
	}
}

// Line delays by a whole number of frames, which may change only while it is
// silent.
type Line struct {
	buf, store []float32
	at         int
}

// NewLine makes a line that may delay by up to most frames.
func NewLine(most int) *Line {
	s := make([]float32, max(most, 1))
	return &Line{buf: s, store: s}
}

// SetLength sets the delay and forgets the past.
func (l *Line) SetLength(frames int) {
	l.Clear()
	l.buf, l.at = l.store[:min(max(frames, 1), len(l.store))], 0
}

// Clear forgets the past.
func (l *Line) Clear() { clear(l.store) }

// Process puts a frame in and returns the one from the length ago.
func (l *Line) Process(x float32) float32 {
	y := l.buf[l.at]
	l.buf[l.at] = x
	l.at++
	if l.at == len(l.buf) {
		l.at = 0
	}
	return y
}
