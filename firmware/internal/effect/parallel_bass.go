package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := []Parameter{
		percentKnob("gain", "Gain", 0, 66), percentKnob("distortion", "Distortion", 0, 75),
		{Name: "crossover", Title: "Crossover", Unit: "Hz", Min: 60, Max: 3000, Default: 220, Log: true},
		percentKnob("hold", "Hold the lows", 0, 75),
		percentKnob("bass", "Bass", 0, 50), percentKnob("low-middle", "Low middle", 0, 50), percentKnob("high-middle", "High middle", 0, 50),
		percentKnob("treble", "Treble", 0, 45), levelParameter,
	}
	register(&Kind{Name: "parallel-bass", Title: "Modern Bass Amp", Group: "amplifier",
		About: "Steady clean lows beside a high gain amp",
		New:   newParallelBass, Parameters: parameters})
}

// parallelBass is two amps for one bass: the lows go past the tubes, held as loud
// as each other, and the rest goes through a high gain amp and beside it.
type parallelBass struct {
	drive
	gritty    *amplifier
	tone      [4]section
	even      evenness
	steady    detector
	hold, dry ease
}

func newParallelBass() Block { return &parallelBass{gritty: newAmplifier(&grittyAmplifier)} }

var grittyAmplifier = amplifierCircuit{
	tubes: []amplifierTube{
		{gain: 3, low: 60, high: 14000, up: 1, down: 1.3, cathode: 0.4, below: 150},
		{gain: 5, low: 80, high: 8000, up: 1, down: 1.4, cathode: 0.4, below: 150},
		{gain: 4, low: 60, high: 8000, up: 1, down: 1.1},
	},
	sag: 0.005, recover: 0.05, low: 20, high: 2600, resonance: 100, trim: -21.7,
	face: [4]amplifierBell{{130, 0.5, 10}, {610, 1.1, -10}, {1700, 1.5, 4.5}, {1800, 1.5, 3.5}},
	set: func(amplifier *amplifier, knobs []float32) amplifierSettings {
		amplifier.back[0].aim(signal.HighPass, 700, 0.7071, 0)
		return amplifierSettings{gain: taper(knobs[0], -16, 28), drive: 1.5}
	},
}

func (p *parallelBass) Process(samples, knobs []float32, context *Context) {
	p.tone[0].aim(signal.LowShelf, 100, 0.7071, 0.36*(knobs[4]-50))
	p.tone[1].aim(signal.Bell, 400, 0.8, 0.2*(knobs[5]-50))
	p.tone[2].aim(signal.Bell, 1500, 0.8, 0.17*(knobs[6]-50))
	p.tone[3].aim(signal.HighShelf, 3500, 0.7071, 0.36*(knobs[7]-50))
	p.even.follow(p.gritty, p.tone[:])
	p.part(samples, []float32{0, knobs[2], 0})
	p.gritty.Process(samples, knobs[:1], context)
	attack, release := pace(2), pace(200)
	level := signal.Gain(knobs[8] + 0.29*p.tone[1].now[2] + p.even.level + 4.8)
	for i, v := range samples {
		dry := p.dry.next(1 - knobs[1]/100)
		low := pressed(p.low[i], &p.steady, p.hold.next(knobs[3]/100), attack, release)
		samples[i] = p.level.Next(level) * (low + dry*p.high[i] - (1-dry)*v)
	}
	runSections(p.tone[:], samples)
}
