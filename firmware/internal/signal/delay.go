package signal

import "github.com/jeonghyeon-net/stompi/firmware/internal/gentle"

// Delay is a line of past frames that can be read between frames, for delays,
// choruses and flangers. Its length is a power of two.
type Delay struct {
	buf  []float32
	mask int
	at   int
}

// NewDelay makes a line that holds at least frames.
func NewDelay(frames int) *Delay {
	n := 4
	for n < frames+4 {
		n *= 2
	}
	return &Delay{buf: gentle.Make[float32](n), mask: n - 1}
}

// Write puts the next frame in.
func (d *Delay) Write(x float32) {
	d.at = (d.at + 1) & d.mask
	d.buf[d.at] = x
}

// Read returns the frame from frames ago, 1 or more, between frames by a
// cubic Hermite curve.
func (d *Delay) Read(frames float32) float32 {
	frames = min(max(frames, 1), float32(d.mask-3))
	n := int(frames)
	t := frames - float32(n)
	i := d.at - n
	y0, y1 := d.buf[(i+1)&d.mask], d.buf[i&d.mask]
	y2, y3 := d.buf[(i-1)&d.mask], d.buf[(i-2)&d.mask]
	c1 := 0.5 * (y2 - y0)
	c2 := y0 - 2.5*y1 + 2*y2 - 0.5*y3
	c3 := 0.5*(y3-y0) + 1.5*(y1-y2)
	return ((c3*t+c2)*t+c1)*t + y1
}

// Follow takes the past of another line of the same length.
func (d *Delay) Follow(other *Delay) {
	copy(d.buf, other.buf)
	d.at = other.at
}

// Clear forgets the past.
func (d *Delay) Clear() { clear(d.buf) }
