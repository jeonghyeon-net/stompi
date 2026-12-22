package dsp

// Quad is Oversampler4 for a block of frames at once, at a third of its cost:
// each allpass section keeps one number, and the loops keep them all in
// registers.
type Quad struct {
	up, down     [8]float32 // the sections of wide, even and odd in turn
	up2, down2   [4]float32 // those of narrow
	half, halved [512]float32
}

// Up makes four times as many frames of x in v. x may hold 256 frames.
func (q *Quad) Up(v, x []float32) {
	h := q.half[:2*len(x)]
	a0, a1, a2, a3 := wide[0][0], wide[0][1], wide[0][2], wide[0][3]
	b0, b1, b2, b3 := wide[1][0], wide[1][1], wide[1][2], wide[1][3]
	s := q.up
	for i, in := range x {
		y := a0*in + s[0]
		s[0] = in - a0*y
		z := a1*y + s[1]
		s[1] = y - a1*z
		y = a2*z + s[2]
		s[2] = z - a2*y
		z = a3*y + s[3]
		s[3] = y - a3*z
		h[2*i] = z

		y = b0*in + s[4]
		s[4] = in - b0*y
		z = b1*y + s[5]
		s[5] = y - b1*z
		y = b2*z + s[6]
		s[6] = z - b2*y
		z = b3*y + s[7]
		s[7] = y - b3*z
		h[2*i+1] = z
	}
	q.up = s
	c0, c1, d0, d1 := narrow[0][0], narrow[0][1], narrow[1][0], narrow[1][1]
	t := q.up2
	v = v[:2*len(h)]
	for i, in := range h {
		y := c0*in + t[0]
		t[0] = in - c0*y
		z := c1*y + t[1]
		t[1] = y - c1*z
		v[2*i] = z

		y = d0*in + t[2]
		t[2] = in - d0*y
		z = d1*y + t[3]
		t[3] = y - d1*z
		v[2*i+1] = z
	}
	q.up2 = t
}

// Down makes the frames of x of the four times as many in v.
func (q *Quad) Down(x, v []float32) {
	h := q.halved[:2*len(x)]
	v = v[:2*len(h)]
	c0, c1, d0, d1 := narrow[0][0], narrow[0][1], narrow[1][0], narrow[1][1]
	t := q.down2
	for i := range h {
		in := v[2*i+1]
		y := c0*in + t[0]
		t[0] = in - c0*y
		z := c1*y + t[1]
		t[1] = y - c1*z

		in = v[2*i]
		y = d0*in + t[2]
		t[2] = in - d0*y
		w := d1*y + t[3]
		t[3] = y - d1*w
		h[i] = 0.5 * (z + w)
	}
	q.down2 = t
	a0, a1, a2, a3 := wide[0][0], wide[0][1], wide[0][2], wide[0][3]
	b0, b1, b2, b3 := wide[1][0], wide[1][1], wide[1][2], wide[1][3]
	s := q.down
	for i := range x {
		in := h[2*i+1]
		y := a0*in + s[0]
		s[0] = in - a0*y
		z := a1*y + s[1]
		s[1] = y - a1*z
		y = a2*z + s[2]
		s[2] = z - a2*y
		w := a3*y + s[3]
		s[3] = y - a3*w

		in = h[2*i]
		y = b0*in + s[4]
		s[4] = in - b0*y
		z = b1*y + s[5]
		s[5] = y - b1*z
		y = b2*z + s[6]
		s[6] = z - b2*y
		z = b3*y + s[7]
		s[7] = y - b3*z
		x[i] = 0.5 * (w + z)
	}
	q.down = s
}
