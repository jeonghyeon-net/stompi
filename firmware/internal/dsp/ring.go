package dsp

import "github.com/jeonghyeon-net/stompi/firmware/internal/gentle"

// Ring is a line of past frames like Delay, but written and read by the block,
// which is much faster. Times are frames before the frames of the block written
// last. A loop reads before it writes, so there a time is shorter by the
// frames of the block that is yet to come.
type Ring struct {
	buf  []float32
	mask int
	at   int // where the next block goes
}

// NewRing makes a line that can be read from frames ago, in blocks of up to 64.
func NewRing(frames int) *Ring {
	n := 128
	for n < frames+72 {
		n *= 2
	}
	return &Ring{buf: gentle.Make[float32](n), mask: n - 1}
}

// Write puts the next block in.
func (r *Ring) Write(x []float32) {
	n := copy(r.buf[r.at:], x)
	copy(r.buf, x[n:])
	r.at = (r.at + len(x)) & r.mask
}

// from returns the block from frames ago, in the two parts that it has at the
// end of the ring.
func (r *Ring) from(frames, n int) (a, b []float32) {
	i := (r.at - n - frames) & r.mask
	if i+n <= len(r.buf) {
		return r.buf[i : i+n], nil
	}
	return r.buf[i:], r.buf[:i+n-len(r.buf)]
}

// Read fills out with the frames from a time ago that moves from one to
// another over the block, 2 or more, between frames by a cubic Hermite curve.
func (r *Ring) Read(out []float32, from, to float32) {
	n := len(out)
	if n == 0 {
		return
	}
	most := float32(r.mask - n - 3)
	from, to = min(max(from, 2), most), min(max(to, 2), most)
	const one = 1 << 32
	at := int64(r.at-n+len(r.buf))*one - int64(float64(from)*one)
	step := int64(one) - int64(float64(to-from)*one/float64(n))
	buf, mask := r.buf, r.mask
	for i := range out {
		j := int(at >> 32)
		t := float32(uint32(at)>>8) * (1.0 / (1 << 24))
		at += step
		y0, y1, y2, y3 := buf[(j-1)&mask], buf[j&mask], buf[(j+1)&mask], buf[(j+2)&mask]
		c1 := 0.5 * (y2 - y0)
		c3 := 0.5*(y3-y0) + 1.5*(y1-y2)
		c2 := y0 - y1 + c1 - c3
		out[i] = ((c3*t+c2)*t+c1)*t + y1
	}
}

// Tap adds the block from whole frames ago to out, times a gain.
func (r *Ring) Tap(out []float32, frames int, gain float32) {
	a, b := r.from(frames, len(out))
	for i, v := range a {
		out[i] += gain * v
	}
	out = out[len(a):]
	for i, v := range b {
		out[i] += gain * v
	}
}

// Allpass runs x through Schroeder's allpass, whose echoes are frames apart,
// at least as many as x has, and as loud as the gain makes them.
func (r *Ring) Allpass(x []float32, frames int, gain float32) {
	j, k := (r.at-frames)&r.mask, r.at
	buf, mask := r.buf, r.mask
	for i, v := range x {
		old := buf[(j+i)&mask]
		v -= gain * old
		buf[(k+i)&mask] = v
		x[i] = old + gain*v
	}
	r.at = (k + len(x)) & mask
}

// Clear forgets the past.
func (r *Ring) Clear() { clear(r.buf) }
