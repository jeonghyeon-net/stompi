package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

// graphicLeadBands are the centres of the sliders, but for the last, a shelf.
var graphicLeadBands = [...]float32{80, 240, 750, 2200}

func init() {
	band := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: -12, Max: 12, Default: normal}
	}
	register(&Kind{Name: "graphic-lead", Title: "Graphic Lead Amp", Group: "amplifier",
		About: "Tight, liquid gain with five sliders to carve it",
		New:   func() Block { return newAmplifier(&graphicLeadAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 72),
			percentKnob("bass", "Bass", 0, 25), percentKnob("middle", "Middle", 0, 45), percentKnob("treble", "Treble", 0, 65),
			percentKnob("master", "Master", 0, 40),
			band("band1", "80", 6), band("band2", "240", 0), band("band3", "750", -9), band("band4", "2.2k", 3), band("band5", "6.6k", 5),
			levelParameter,
		}})
}

// graphicLeadAmplifier is a small amp hot-rodded for leads: the tone stack comes before
// three more tubes, so that its knobs set what they get, and the sliders what is heard.
var graphicLeadAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.5, low: 40, high: 16000, up: 1.2, down: 1.8, cathode: 0.5, below: 100},
		{gain: 11, low: 110, high: 6000, up: 1, down: 1.4, cathode: 0.5, below: 200},
		{gain: 6, low: 90, high: 7000, up: 1.2, down: 0.9, cathode: 0.4, below: 150, charge: 1},
		{gain: 2, low: 40, high: 9000, up: 1, down: 1},
	},
	stack: &stackParts{250e3, 250e3, 25e3, 100e3, 250e-12, 100e-9, 47e-9}, after: 1,
	sag: 0.006, recover: 0.06, low: 30, high: 2600, resonance: 85, voice: [3]float32{10, -10, -4}, middle: 580, trim: -18.6,
	face: [4]amplifierBell{{100, 1.4, 10}, {620, 0.5, -10}, {1800, 1.5, 5}, {3500, 1.5, 6.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.Bell, 650, 0.7071, 10+0.08*(knobs[2]-45))
		amplifier.front[1].aim(signal.HighPass, 180, 0.7071, 0)
		amplifier.front[2].aim(signal.LowPass, 3800, 0.7071, 0)
		amplifier.equalizer(knobs[1], knobs[2], knobs[3])
		for i, frequency := range graphicLeadBands {
			amplifier.back[10+i].aim(signal.Bell, frequency, 0.9, knobs[5+i])
		}
		amplifier.back[3].aim(signal.HighShelf, 3200, 0.7071, knobs[9])
		return amplifierSettings{gain: taper(knobs[0], -16, 24), bright: taper(knobs[0], -16, 16), corner: 1500, drive: amplifier.master(knobs[4], -12, 20),
			sag: 0.1, depth: 0.4 + 1.3*knobs[4]/100, level: knobs[10] + 0.17*(knobs[5]-6) + 0.019*(knobs[3]-65) + 0.029*(knobs[2]-45) + 0.024*(knobs[1]-25) + levelled(knobs[0], 6.2, -1.1) + levelled(knobs[4], 9.8, -4.3)}
	},
}
