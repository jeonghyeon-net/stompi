package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "tube", Title: "Tube Preamp", Group: "drive",
		About: "A thick, dark tube that gasps under the pick and swells back",
		New:   newTube,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 65), percentKnob("bias", "Bias", 0, 55), percentKnob("sag", "Sag", 0, 70),
			percentKnob("tone", "Tone", 0, 35))})
}

// tube is two triodes in a row, reduced to what the ear knows them by. The grid
// conducts when it is driven above 0 and charges its capacitor, which pushes
// the tube towards cutoff for a moment after; a cold bias starts it there, and
// clips one side early; and the supply gives in, slowly to loud playing and by much to
// a pick, after which the note swells back. See Pakarinen and Yeh, "A
// review of digital techniques for modeling vacuum-tube guitar amplifiers"
// (Computer Music Journal, 2009).
type tube struct {
	drive
	between, miller signal.OnePole
	tone, body, top section
	gain, sag       signal.Smooth
	strike          strike
	charge          float32
	load            signal.Envelope
	supply          [MaxFrames]float32
	first, last     uneven
}

func newTube() Block {
	tube := &tube{between: pole(40, 4), miller: pole(9000, 4), strike: newStrike(0.13)}
	tube.load.Times(0.002, 0.3)
	tube.strike.level.Times(0.002, 0.12)
	return tube
}

func (t *tube) Process(samples, knobs []float32, _ *Context) {
	t.body.aim(signal.Bell, 270, 0.7, 2+0.14*knobs[2])
	t.top.aim(signal.LowPass, turned(knobs[2], 9000, 3900), 0.7071, 0)
	t.tone.aim(signal.HighShelf, 1200, 0.5, 0.3*(knobs[3]-50))
	t.part(samples, knobs)
	gain := turned(knobs[0], 3, 150)
	for i, value := range samples {
		g, sag := t.gain.Next(gain), t.sag.Next(knobs[2]/100)
		strike := t.strike.next(value)
		supply := signal.Exp2(-1.3*sag*strike) / (1 + 0.8*sag*signal.Bent(0.5*g*t.load.Next(value)))
		t.supply[i] = supply
		value = g*value*supply - t.charge - 0.3*sag*strike
		// 10 ms to charge, 100 ms to leak away
		if value > 1 {
			t.charge += (1.0 / 480) * (value - 1)
		}
		t.charge -= (1.0 / 4800) * t.charge
		samples[i] = value
	}
	values := t.up(samples)
	t.first.process(values, 0.022*(knobs[1]-100))
	t.between.HighPass(values)
	t.miller.LowPass(values)
	for i := range values {
		values[i] *= 3
	}
	t.last.process(values, 0.1)
	t.down(samples, values)
	for i, supply := range t.supply[:len(samples)] {
		samples[i] *= supply
	}
	filtered(samples, &t.body, &t.top, &t.tone)
	t.join(samples, knobs, -16.2-0.1*knobs[1]+0.045*(70-knobs[2]))
}
