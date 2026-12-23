// Package latency measures how long a sound takes from the output of the pedal
// back to its input: through a cable, or through what little the converters
// hear of each other without one. It plays a noise that repeats and adds up what
// comes in, period by period, until the noise stands out of everything else.
package latency

import "math"

// period is that of the longest sequence of a register of 12 bits, which is
// like nothing but itself: shifted by any number of frames it adds up to -1.
const period = 1<<12 - 1

type Meter struct {
	sequence [period]int32 // 1 and -1
	sums     [period]int64
	level    int32
	frame    int
}

// New makes a meter that plays at a level in dBFS.
func New(decibels float64) *Meter {
	meter := &Meter{level: int32(math.Pow(10, decibels/20) * math.MaxInt32)}
	for i, register := 0, 1; i < period; i++ {
		meter.sequence[i] = int32(register&1)*2 - 1
		register = register>>1 | (register^register>>1^register>>4^register>>6)&1<<11
	}
	return meter
}

// Run takes frames of two channels, of which the left counts, and puts the noise
// in their place.
func (m *Meter) Run(frames []int32) {
	for i := 0; i < len(frames); i += 2 {
		at := m.frame % period
		if m.frame >= 2*period { // the converters have settled
			m.sums[at] += int64(frames[i])
		}
		frames[i] = m.level * m.sequence[at]
		frames[i+1] = frames[i]
		m.frame++
	}
}

// Result is how many frames the noise was late, how loud it came back against
// how it went out, in dB, and how many times it stood out of the rest: less than
// 6 is chance.
type Result struct {
	Frames   int
	Decibels float64
	Clear    float64
}

func (m *Meter) Result() (result Result) {
	var most, power float64
	for late := range period {
		var sum int64
		for i, v := range m.sums {
			sum += v * int64(m.sequence[(i-late+period)%period])
		}
		value := math.Abs(float64(sum))
		power += value * value
		if value > most {
			most, result.Frames = value, late
		}
	}
	if most == 0 { // nothing at all came in
		return result
	}
	result.Clear = most / math.Sqrt((power-most*most)/(period-1))
	result.Decibels = 20 * math.Log10(most/float64(m.frame-2*period)/float64(m.level))
	return result
}
