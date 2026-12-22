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
	converter := &Converter{phases: to / a, step: from / a}
	if from < 8000 || to < 8000 || converter.phases > 640 || converter.step > 640 {
		return nil, fmt.Errorf("a sound of %d Hz cannot play at %d Hz", from, to)
	}
	// a sinc in a Kaiser window that takes away 80 dB; what it lets fold is
	// above what it lets pass
	least := float64(min(from, to))
	pass := min(20000, 0.45*least)
	stop := least - pass
	converter.taps = (int(72/(14.36*(stop-pass)/float64(from))) + 4) &^ 3
	response := make([]float32, converter.taps*converter.phases)
	const beta = 7.86
	cut := least / float64(from) / float64(converter.phases) // of half the rate that the phases make
	for i := range response {
		distance := float64(i) - float64(len(response)-1)/2
		place := distance / float64(len(response)) * 2
		response[i] = float32(math.Sin(math.Pi*cut*distance) / distance * bessel(beta*math.Sqrt(1-place*place)))
	}
	response = MinimumPhase(response)
	converter.filter = make([]float32, len(response))
	for p := range converter.phases {
		var sum float32 // each lets a constant pass as it is
		for k := range converter.taps {
			sum += response[k*converter.phases+p]
		}
		for k := range converter.taps {
			converter.filter[p*converter.taps+converter.taps-1-k] = response[k*converter.phases+p] / sum
		}
	}
	converter.past = make([]float32, converter.taps+4096)
	converter.Settle(0)
	return converter, nil
}

// Settle takes a level as what has always come in.
func (c *Converter) Settle(level float32) {
	c.end, c.next, c.phase = c.taps, c.taps, 0
	for i := range c.end {
		c.past[i] = level
	}
}

// Follow takes the state of another converter between the same rates.
func (c *Converter) Follow(other *Converter) {
	past := c.past
	copy(past, other.past)
	*c = *other
	c.past = past
}

// Process takes in samples, 2048 at most, and puts those that follow
// from them at the other rate in output, as many as fit. It returns how many.
func (c *Converter) Process(output, samples []float32) (count int) {
	if c.end+len(samples) > len(c.past) {
		from := c.next - c.taps + 1
		copy(c.past, c.past[from:c.end])
		c.end -= from
		c.next -= from
	}
	c.end += copy(c.past[c.end:], samples)
	for ; count < len(output) && c.next < c.end; count++ {
		output[count] = dot(&c.past[c.next-c.taps+1], &c.filter[c.phase*c.taps], c.taps)
		c.phase += c.step
		c.next += c.phase / c.phases
		c.phase %= c.phases
	}
	return count
}
