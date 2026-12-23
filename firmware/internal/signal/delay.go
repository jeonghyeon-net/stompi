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

// Put puts the next block in.
func (d *Delay) Put(block []float32) {
	first := (d.at + 1) & d.mask
	copy(d.buffer, block[copy(d.buffer[first:], block):])
	d.at = (d.at + len(block)) & d.mask
}

// Glide reads the next block before it is put in. How many frames ago goes in a straight
// line from one number to another, both longer than the block. The curve is that of Read.
func (d *Delay) Glide(block []float32, from, to float32) {
	step := (to - from) / float32(len(block))
	buffer, mask, last := d.buffer, d.mask, float32(d.mask-3)
	for i := range block {
		frames := min(max(from+step*float32(i+1), float32(len(block)+1)), last)
		whole := int(frames)
		part := frames - float32(whole)
		at := d.at + 1 + i - whole
		y0, y1, y2, y3 := buffer[(at+1)&mask], buffer[at&mask], buffer[(at-1)&mask], buffer[(at-2)&mask]
		c1 := 0.5 * (y2 - y0)
		c2 := y0 - 2.5*y1 + 2*y2 - 0.5*y3
		c3 := 0.5*(y3-y0) + 1.5*(y1-y2)
		block[i] = ((c3*part+c2)*part+c1)*part + y1
	}
}

// ReadClean is Read by a curve through six frames, for a sound that is heard on its own,
// with images 10 to 20 dB below those of Read. It reads 3 frames ago or more.
func (d *Delay) ReadClean(frames float32) float32 {
	frames = min(max(frames, 3), float32(d.mask-4))
	whole := int(frames)
	part := frames - float32(whole)
	at := func(frame int) float32 { return d.buffer[(d.at-whole-frame)&d.mask] }
	a, b, c := part+2, part+1, part-1
	e, f := part-2, part-3
	near, far := a*b*part, c*e*f
	return part*far*(a*at(-1)/24-b*at(-2)/120) + a*b*e*f*(part*at(1)-c*at(0))/12 + near*c*(e*at(3)/120-f*at(2)/24)
}

// Follow takes the past of another line of the same length.
func (d *Delay) Follow(other *Delay) {
	copy(d.buffer, other.buffer)
	d.at = other.at
}

// Clear forgets the past.
func (d *Delay) Clear() { clear(d.buffer) }
