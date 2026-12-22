package dsp

// Run filters a block in place, faster than frame by frame.
func (f *Biquad) Run(x []float32) {
	b0, b1, b2, a1, a2, z1, z2 := f.b0, f.b1, f.b2, f.a1, f.a2, f.z1, f.z2
	for i, v := range x {
		y := b0*v + z1
		z1 = b1*v - a1*y + z2
		z2 = b2*v - a2*y
		x[i] = y
	}
	f.z1, f.z2 = z1, z2
}
