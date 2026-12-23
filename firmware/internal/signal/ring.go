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
	size := 128
	for size < frames+ringBlock+8 {
		size *= 2
	}
	return &Ring{frames: gentle.Make[float32](size + ringBlock), mask: size - 1}
}

// Write puts the next block in.
func (r *Ring) Write(samples []float32) {
	copy(r.frames[r.at:], samples)
	r.wrote(len(samples))
}

// wrote goes on to the place of the next block.
func (r *Ring) wrote(count int) {
	size := r.mask + 1
	if past := r.at + count - size; past > 0 {
		copy(r.frames[:past], r.frames[size:])
	}
	if r.at < ringBlock {
		copy(r.frames[size+r.at:], r.frames[r.at:r.at+count])
	}
	r.at = (r.at + count) & r.mask
}

// from returns the block from frames ago.
func (r *Ring) from(frames, count int) []float32 {
	return r.frames[(r.at-count-frames)&r.mask:][:count]
}

// Read fills out with the frames from a time ago that moves from one to
// another over the block, 2 or more, between frames by a cubic Hermite curve.
func (r *Ring) Read(out []float32, from, to float32) {
	count := len(out)
	if count == 0 {
		return
	}
	most := float32(r.mask - count - 3)
	from, to = min(max(from, 2), most), min(max(to, 2), most)
	const one = 1 << 32
	at := int64(r.at-count+r.mask)*one - int64(float64(from)*one)
	step := int64(one) - int64(float64(to-from)*one/float64(count))
	if count >= 4 {
		glide(&out[0], count/4, &r.frames[0], at, step, r.mask)
		out = out[count&^3:]
		at += int64(count&^3) * step
	}
	for i := range out {
		near := (*[4]float32)(r.frames[int(at>>32)&r.mask:])
		part := float32(uint32(at)) * (1.0 / one)
		at += step
		c1 := 0.5 * (near[2] - near[0])
		c3 := 0.5*(near[3]-near[0]) + 1.5*(near[1]-near[2])
		c2 := near[0] - near[1] + c1 - c3
		out[i] = ((c3*part+c2)*part+c1)*part + near[1]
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

// Allpass runs samples through Schroeder's allpass, whose echoes are frames apart,
// at least as many as samples has, and as loud as the gain makes them. In a loop
// they lose what the loop loses in their time, down to keep, or what lingers in
// them would ring on longer than the rest.
func (r *Ring) Allpass(samples []float32, frames int, gain, keep float32) {
	past, next := r.from(frames-len(samples), len(samples)), r.frames[r.at:][:len(samples)]
	fours := len(samples) / 4
	if fours > 0 {
		allpass(&samples[0], &past[0], &next[0], fours, gain, keep)
	}
	for i := 4 * fours; i < len(samples); i++ {
		old := keep * past[i]
		next[i] = samples[i] - gain*old
		samples[i] = old + gain*next[i]
	}
	r.wrote(len(samples))
}

// Turn is an Allpass whose gain moves from one to another over the block.
func (r *Ring) Turn(samples []float32, frames int, from, to, keep float32) {
	past, next := r.from(frames-len(samples), len(samples)), r.frames[r.at:][:len(samples)]
	by := (to - from) / float32(len(samples))
	for i, v := range samples {
		from += by
		old := keep * past[i]
		next[i] = v - from*old
		samples[i] = old + from*next[i]
	}
	r.wrote(len(samples))
}

// Clear forgets the past.
func (r *Ring) Clear() { clear(r.frames) }

// These are in ring_arm64.s.

//go:noescape
func glide(out *float32, fours int, frames *float32, at, step int64, mask int)

//go:noescape
func tap(out, past *float32, fours int, gain float32)

//go:noescape
func allpass(input, past, next *float32, fours int, gain, keep float32)
