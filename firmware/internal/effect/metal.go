package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	eq := func(name, title string, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "dB", Min: -15, Max: 15, Default: normal}
	}
	register(&Kind{Name: "metal", Title: "Metal", Group: "drive",
		About: "Scooped, tight high gain with a middle to sweep",
		New:   newMetal,
		Params: driveParams(percentKnob("gain", "Gain", 0, 65),
			Param{Name: "tight", Title: "Tight", Unit: "Hz", Min: 40, Max: 1500, Default: 150, Log: true},
			eq("low", "Low", 3), eq("middle", "Middle", -9),
			Param{Name: "middle-frequency", Title: "Middle frequency", Unit: "Hz", Min: 150, Max: 6000, Default: 700, Log: true},
			eq("high", "High", 0))})
}

// metal is high gain with nothing loose in it: the lows are cut before two
// hard stages and put back after them, as a peak at 110 Hz and another at
// 4.5 kHz about a notch, and an EQ whose middle band moves.
type metal struct {
	drive
	tight, push, thump, notch, bite, low, mid, top, between section
	round                                                   signal.OnePole
	gain                                                    signal.Smooth
	first                                                   signal.Bend
	last                                                    signal.Clip
}

func newMetal() Block { return &metal{round: pole(5000, 4)} }

func (m *metal) Process(x, p []float32, _ *Context) {
	m.tight.aim(signal.HighPass, p[1], 1.2, 0)
	m.between.aim(signal.HighPass, p[1]/4, 0.7071, 0)
	m.push.aim(signal.Bell, 1100, 0.7, 10)
	m.thump.aim(signal.Bell, 110, 1.2, 9)
	m.notch.aim(signal.Bell, 420, 0.9, -9)
	m.bite.aim(signal.Bell, 4500, 1.2, 9)
	m.low.aim(signal.LowShelf, 160, 0.7071, p[2])
	m.mid.aim(signal.Bell, p[4], 1.2, p[3])
	m.top.aim(signal.HighShelf, 3500, 0.7071, p[5])
	m.part(x, p)
	filtered(x, &m.tight, &m.push)
	m.gain.Scale(x, turned(p[0], 0.7, 80))
	v := m.up(x)
	m.first.Process(v)
	filtered(v, &m.between)
	m.round.LowPass(v)
	for i := range v {
		v[i] *= 12
	}
	m.last.Process(v)
	m.down(x, v)
	filtered(x, &m.thump, &m.notch, &m.bite, &m.low, &m.mid, &m.top)
	m.join(x, p, -26)
}
