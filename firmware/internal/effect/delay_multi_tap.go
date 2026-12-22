package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "multi-tap", Title: "Multi-Tap Delay", Group: "delay",
		About: "A rhythm of taps instead of one repeat",
		New:   func() Block { return wide(newMultitap()) },
		Params: echoKnobs(1000, 35, 50, cutKnobs(80, 9000,
			switchKnob("pattern", "Pattern", 1, "even", "clave", "gallop", "triplets", "bounce", "rush"),
			Param{Name: "shape", Title: "Shape", Unit: "%", Min: -100, Max: 100, Default: -30},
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
var pans = [tapped]float32{0.1, 0.9, 0.3, 0.7, 0, 1}

// multitap plays a rhythm of six taps across the sides. The last one feeds the
// next round. Its shape is from fading in to fading out.
type multitap struct {
	echo
	cuts
	line   *signal.Delay
	taps   [tapped]head
	levels [tapped]signal.Smooth
	last   head
}

func newMultitap() *multitap {
	return &multitap{line: newLine(1)}
}

func (m *multitap) ProcessStereo(l, r, p []float32, c *Context) {
	if m.asleep(l, r, p, c) {
		return
	}
	m.tune(p[4], p[5])
	pattern := &patterns[choice(p[6], len(patterns))]
	var levels [tapped]float32
	for i := range levels {
		m.taps[i].aim(m.time * pattern[i])
		// 24 dB from the first to the last at an end
		along := p[7] / 100 * (float32(i)/(tapped-1) - 0.5)
		levels[i] = min(signal.Gain(-24*along), 1.5) * 0.7
	}
	m.last.aim(m.time)
	for i := range l {
		var left, right float32
		for j := range m.taps {
			v := m.levels[j].Next(levels[j]) * m.taps[j].read(m.line)
			right += pans[j] * v
			left += (1 - pans[j]) * v
		}
		m.line.Write(signal.Bound(m.cut(0.5*(l[i]+r[i]) + m.back()*m.last.read(m.line))))
		l[i], r[i] = m.mix2(l[i], r[i], left, right)
	}
	m.update(len(l))
}
