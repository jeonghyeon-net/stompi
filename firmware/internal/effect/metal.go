package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	equalizer := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: -15, Max: 15, Default: normal}
	}
	register(&Kind{Name: "metal", Title: "Metal", Group: "drive",
		About: "Scooped, tight high gain with a middle to sweep",
		New:   newMetal,
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 50),
			Parameter{Name: "tight", Title: "Tight", Unit: "Hz", Min: 40, Max: 800, Default: 150, Log: true},
			equalizer("low", "Low", 3), equalizer("middle", "Middle", -6),
			Parameter{Name: "middle-frequency", Title: "Middle frequency", Unit: "Hz", Min: 150, Max: 6000, Default: 700, Log: true},
			equalizer("high", "High", 4))})
}

// metal is high gain with nothing loose in it: the lows are cut before two
// hard stages and put back after them, as a peak at 110 Hz and another at
// 4.5 kHz about a notch, and an equalizer whose middle band moves.
type metal struct {
	drive
	tight, push, thump, notch, bite, low, middle, top, between, air section
	round                                                           signal.OnePole
	gain                                                            signal.Smooth
	first                                                           signal.Bend
	last                                                            signal.Clip
}

func newMetal() Block { return &metal{round: pole(5000, 4)} }

func (m *metal) Process(samples, knobs []float32, _ *Context) {
	m.tight.aim(signal.HighPass, knobs[1], 1.2, 0)
	m.between.aim(signal.HighPass, knobs[1]/4, 0.7071, 0)
	m.push.aim(signal.Bell, 1100, 0.7, 10)
	m.thump.aim(signal.Bell, 110, 1, 7)
	m.notch.aim(signal.Bell, 420, 0.9, -1)
	m.bite.aim(signal.Bell, 3000, 0.8, 4)
	m.low.aim(signal.LowShelf, 160, 0.7071, knobs[2])
	m.middle.aim(signal.Bell, knobs[4], 1.2, knobs[3])
	m.top.aim(signal.HighShelf, 3500, 0.7071, knobs[5])
	m.air.aim(signal.LowPass, 5000, 0.6, 0)
	m.part(samples, knobs)
	filtered(samples, &m.tight, &m.push)
	m.gain.Scale(samples, turned(knobs[0], 0.7, 80))
	values := m.up(samples)
	m.first.Process(values)
	filtered(values, &m.between)
	m.round.LowPass(values)
	for i := range values {
		values[i] *= 12
	}
	m.last.Process(values)
	m.down(samples, values)
	filtered(samples, &m.thump, &m.notch, &m.bite, &m.low, &m.middle, &m.top, &m.air)
	m.join(samples, knobs, -27.5)
}
