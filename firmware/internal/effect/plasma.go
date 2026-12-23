package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "plasma", Title: "Plasma Arc", Group: "drive",
		About: "The strings strike sparks that jump, crackle and die",
		New:   newPlasma,
		Parameters: driveParameters(percentKnob("voltage", "Voltage", 0, 65), percentKnob("gap", "Gap", 0, 75), percentKnob("crackle", "Crackle", 0, 25),
			percentKnob("tone", "Tone", 0, 60))})
}

// plasma sends the guitar at a few thousand volts through a tube of gas. Nothing
// flows until a wave is high enough to strike an arc, and then all does: what
// comes out are pulses at the tops of both sides, narrower the wider the gap, and
// silence between notes. As a note dies ever more arcs fail to strike, which is the
// crackle.
type plasma struct {
	drive
	coupling, coil     signal.OnePole
	loud               touch
	above, below       signal.Half
	under              [4 * MaxFrames]float32
	gain, gap, crackle signal.Smooth
	last               float32
	most               float32 // how loud it was at most in the last seconds
	lately             float32
	seed               uint32
	failed             bool // the arc of this wave
	edge, tone         section
}

func newPlasma() Block {
	return &plasma{coupling: pole(120, 1), coil: pole(5000, 1), loud: newTouch(0.02, 0.02), seed: 1}
}

func (p *plasma) Process(samples, knobs []float32, _ *Context) {
	p.edge.aim(signal.HighShelf, 2500, 0.6, 14)
	p.tone.aim(signal.LowPass, turned(knobs[3], 1200, 10000), 0.7071, 0)
	p.part(samples, knobs)
	p.coupling.HighPass(samples)
	p.coil.LowPass(samples)
	gain := turned(knobs[0], 15, 300)
	values := p.up(samples)
	under := p.under[:len(values)]
	for i, v := range samples {
		loud, crackle := p.loud.next(v), p.crackle.Next(knobs[2]/100)
		p.lately += 0.0004 * (loud - p.lately)
		if p.most = max(p.most*(1-1.0/(8*Rate)), loud); loud > 1.7*p.lately {
			p.most = loud // a new pick
		}
		if v*p.last <= 0 { // a new wave, a new arc
			p.seed = p.seed*1664525 + 1013904223
			fails := 0.7 * crackle / (crackle + 0.7) * p.most / (loud + 1e-5)
			p.failed = float32(p.seed>>16)/65536 < min(fails*fails*fails*fails, 0.8)
		}
		p.last = v
		gap := 0.06/gain + p.gap.Next(knobs[1]/75)*loud
		if p.failed {
			gap = 10
		}
		k := p.gain.Next(gain)
		k /= 1 + 0.25*k*loud
		for j := 4 * i; j < 4*i+4; j++ {
			values[j], under[j] = k*(values[j]-gap), k*(-values[j]-gap)
		}
	}
	p.above.Process(values)
	p.below.Process(under)
	for i, v := range under {
		values[i] -= v
	}
	p.down(samples, values)
	filtered(samples, &p.edge, &p.tone)
	p.join(samples, knobs, -17.4-0.075*(knobs[0]-65)+0.07*(knobs[1]-75))
}
