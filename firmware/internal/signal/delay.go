package signal

import "github.com/jeonghyeon-net/stompi/firmware/internal/gentle"

// Delay is a line of past frames that can be read between frames, for delays,
// choruses and flangers. Its length is a power of two.
type Delay struct {
	buffer []float32
	mask   int
	at     int
}

// NewDelay makes a line that holds at least frames.
func NewDelay(frames int) *Delay {
	size := 4
	for size < frames+4 {
		size *= 2
	}
	return &Delay{buffer: gentle.Make[float32](size), mask: size - 1}
}

// Write puts the next frame in.
func (d *Delay) Write(sample float32) {
	d.at = (d.at + 1) & d.mask
	d.buffer[d.at] = sample
}

// Read returns the frame from frames ago, 1 or more, between frames by a
// cubic Hermite curve.
func (d *Delay) Read(frames float32) float32 {
	frames = min(max(frames, 1), float32(d.mask-3))
	whole := int(frames)
	part := frames - float32(whole)
	i := d.at - whole
	y0, y1 := d.buffer[(i+1)&d.mask], d.buffer[i&d.mask]
	y2, y3 := d.buffer[(i-1)&d.mask], d.buffer[(i-2)&d.mask]
	c1 := 0.5 * (y2 - y0)
	c2 := y0 - 2.5*y1 + 2*y2 - 0.5*y3
	c3 := 0.5*(y3-y0) + 1.5*(y1-y2)
	return ((c3*part+c2)*part+c1)*part + y1
}

// Follow takes the past of another line of the same length.
func (d *Delay) Follow(other *Delay) {
	copy(d.buffer, other.buffer)
	d.at = other.at
}

// Clear forgets the past.
func (d *Delay) Clear() { clear(d.buffer) }
