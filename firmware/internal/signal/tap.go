package signal

// At returns the frame that went in a whole number of frames before the one
// to be written next, 1 or more.
func (d *Delay) At(frames int) float32 {
	return d.buf[(d.at+1-min(max(frames, 1), d.mask))&d.mask]
}

// Bound leaves a loop alone up to full scale and bends what is louder, so
// that it never reaches twice that.
func Bound(x float32) float32 {
	if x > 1 {
		return 1 + Tanh(x-1)
	}
	if x < -1 {
		return Tanh(x+1) - 1
	}
	return x
}

// Peek returns the frame that Process gives next.
func (l *Line) Peek() float32 { return l.buf[l.at] }
