package signal

// These run a whole block, with what they keep in registers and one
// multiply-add from a frame to the next, which is all that has to wait for the
// frame before.

// LowPass leaves the low pass of a block in it.
func (f *OnePole) LowPass(x []float32) {
	s, a, b, c, d := f.s, 1-2*f.g, 2*f.g, 1-f.g, f.g
	for i, v := range x {
		x[i] = c*s + d*v
		s = a*s + b*v
	}
	f.s = s
}

// HighPass leaves the high pass of a block in it.
func (f *OnePole) HighPass(x []float32) {
	s, a, b, c := f.s, 1-2*f.g, 2*f.g, 1-f.g
	for i, v := range x {
		x[i] = c * (v - s)
		s = a*s + b*v
	}
	f.s = s
}

// Scale turns a block up or down to a gain, as it moves there.
func (s *Smooth) Scale(x []float32, gain float32) {
	now, step := s.Value, 0.002*gain
	for i, v := range x {
		now = 0.998*now + step
		x[i] = v * now
	}
	s.Value = now
}
