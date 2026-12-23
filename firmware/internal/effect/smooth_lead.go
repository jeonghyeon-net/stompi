package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "smooth-lead", Title: "Smooth Lead Amp", Group: "amplifier",
		About: "Round, vocal overdrive that blooms after the note",
		New:   func() Block { return newAmplifier(&smoothLeadAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 74), switchKnob("boost", "Preamp boost", 0, "off", "on"),
			percentKnob("bass", "Bass", 0, 40), percentKnob("middle", "Middle", 0, 65), percentKnob("treble", "Treble", 0, 50),
			percentKnob("presence", "Presence", 0, 35), percentKnob("master", "Master", 0, 45), levelParameter,
		}})
}

// smoothLeadAmplifier is a clean American amp whose sound, tone stack and all, goes
// through two more tubes. The boost takes the tone stack out of the way.
var smoothLeadAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 1.2, low: 20, high: 12000, up: 1.4, down: 2.2, cathode: 0.4, below: 80},
		{gain: 6, low: 40, high: 8000, up: 1.2, down: 1.8, cathode: 0.4, below: 100},
		{gain: 4, low: 70, high: 6000, up: 0.9, down: 1.5, cathode: 0.3, below: 90, charge: 3},
	},
	stack: &stackParts{250e3, 250e3, 25e3, 150e3, 330e-12, 100e-9, 50e-9}, after: 1,
	sag: 0.03, recover: 0.45, low: 50, high: 2600, resonance: 95, voice: [3]float32{1, 7, -6.5}, middle: 640, trim: -18.1,
	face: [4]amplifierBell{{99, 1.5, 6}, {190, 0.6, 5}, {1200, 1.5, 2.5}, {4000, 1.5, 7}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 300, 0.7071, -10*knobs[1])
		amplifier.front[1].aim(signal.Bell, 650, 0.7071, 6)
		amplifier.front[2].aim(signal.HighShelf, 1500, 0.7071, 14*knobs[1]-10)
		amplifier.equalizer(knobs[2], knobs[3]+0.6*knobs[1]*(100-knobs[3]), knobs[4])
		amplifier.presence(0.5*(knobs[5]-35) + 9*knobs[1])
		return amplifierSettings{gain: taper(knobs[0], -14, 26) * (1 + 5*knobs[1]), corner: 1000, drive: amplifier.master(knobs[6], -16, 18),
			bias: 0.1, sag: 0.6, depth: 0.8, level: knobs[7] + 0.017*(knobs[4]-50) + 0.023*(knobs[2]-40) - 2*knobs[1] + levelled(knobs[0], 13.7, -3.6) + levelled(knobs[6], 11.2, -2.9)}
	},
}
