package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("plate", "Plate", "Bright, dense and smooth", -6.5, newPlate,
		secondsKnob("decay", "Decay", 0.3, 12, 3.5),
		percentKnob("damping", "Damping", 0, 6),
		percentKnob("diffusion", "Diffusion", 0, 90),
		percentKnob("modulation", "Modulation", 0, 30),
		preDelayKnob(0), lowKnob(250), highKnob(12000, 12000), mixKnob(62))
}

// A plate is a sheet of steel: dense at once, bright, with no walls to be
// heard. This is the loop of Jon Dattorro, "Effect Design, Part 1:
// Reverberator and Other Filters" (Journal of the AES, 1997), two halves that
// feed each other, with his lengths and taps. Each side comes in at the half
// that it is heard from first.
type plate struct {
	level  float32
	dense  float32 // its diffusion, from 0 to 1
	near   float32 // levels of the first echoes and of all others
	far    float32
	first  *diffuser
	halves [2]plateHalf
	sweep  float32
	depth  float32 // frames by which its lines move
	soft   [2]float32
	even   *steadier
}

type plateHalf struct {
	moving, long, still, last *signal.Ring
	at, end                   float32 // frames of the moving allpass and of the long line
	bright                    float32
	back, blur, keep          float32 // gains just now
	gain, smear               float32
}

// frames turns a length at the rate of the paper into one here.
func frames(count int) int { return count * Rate / 29761 }

var plateLengths = [2][4]int{
	{frames(908), frames(4217), frames(2656), frames(3163)},
	{frames(672), frames(4453), frames(1800), frames(3720)},
}

// plateTaps are where each side listens: twice in each line of the half of its
// own and, turned over, of the other one. He listens inside the allpasses too,
// which rings at their one period.
var plateTaps = [2][8]int{
	{frames(266), frames(2974), frames(1996), frames(611), frames(1990), frames(3863), frames(1066), frames(2417)},
	{frames(353), frames(3627), frames(2673), frames(1153), frames(2111), frames(4007), frames(121), frames(1879)},
}

func newPlate() space {
	plate := &plate{first: newDiffuser(11), even: newSteadier(0, 1.9)}
	for i := range plate.halves {
		lengths := plateLengths[i]
		plate.halves[i] = plateHalf{moving: signal.NewRing(lengths[0] + 5*deepest), long: signal.NewRing(lengths[1] + 3*deepest), still: signal.NewRing(lengths[2]), last: signal.NewRing(lengths[3]), at: float32(lengths[0]), end: float32(lengths[1])}
	}
	return plate
}

func (s *plate) steadied() *steadier { return s.even }

// color is the sizzle of the steel, which swings little below.
func (s *plate) color() [2]signal.Curve {
	return [2]signal.Curve{signal.LowShelf.At(400, 0.7, -5), signal.HighShelf.At(2600, 0.7, 7)}
}

func (s *plate) play(left, right, knobs []float32, _ *Context) {
	count := len(left)
	soft := smoothing(damping(knobs[1]))
	for side, samples := range [2][]float32{left, right} {
		for i, v := range samples {
			s.soft[side] += soft * (v - s.soft[side])
			samples[i] = s.soft[side]
		}
	}
	if s.near == 0 {
		s.dense = knobs[2] / 100
	}
	if s.dense += 0.06 * (knobs[2]/100 - s.dense); max(s.dense-knobs[2]/100, knobs[2]/100-s.dense) < 1e-4 {
		s.dense = knobs[2] / 100
	}
	s.first.play(left, right, 0.82*s.dense, knobs[0])
	s.sweep = cycle(s.sweep, 0.9*float32(count)/Rate)
	depth, damp := 2.4*moving(knobs[3]), smoothing(damping(1.3*knobs[1]))
	if s.depth == 0 {
		s.depth = depth
	}
	s.depth += min(max(depth-s.depth, -2), 2)
	depth = s.depth
	loop := pass(Rate*0.36, knobs[0])
	var back [2][slab]float32
	for i := range s.halves {
		s.halves[i].last.Tap(back[1-i][:count], plateLengths[i][3]-count, 1)
	}
	for i, samples := range [2][]float32{left, right} {
		half, size := &s.halves[i], plateLengths[i]
		gain, by := toward(&half.back, pass(float32(plateLengths[1-i][3]), knobs[0]), count)
		for j := range samples {
			gain += by
			samples[j] += gain * back[i][j]
		}
		var old [slab]float32
		to := float32(size[0]) + depth*(1+signal.Sine(s.sweep+0.25*float32(i)))
		half.moving.Read(old[:count], half.at-float32(count), to-float32(count))
		half.at = to
		blur, more := toward(&half.blur, 0.7*s.dense, count)
		keep, longer := toward(&half.keep, pass(float32(size[0]), knobs[0]), count)
		for j, v := range old[:count] {
			blur += more
			keep += longer
			v *= keep
			w := samples[j] + blur*v
			old[j] = v - blur*w
			samples[j] = w
		}
		half.moving.Write(samples)
		half.long.Write(old[:count])
		to = float32(size[1]) + 0.5*depth*(1+signal.Sine(s.sweep+0.25*float32(i)+0.6))
		half.long.Read(samples, half.end, to)
		half.end = to
		gain, by = toward(&half.gain, pass(float32(size[1]), knobs[0]), count)
		bright := half.bright
		for j, v := range samples {
			gain += by
			bright += damp * (gain*v - bright)
			samples[j] = bright
		}
		half.bright = bright
		smear, again := half.smear, pass(float32(size[2]), knobs[0])
		if half.smear = 0.55 * s.dense; smear == half.smear {
			half.still.Allpass(samples, size[2], smear, again)
		} else {
			half.still.Turn(samples, size[2], smear, half.smear, again)
		}
		half.last.Write(samples)
	}
	clear(left)
	clear(right)
	var first [2][slab]float32
	for i, samples := range [2][]float32{left, right} {
		own, other, at := &s.halves[i], &s.halves[1-i], plateTaps[i]
		for j, frames := range at {
			line, gain, heard := [4]*signal.Ring{own.long, own.last, other.long, other.last}[j/2], float32(1), samples
			if j >= 4 {
				gain = -1
			}
			if j%4 == 0 {
				heard = first[i][:count]
			}
			line.Tap(heard, frames, gain)
		}
	}
	s.level = risen(s.level, 1.25*evened(loop), count)
	// with little diffusion only the first echo of each half is left, and rattles
	near, far := s.level*(2-s.dense), s.level*s.dense
	ramp(first[0][:count], first[1][:count], s.near, near)
	ramp(left, right, s.far, far)
	s.near, s.far = near, far
	for i := range left {
		left[i] += first[0][i]
		right[i] += first[1][i]
	}
}

// toward returns the gain of the last block, and what brings it to that of this
// one frame by frame.
func toward(gain *float32, to float32, count int) (from, by float32) {
	from, *gain = *gain, to
	return from, (to - from) / float32(count)
}
