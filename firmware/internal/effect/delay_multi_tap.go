package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "multi-tap", Title: "Multi-Tap Delay", Group: "delay",
		About: "A drummer's rhythm of high and low taps instead of one repeat",
		New:   func() Block { return wide(newMultiTap()) },
		Parameters: echoKnobs(1100, 50, 61, cutKnobs(guitarLow, guitarHigh,
			switchKnob("pattern", "Pattern", 4, "even", "clave", "gallop", "triplets", "bounce", "rush"),
			Parameter{Name: "shape", Title: "Shape", Unit: "%", Min: -100, Max: 100, Default: 25},
		)...)})
}

const tapped = 6

// patterns are where the taps of each fall, as shares of the time.
var patterns = [6][tapped]float32{
	{1. / 6, 2. / 6, 3. / 6, 4. / 6, 5. / 6, 1},
	{3. / 16, 6. / 16, 10. / 16, 12. / 16, 14. / 16, 1},
	{3. / 16, 4. / 16, 7. / 16, 8. / 16, 15. / 16, 1},
	{1. / 12, 2. / 12, 6. / 12, 7. / 12, 8. / 12, 1},
	{0.36, 0.62, 0.79, 0.90, 0.96, 1}, // as a ball that comes to rest
	{0.04, 0.10, 0.21, 0.38, 0.64, 1}, // and the other way round
}

// pans are where the taps stand, from 0 on the left to 1 on the right.
var pans = [tapped]float32{0.25, 0.3, 0.7, 0.7, 0.3, 0.7}

// multiTap plays a rhythm of six taps across the sides, low and high in turns as from two
// drums. The last one feeds the
// next round. Its shape is from fading in to fading out.
type multiTap struct {
	echo
	cuts
	line   *signal.Delay
	taps   [tapped]head
	levels [tapped]signal.Smooth
	last   head
	drums  [2][2]signal.OnePole // of the low taps and the high ones, by side
}

func newMultiTap() *multiTap {
	taps := &multiTap{line: newLine(1)}
	for side := range 2 {
		taps.drums[0][side].Tune(500)
		taps.drums[1][side].Tune(1300)
	}
	return taps
}

func (m *multiTap) ProcessStereo(left, right, knobs []float32, context *Context) {
	if m.asleep(left, right, knobs, context) {
		return
	}
	m.tune(knobs[4], knobs[5])
	pattern := &patterns[choice(knobs[6], len(patterns))]
	var levels [tapped]float32
	var power float32
	for i := range levels {
		m.taps[i].aim(m.time * pattern[i])
		// 24 dB from the first to the last at an end
		along := knobs[7] / 100 * (float32(i)/(tapped-1) - 0.5)
		levels[i] = signal.Gain(-24 * along)
		power += levels[i] * levels[i]
	}
	// all together as loud as one, half of which is heard on each side
	loud := 1.5 / float32(math.Sqrt(float64(power)))
	m.last.aim(m.time)
	for i := range left {
		var drums [2][2]float32
		for j := range m.taps {
			v := m.levels[j].Next(loud*levels[j]) * m.taps[j].read(m.line)
			drums[j&1][0] += (1 - pans[j]) * v
			drums[j&1][1] += pans[j] * v
		}
		var wet [2]float32
		for side := range wet {
			low, _ := m.drums[0][side].Process(drums[0][side])
			_, high := m.drums[1][side].Process(drums[1][side])
			wet[side] = 1.3*low + 0.15*drums[0][side] + 1.7*high + 0.15*drums[1][side]
		}
		m.line.Write(signal.Bound(m.cut(0.5*(left[i]+right[i]) + m.back()*m.last.read(m.line))))
		left[i], right[i] = m.mixStereo(left[i], right[i], wet[0], wet[1])
	}
	m.update(len(left))
}
