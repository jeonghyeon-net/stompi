package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("shimmer", "Shimmer", "A tail that climbs in octaves", -2.4, newShimmer,
		percentKnob("shimmer", "Shimmer", 0, 55),
		switchKnob("interval", "Interval", 0, "octave", "fifth", "octave down", "up and down"),
		secondsKnob("decay", "Decay", 0.8, 12, 6),
		percentKnob("damping", "Damping", 0, 15),
		percentKnob("modulation", "Modulation", 0, 30),
		preDelayKnob(20), lowKnob(200), highKnob(12000, 12000), mixKnob(58))
}

// shimmer is a hall whose tail climbs: half the lines of its tank play what
// they hold at another pitch, so it rises by an interval each time that it
// comes round. As the shift is a part of the loop, not a loop around it, it
// cannot run away.
type shimmer struct {
	first  *diffuser
	tank   *tank
	up     float32 // level of what is shifted
	voices [4]shimmerVoice
}

// shimmerVoice plays a line at another pitch. Two heads run through a grain, half
// of it apart, and each is silent when it jumps to the other end. It lands
// where the sound is most like what the other one plays, so that the two swell
// into each other and do not beat.
type shimmerVoice struct {
	at        float32    // where the first head is in the grain, from 0 to 1
	late      [2]float32 // frames that each head is behind its place
	low, dull float32
}

const (
	shimmerGrain   = 0.3 * Rate // frames
	shimmerStep    = 4          // frames to one that the search looks at
	shimmerSearch  = 168        // of those: how far it looks, the period of 71 Hz
	shimmerCompare = 256        // of those: how much sound it compares
)

var shimmerRatios = [][4]float32{{2, 2, 2, 2}, {1.5, 1.5, 1.5, 1.5}, {0.5, 0.5, 0.5, 0.5}, {2, 2, 0.5, 0.5}}

func newShimmer() space {
	shimmer := &shimmer{first: newDiffuser(37), tank: newTank(45, 130)}
	for c := range shimmer.voices {
		shimmer.voices[c].at = 0.12 * float32(c)
		shimmer.tank.lines[c] = signal.NewRing(int(shimmer.tank.lengths[c] + 2*deepest + shimmerGrain + shimmerStep*(2*shimmerSearch+shimmerCompare)))
	}
	return shimmer
}

func (s *shimmer) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	s.first.play(left, right, 0.7, knobs[2])
	s.tank.read(count, tuning{size: 1, decay: knobs[2], bass: 1, damp: damping(knobs[3]), depth: moving(knobs[4]), rate: 0.8, blur: 0.6})
	wet := signal.Sine(knobs[0] / 400)
	up := wet * pass(shimmerGrain/2, knobs[2]) // the grain makes the way longer
	dry := float32(math.Sqrt(float64(max(1-wet*wet, 0))))
	way := choice(knobs[1], 4)
	if way == 3 {
		up *= 0.7 // what goes up and down again may meet itself
	}
	up = s.up + 0.05*(up-s.up)
	for c, ratio := range shimmerRatios[way] {
		output := s.tank.outputs[c][:count]
		var shifted [slab]float32
		s.voices[c].play(shifted[:count], s.tank.lines[c], s.tank.at[c], ratio)
		by := (up - s.up) / float32(count)
		for i, v := range shifted[:count] {
			output[i] = dry*output[i] + (s.up+by*float32(i))*v
		}
	}
	s.up = up
	s.tank.write(left, right)
}

// play adds what a line holds from a time ago on, at a ratio of its pitch.
func (v *shimmerVoice) play(out []float32, line *signal.Ring, ago, ratio float32) {
	count := float32(len(out))
	by := (1 - ratio) * count
	next := cycle(v.at, 1+by/shimmerGrain)
	for head := range v.late {
		half := 0.5 * float32(head)
		at, to := cycle(v.at, half), cycle(next, half)
		from := ago + at*shimmerGrain + v.late[head] - count
		var grain [slab]float32
		line.Read(grain[:len(out)], from, from+by)
		gain := hump(at)
		slope := (hump(min(max(at+by/shimmerGrain, 0), 1)) - gain) / count
		for i, sample := range grain[:len(out)] {
			out[i] += (gain + slope*float32(i)) * sample
		}
		if (to > at) != (by > 0) {
			other := cycle(next, 0.5-half)*shimmerGrain + v.late[1-head]
			v.late[head] = other - to*shimmerGrain + like(line, ago+other, ago+to*shimmerGrain)
		}
	}
	v.at = next
	for i, sample := range out {
		v.dull += 0.45 * (sample - v.dull) // above 4.5 kHz
		v.low += 0.015 * (v.dull - v.low)
		out[i] = v.dull - v.low
	}
}

// like returns how many frames before one time ago the sound is most like that
// of another, less the frames between the two.
func like(line *signal.Ring, other, ago float32) float32 {
	var sound [shimmerCompare]float32
	var past [shimmerCompare + shimmerSearch + signal.Lags]float32
	thin(sound[:], line, int(other))
	thin(past[:], line, int(ago))
	var all [shimmerSearch]float32
	likeness(all[:], sound[:], past[:], 1)
	place := loudest(all[:])
	back := float32(place)
	if place > 0 && place < len(all)-1 {
		back += vertex(-all[place-1], -all[place], -all[place+1])
	}
	return float32(int(ago)-int(other)) + shimmerStep*back
}

// thin fills out with the sound up to a time ago, few frames of it.
func thin(out []float32, line *signal.Ring, ago int) {
	for end := len(out); end > 0; end -= 8 {
		var block [8 * shimmerStep]float32
		line.Tap(block[:], ago, 1)
		for i := range 8 {
			four := block[shimmerStep*i:][:shimmerStep]
			out[end-8+i] = four[0] + four[1] + four[2] + four[3]
		}
		ago += len(block)
	}
}

// hump rises from 0 to 1 and falls again while at goes from 0 to 1, as sin²;
// two of them half apart sum to 1.
func hump(at float32) float32 {
	s := signal.Sine(0.5 * at)
	return s * s
}
