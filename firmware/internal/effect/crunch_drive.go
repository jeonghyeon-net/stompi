package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "british-crunch", Title: "British Crunch", Group: "drive",
		About: "A loud British stack in a box, all bark and bite",
		New:   func() Block { return newCrunchDrive(&britishCrunch) },
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 65), percentKnob("bass", "Bass", 0, 53), percentKnob("middle", "Middle", 0, 88),
			percentKnob("treble", "Treble", 0, 35), percentKnob("presence", "Presence", 0, 49))})
	register(&Kind{Name: "american-crunch", Title: "American Crunch", Group: "drive",
		About: "Big lows, glassy highs, and a push that gives way",
		New:   func() Block { return newCrunchDrive(&americanCrunch) },
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 50), percentKnob("bass", "Bass", 0, 47), percentKnob("middle", "Middle", 0, 30),
			percentKnob("treble", "Treble", 0, 76), percentKnob("give", "Give", 0, 47))})
}

// crunchCircuit is what tells one amp in a box from another.
type crunchCircuit struct {
	least, most   float32 // gain
	coupling      float32 // Hz of the first capacitor
	between, dull float32 // Hz between the two stages
	second        float32 // gain of the second stage
	off           [2]float32
	hard          bool // the second stage clips hard, as a pair of diodes that shine
	stack         stackParts
	bright        [2]float32 // the highs that the last knob adds, in dB, or none
	give          float32    // how far the supply falls with the last knob
	middle        [2]float32 // Hz and dB
	top, trim     float32
	ease          float32 // how much quieter it gets with a percent of gain, in dB
}

// britishCrunch has two transistors in place of tubes and light emitting diodes
// that clip hard, before the tone controls of a British stack.
var britishCrunch = crunchCircuit{
	least: 5, most: 300, coupling: 55, between: 90, dull: 7000, second: 4, off: [2]float32{0.6, 0}, hard: true,
	stack: stackParts{250e3, 1e6, 25e3, 33e3, 470e-12, 22e-9, 22e-9}, bright: [2]float32{-8, 12}, middle: [2]float32{1050, 6}, top: 8000, trim: -24,
}

// americanCrunch bends softly, its tone controls scoop the middles, and its supply
// falls under a loud chord and comes back.
var americanCrunch = crunchCircuit{
	least: 4, most: 130, coupling: 45, between: 30, dull: 12000, second: 3, off: [2]float32{0.5, -0.4},
	stack: stackParts{250e3, 250e3, 10e3, 100e3, 250e-12, 100e-9, 47e-9}, give: 40, middle: [2]float32{300, 7}, top: 6000, trim: -7.5, ease: 0.14,
}

type crunchDrive struct {
	*crunchCircuit
	drive
	first, between, dull      signal.OnePole
	gain, sag                 signal.Smooth
	load                      signal.Envelope
	bends                     [2]uneven
	clip                      signal.Clip
	tone                      toneStack
	push, bass, presence, air section
}

func newCrunchDrive(circuit *crunchCircuit) Block {
	drive := &crunchDrive{crunchCircuit: circuit, first: pole(circuit.coupling, 1), between: pole(circuit.between, 4), dull: pole(circuit.dull, 4),
		tone: toneStack{parts: &circuit.stack}}
	drive.load.Times(0.008, 0.18)
	return drive
}

func (c *crunchDrive) Process(samples, knobs []float32, _ *Context) {
	last := knobs[4] / 100
	c.push.aim(signal.Bell, c.middle[0], 0.7, c.middle[1])
	c.presence.aim(signal.HighShelf, 3000, 0.7071, between(knobs[4], c.bright[0], c.bright[1]))
	c.bass.aim(signal.LowShelf, 200, 0.7071, 0.17*(knobs[1]-50))
	c.air.aim(signal.LowPass, c.top, 0.7071, 0)
	c.part(samples, knobs)
	c.first.HighPass(samples)
	gain := turned(knobs[0], c.least, c.most)
	for i, v := range samples {
		samples[i] = v * c.gain.Next(gain) / (1 + c.sag.Next(c.give*last)*c.load.Next(v))
	}
	values := c.up(samples)
	c.bends[0].process(values, c.off[0])
	c.between.HighPass(values)
	c.dull.LowPass(values)
	for i := range values {
		values[i] *= c.second
	}
	if c.hard {
		c.clip.Process(values)
	} else {
		c.bends[1].process(values, c.off[1])
	}
	c.tone.run(values, [3]float32{knobs[3] / 100, knobs[2] / 100, signal.Exp2(5 * (knobs[1]/100 - 1))})
	c.down(samples, values)
	filtered(samples, &c.push, &c.bass, &c.presence, &c.air)
	c.join(samples, knobs, c.trim-c.ease*(knobs[0]-50)+0.0008*c.give*(knobs[4]-50))
}
