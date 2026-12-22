package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("plate", "Plate", "Bright, dense and smooth", newPlate,
		secondsKnob("decay", "Decay", 0.3, 10, 2),
		percentKnob("damping", "Damping", 0, 15),
		percentKnob("diffusion", "Diffusion", 0, 90),
		percentKnob("modulation", "Modulation", 0, 30),
		preDelayKnob(0), lowKnob(220), highKnob(14000), mixKnob(55))
}

// A plate is a sheet of steel: dense at once, bright, with no walls to be
// heard. This is the loop of Jon Dattorro, "Effect Design, Part 1:
// Reverberator and Other Filters" (Journal of the AES, 1997), two halves that
// feed each other, with his lengths and taps. Each side comes in at the half
// that it is heard from first.
type plate struct {
	first  *diffuser
	halves [2]plateHalf
	sweep  float32
	swirl  swirl
}

type plateHalf struct {
	moving, long, still, last *signal.Ring
	at                        float32 // frames of the moving allpass
	bright                    float32
}

// frames turns a length at the rate of the paper into one here.
func frames(count int) int { return count * Rate / 29761 }

var plateLengths = [2][4]int{
	{frames(908), frames(4217), frames(2656), frames(3163)},
	{frames(672), frames(4453), frames(1800), frames(3720)},
}

// plateTaps are where each side listens: in the lines of the half of its own
// and, turned over, of the other one.
var plateTaps = [2][7]int{
	{frames(266), frames(2974), frames(1913), frames(1996), frames(1990), frames(187), frames(1066)},
	{frames(353), frames(3627), frames(1228), frames(2673), frames(2111), frames(335), frames(121)},
}

func newPlate() space {
	plate := &plate{first: newDiffuser(11)}
	for i := range plate.halves {
		lengths := plateLengths[i]
		plate.halves[i] = plateHalf{signal.NewRing(lengths[0] + 4*deepest), signal.NewRing(lengths[1]), signal.NewRing(lengths[2]), signal.NewRing(lengths[3]), float32(lengths[0]), 0}
	}
	return plate
}

func (s *plate) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	s.first.play(left, right, 0.0082*knobs[2])
	s.sweep = cycle(s.sweep, 0.9*float32(count)/Rate)
	depth, damp := 1.6*moving(knobs[3]), smoothing(damping(knobs[1]))
	var back [2][slab]float32
	for i := range s.halves {
		s.halves[i].last.Tap(back[1-i][:count], plateLengths[i][3]-count, 1)
	}
	for i, samples := range [2][]float32{left, right} {
		plateHalf, size := &s.halves[i], plateLengths[i]
		// a share of the loss in each of the two places of the loop
		gain := pass(float32(size[0]+size[1]+size[2]+size[3])/2, knobs[0])
		for j := range samples {
			samples[j] += gain * back[i][j]
		}
		var old [slab]float32
		to := float32(size[0]) + depth*(1+signal.Sine(s.sweep+0.25*float32(i)))
		plateHalf.moving.Read(old[:count], plateHalf.at-float32(count), to-float32(count))
		plateHalf.at = to
		blur := 0.007 * knobs[2]
		for j, v := range old[:count] {
			w := samples[j] + blur*v
			old[j] = v - blur*w
			samples[j] = w
		}
		plateHalf.moving.Write(samples)
		bright := plateHalf.bright
		for j, v := range old[:count] {
			bright += damp * (v - bright)
			old[j] = gain * bright
		}
		plateHalf.bright = bright
		plateHalf.long.Write(old[:count])
		clear(samples)
		plateHalf.long.Tap(samples, size[1], 1)
		plateHalf.still.Allpass(samples, size[2], 0.0055*knobs[2])
		plateHalf.last.Write(samples)
	}
	clear(left)
	clear(right)
	const level = 1.25
	for i, samples := range [2][]float32{left, right} {
		own, other, at := &s.halves[i], &s.halves[1-i], plateTaps[i]
		own.long.Tap(samples, at[0], level)
		own.long.Tap(samples, at[1], level)
		own.still.Tap(samples, at[2], -level)
		own.last.Tap(samples, at[3], level)
		other.long.Tap(samples, at[4], -level)
		other.still.Tap(samples, at[5], -level)
		other.last.Tap(samples, at[6], -level)
	}
	s.swirl.play(left, right, knobs[3]*knobs[3]/10000, 0.9)
}
