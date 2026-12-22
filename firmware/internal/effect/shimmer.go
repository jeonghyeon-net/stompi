package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("shimmer", "Shimmer", "A tail that climbs in octaves", newShimmer,
		percentKnob("shimmer", "Shimmer", 0, 50),
		switchKnob("interval", "Interval", 0, "octave", "fifth", "octave down", "up and down"),
		secondsKnob("decay", "Decay", 0.8, 10, 5),
		percentKnob("damping", "Damping", 0, 30),
		percentKnob("modulation", "Modulation", 0, 30),
		preDelayKnob(20), lowKnob(150), highKnob(10000), mixKnob(50))
}

// shimmer is a hall whose tail climbs: half the lines of its tank play what
// they hold at another pitch, so it rises by an interval each time that it
// comes round. As the shift is a part of the loop, not a loop around it, it
// cannot run away.
type shimmer struct {
	still [4]float32 // what of each shifted line does not move, taken away
	first *diffuser
	tank  *tank
	up    float32    // level of what is shifted
	heads [4]float32 // where each line is in its grain, from 0 to 1
}

const shimmerGrain = 0.09 * Rate // frames

var shimmerRatios = [][4]float32{{2, 2, 2, 2}, {1.5, 1.5, 1.5, 1.5}, {0.5, 0.5, 0.5, 0.5}, {2, 2, 0.5, 0.5}}

func newShimmer() space {
	shimmer := &shimmer{first: newDiffuser(37), tank: newTank(45, 130), heads: [4]float32{0, 0.13, 0.27, 0.38}}
	for c := range shimmer.heads {
		shimmer.tank.lines[c] = signal.NewRing(int(shimmer.tank.lengths[c] + 2*deepest + shimmerGrain))
	}
	return shimmer
}

func (s *shimmer) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	s.first.play(left, right, 0.6)
	s.tank.read(count, tuning{size: 1, decay: knobs[2], bass: 1, damp: 0.6 * damping(knobs[3]), depth: moving(knobs[4]), rate: 0.8, blur: 0.55})
	wet := signal.Sine(knobs[0] / 400)
	up := 1.15 * wet // the heads lose as much on their way
	dry := float32(math.Sqrt(float64(max(1-wet*wet, 0))))
	way := choice(knobs[1], 4)
	if way == 3 {
		up *= 0.7 // what goes up and down again may meet itself
	}
	for c, ratio := range shimmerRatios[way] {
		output := s.tank.outputs[c][:count]
		for i := range output {
			output[i] *= dry
		}
		// two heads run through the grain, half of it apart, and each is
		// silent when it jumps to the other end
		by := (1 - ratio) * float32(count)
		var shifted [slab]float32
		for half := range 2 {
			at := cycle(s.heads[c], 0.5*float32(half))
			from := s.tank.at[c] + at*shimmerGrain - float32(count)
			var grain [slab]float32
			s.tank.lines[c].Read(grain[:count], from, from+by)
			gain := s.up * hump(at)
			slope := (s.up*hump(min(max(at+by/shimmerGrain, 0), 1)) - gain) / float32(count)
			for i, v := range grain[:count] {
				shifted[i] += (gain + slope*float32(i)) * v
			}
		}
		still := s.still[c]
		for i, v := range shifted[:count] {
			still += 0.015 * (v - still)
			output[i] += v - still
		}
		s.still[c] = still
		s.heads[c] = cycle(s.heads[c], 1+by/shimmerGrain)
	}
	s.up += 0.05 * (up - s.up)
	s.tank.write(left, right)
}

// hump rises from 0 to 1 and falls again while at goes from 0 to 1, as sin²;
// two of them half apart sum to 1.
func hump(at float32) float32 {
	s := signal.Sine(0.5 * at)
	return s * s
}
