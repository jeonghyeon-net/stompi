package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "tube", Title: "Tube Preamp", Group: "drive",
		About: "A tube stage to bias from warm to starved",
		New:   newTube,
		Params: driveParams(percentKnob("gain", "Gain", 0, 75), percentKnob("bias", "Bias", 0, 40), percentKnob("sag", "Sag", 0, 60),
			percentKnob("tone", "Tone", 0, 50))})
}

// tube is two triodes in a row, reduced to what the ear knows them by. The grid
// conducts when it is driven above 0 and charges its capacitor, which pushes
// the tube towards cutoff for a moment after; a cold bias starts it there, and
// clips one side early; and the supply sags under a loud note and comes back,
// which squeezes the attack and lets the note bloom. See Pakarinen and Yeh, "A review of digital
// techniques for modeling vacuum-tube guitar amplifiers" (Computer Music
// Journal, 2009).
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
	t := &tube{between: pole(40, 4), miller: pole(9000, 4)}
	t.load.Times(0.01, 0.15)
	return t
}

func (t *tube) Process(x, p []float32, _ *Context) {
	t.body.aim(signal.Bell, 350, 0.6, 9)
	t.top.aim(signal.LowPass, 5000, 0.7071, 0)
	t.tone.aim(signal.HighShelf, 1200, 0.5, 0.3*(p[3]-50))
	t.part(x, p)
	gain := turned(p[0], 1, 60)
	for i, v := range x {
		g := t.gain.Next(gain)
		supply := 1 / (1 + t.sag.Next(p[2]/100)*30*t.load.Next(v))
		v = g*v*supply - t.charge
		// 5 ms to charge, 100 ms to leak away
		if v > 1 {
			t.charge += (1.0 / 240) * (v - 1)
		}
		t.charge -= (1.0 / 4800) * t.charge
		x[i] = v
	}
	v := t.up(x)
	t.first.process(v, 0.024*(p[1]-100))
	t.between.HighPass(v)
	t.miller.LowPass(v)
	for i := range v {
		v[i] *= -3
	}
	t.last.process(v, -0.4)
	t.down(x, v)
	filtered(x, &t.body, &t.top, &t.tone)
	t.join(x, p, -13.5)
}
