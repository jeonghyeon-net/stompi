package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "smooth-lead", Title: "Smooth Lead Amp", Group: "amplifier",
		About: "Round, vocal overdrive that blooms after the note",
		New:   func() Block { return newAmplifier(&smoothLeadAmplifier) },
		Parameters: []Parameter{
			percentKnob("gain", "Gain", 0, 55), switchKnob("boost", "Preamp boost", 0, "off", "on"),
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
	sag: 0.015, recover: 0.2, low: 90, high: 2000, resonance: 95, voice: [3]float32{-0.9, -7.7, -2.6}, middle: 860, trim: -10.1,
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.front[0].aim(signal.LowShelf, 300, 0.7071, -10*knobs[1])
		amplifier.equalizer(knobs[2], knobs[3]+0.6*knobs[1]*(100-knobs[3]), knobs[4])
		amplifier.presence(0.14*knobs[5] + 9*knobs[1])
		return amplifierSettings{gain: taper(knobs[0], -14, 26) * (1 + 5*knobs[1]), corner: 1000, drive: taper(knobs[6], -16, 14),
			bias: 0.1, sag: 0.8, depth: 0.8, level: knobs[7] - 2*knobs[1] + levelled(knobs[0], 12.9, -6.6) + levelled(knobs[6], 8.5, -4.8)}
	},
}
