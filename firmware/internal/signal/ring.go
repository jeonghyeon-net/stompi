package signal

import "github.com/jeonghyeon-net/stompi/firmware/internal/gentle"

// Ring is a line of past frames like Delay, but written and read by the block,
// which is much faster. Times are frames before the frames of the block written
// last. A loop reads before it writes, so there a time is shorter by the
// frames of the block that is yet to come.
type Ring struct {
	frames []float32 // and the first ones once more, so that no block is torn
	mask   int
	at     int // where the next block goes
}

const ringBlock = 64 // the most frames in a block

// NewRing makes a line that can be read from frames ago, in blocks of up to 64.
func NewRing(frames int) *Ring {
	n := 128
	for n < frames+ringBlock+8 {
		n *= 2
	}
	return &Ring{frames: gentle.Make[float32](n + ringBlock), mask: n - 1}
}

// Write puts the next block in.
func (r *Ring) Write(x []float32) {
	copy(r.frames[r.at:], x)
	r.wrote(len(x))
}

// wrote goes on to the place of the next block.
func (r *Ring) wrote(n int) {
	size := r.mask + 1
	if past := r.at + n - size; past > 0 {
		copy(r.frames[:past], r.frames[size:])
	}
	if r.at < ringBlock {
		copy(r.frames[size+r.at:], r.frames[r.at:r.at+n])
	}
	r.at = (r.at + n) & r.mask
}

// from returns the block from frames ago.
func (r *Ring) from(frames, n int) []float32 {
	return r.frames[(r.at-n-frames)&r.mask:][:n]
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
	at := int64(r.at-n+r.mask)*one - int64(float64(from)*one)
	step := int64(one) - int64(float64(to-from)*one/float64(n))
	if n >= 4 {
		glide(&out[0], n/4, &r.frames[0], at, step, r.mask)
		out = out[n&^3:]
		at += int64(n&^3) * step
	}
	for i := range out {
		y := (*[4]float32)(r.frames[int(at>>32)&r.mask:])
		t := float32(uint32(at)) * (1.0 / one)
		at += step
		c1 := 0.5 * (y[2] - y[0])
		c3 := 0.5*(y[3]-y[0]) + 1.5*(y[1]-y[2])
		c2 := y[0] - y[1] + c1 - c3
		out[i] = ((c3*t+c2)*t+c1)*t + y[1]
	}
}

// Tap adds the block from whole frames ago to out, times a gain.
func (r *Ring) Tap(out []float32, frames int, gain float32) {
	past := r.from(frames, len(out))
	fours := len(out) / 4
	if fours > 0 {
		tap(&out[0], &past[0], fours, gain)
	}
	for i := 4 * fours; i < len(out); i++ {
		out[i] += gain * past[i]
	}
}

// Allpass runs x through Schroeder's allpass, whose echoes are frames apart,
// at least as many as x has, and as loud as the gain makes them.
func (r *Ring) Allpass(x []float32, frames int, gain float32) {
	past, next := r.from(frames-len(x), len(x)), r.frames[r.at:][:len(x)]
	fours := len(x) / 4
	if fours > 0 {
		allpass(&x[0], &past[0], &next[0], fours, gain)
	}
	for i := 4 * fours; i < len(x); i++ {
		next[i] = x[i] - gain*past[i]
		x[i] = past[i] + gain*next[i]
	}
	r.wrote(len(x))
}

// Clear forgets the past.
func (r *Ring) Clear() { clear(r.frames) }

// These are in ring_arm64.s.

//go:noescape
func glide(out *float32, fours int, frames *float32, at, step int64, mask int)

//go:noescape
func tap(out, past *float32, fours int, gain float32)

//go:noescape
func allpass(x, past, next *float32, fours int, gain float32)
