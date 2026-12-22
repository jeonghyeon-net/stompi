package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "tube", Title: "Tube Preamp", Group: "drive",
		About: "A tube stage to bias from warm to starved",
		New:   newTube,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 70), percentKnob("bias", "Bias", 0, 40), percentKnob("sag", "Sag", 0, 80),
			percentKnob("tone", "Tone", 0, 52))})
}

// tube is two triodes in a row, reduced to what the ear knows them by. The grid
// conducts when it is driven above 0 and charges its capacitor, which pushes
// the tube towards cutoff for a moment after; a cold bias starts it there, and
// clips one side early; and the supply sags under a loud note and comes back,
// which squeezes the attack and lets the note bloom. See Pakarinen and Yeh, "A
// review of digital techniques for modeling vacuum-tube guitar amplifiers"
// (Computer Music Journal, 2009).
type tube struct {
	drive
	between, miller signal.OnePole
	tone, body, top section
	gain, sag       signal.Smooth
	load            signal.Envelope
	charge          float32
	first, last     uneven
}

func newTube() Block {
	tube := &tube{between: pole(40, 4), miller: pole(9000, 4)}
	tube.load.Times(0.01, 0.15)
	return tube
}

func (t *tube) Process(samples, knobs []float32, _ *Context) {
	t.body.aim(signal.Bell, 250, 0.6, 6.5)
	t.top.aim(signal.LowPass, 6500, 0.7071, 0)
	t.tone.aim(signal.HighShelf, 1200, 0.5, 0.3*(knobs[3]-50))
	t.part(samples, knobs)
	gain := turned(knobs[0], 12, 60)
	for i, value := range samples {
		g := t.gain.Next(gain)
		supply := 1 / (1 + t.sag.Next(knobs[2]/100)*30*t.load.Next(value))
		value = g*value*supply - t.charge
		// 5 ms to charge, 100 ms to leak away
		if value > 1 {
			t.charge += (1.0 / 240) * (value - 1)
		}
		t.charge -= (1.0 / 4800) * t.charge
		samples[i] = value
	}
	values := t.up(samples)
	t.first.process(values, 0.024*(knobs[1]-100))
	t.between.HighPass(values)
	t.miller.LowPass(values)
	for i := range values {
		values[i] *= 3
	}
	t.last.process(values, 0.4)
	t.down(samples, values)
	filtered(samples, &t.body, &t.top, &t.tone)
	t.join(samples, knobs, -14-0.1*knobs[1])
}
