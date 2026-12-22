package signal

// These run a whole block, with what they keep in registers and one
// multiply-add from a frame to the next, which is all that has to wait for the
// frame before.

// LowPass leaves the low pass of a block in it.
func (f *OnePole) LowPass(samples []float32) {
	state, a, b, c, d := f.state, 1-2*f.gain, 2*f.gain, 1-f.gain, f.gain
	for i, v := range samples {
		samples[i] = c*state + d*v
		state = a*state + b*v
	}
	f.state = state
}

// HighPass leaves the high pass of a block in it.
func (f *OnePole) HighPass(samples []float32) {
	state, a, b, c := f.state, 1-2*f.gain, 2*f.gain, 1-f.gain
	for i, v := range samples {
		samples[i] = c * (v - state)
		state = a*state + b*v
	}
	f.state = state
}

// Scale turns a block up or down to a gain, as it moves there.
func (s *Smooth) Scale(samples []float32, gain float32) {
	now, step := s.Value, 0.002*gain
	for i, v := range samples {
		now = 0.998*now + step
		samples[i] = v * now
	}
	s.Value = now
}
