package signal

import (
	"fmt"
	"math"
)

// Converter changes the rate of a sound in the audio loop. It is a low pass of
// minimum phase, which delays the sound by only a few frames, at the phases
// that the ratio of the rates needs.
type Converter struct {
	taps, phases, step int       // a frame out is step phases after the one before
	filter             []float32 // of each phase, the oldest tap first
	past               []float32
	end                int // of what has come in, in past
	next, phase        int // the next frame out lies this far, in phases, after next in past
}

// NewConverter makes a converter between two rates, in frames a second.
func NewConverter(from, to int) (*Converter, error) {
	a, b := from, to
	for b > 0 {
		a, b = b, a%b
	}
	c := &Converter{phases: to / a, step: from / a}
	if from < 8000 || to < 8000 || c.phases > 640 || c.step > 640 {
		return nil, fmt.Errorf("a sound of %d Hz cannot play at %d Hz", from, to)
	}
	// a sinc in a Kaiser window that takes away 80 dB; what it lets fold is
	// above what it lets pass
	least := float64(min(from, to))
	pass := min(20000, 0.45*least)
	stop := least - pass
	c.taps = (int(72/(14.36*(stop-pass)/float64(from))) + 4) &^ 3
	h := make([]float32, c.taps*c.phases)
	const beta = 7.86
	cut := least / float64(from) / float64(c.phases) // of half the rate that the phases make
	for i := range h {
		d := float64(i) - float64(len(h)-1)/2
		r := d / float64(len(h)) * 2
		h[i] = float32(math.Sin(math.Pi*cut*d) / d * bessel(beta*math.Sqrt(1-r*r)))
	}
	h = MinimumPhase(h)
	c.filter = make([]float32, len(h))
	for p := range c.phases {
		var sum float32 // each lets a constant pass as it is
		for k := range c.taps {
			sum += h[k*c.phases+p]
		}
		for k := range c.taps {
			c.filter[p*c.taps+c.taps-1-k] = h[k*c.phases+p] / sum
		}
	}
	c.past = make([]float32, c.taps+4096)
	c.Settle(0)
	return c, nil
}

// Settle takes x as what has always come in.
func (c *Converter) Settle(x float32) {
	c.end, c.next, c.phase = c.taps, c.taps, 0
	for i := range c.end {
		c.past[i] = x
	}
}

// Follow takes the state of another converter between the same rates.
func (c *Converter) Follow(other *Converter) {
	past := c.past
	copy(past, other.past)
	*c = *other
	c.past = past
}

// Process takes in the frames of x, 2048 at most, and puts those that follow
// from them at the other rate in y, as many as fit. It returns how many.
func (c *Converter) Process(y, x []float32) (n int) {
	if c.end+len(x) > len(c.past) {
		from := c.next - c.taps + 1
		copy(c.past, c.past[from:c.end])
		c.end -= from
		c.next -= from
	}
	c.end += copy(c.past[c.end:], x)
	for ; n < len(y) && c.next < c.end; n++ {
		y[n] = dot(&c.past[c.next-c.taps+1], &c.filter[c.phase*c.taps], c.taps)
		c.phase += c.step
		c.next += c.phase / c.phases
		c.phase %= c.phases
	}
	return n
}
