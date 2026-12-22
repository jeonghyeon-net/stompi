package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "plasma", Title: "Plasma Arc", Group: "drive",
		About: "The strings strike sparks that jump, crackle and die",
		New:   newPlasma,
		Parameters: driveParameters(percentKnob("voltage", "Voltage", 0, 65), percentKnob("gap", "Gap", 0, 62), percentKnob("crackle", "Crackle", 0, 30),
			percentKnob("tone", "Tone", 0, 60))})
}

// plasma sends the guitar at a few thousand volts through a tube of gas. Nothing
// flows until a wave is high enough to strike an arc, and then all does: what
// comes out are pulses at the tops of both sides, narrower the wider the gap, and
// silence between notes. The arc never strikes twice in the same place, which is
// the crackle.
type plasma struct {
	drive
	coupling, coil, spit signal.OnePole
	loud                 touch
	above, below         signal.Half
	under                [4 * MaxFrames]float32
	gain, gap, crackle   signal.Smooth
	seed                 uint32
	edge, tone           section
}

func newPlasma() Block {
	return &plasma{coupling: pole(70, 1), coil: pole(2600, 1), spit: pole(2500, 1), loud: newTouch(0.002, 0.06), seed: 1}
}

func (p *plasma) Process(samples, knobs []float32, _ *Context) {
	p.edge.aim(signal.Bell, 2200, 0.6, 5)
	p.tone.aim(signal.LowPass, turned(knobs[3], 1200, 10000), 0.7071, 0)
	p.part(samples, knobs)
	p.coupling.HighPass(samples)
	p.coil.LowPass(samples)
	gain := turned(knobs[0], 8, 48)
	values := p.up(samples)
	under := p.under[:len(values)]
	for i, v := range samples {
		p.seed = p.seed*1664525 + 1013904223
		noise, _ := p.spit.Process(float32(p.seed>>16)/32768 - 1)
		gap := (0.0015 + p.gap.Next(knobs[1]/110)*p.loud.next(v)) * (1 + p.crackle.Next(knobs[2]/100)*5*noise)
		k := p.gain.Next(gain)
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
	p.join(samples, knobs, -16.5)
}
