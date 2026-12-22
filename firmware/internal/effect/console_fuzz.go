package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	equalizer := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: -15, Max: 15, Default: normal}
	}
	register(&Kind{Name: "console-fuzz", Title: "Console Fuzz", Group: "drive",
		About: "No amp at all: a mixing desk about to explode",
		New:   func() Block { return &consoleFuzz{between: pole(35, 4), dull: pole(16000, 4)} },
		Parameters: driveParameters(percentKnob("gain", "Gain", 0, 60), Parameter{Name: "cut", Title: "Low cut", Unit: "Hz", Min: 50, Max: 1200, Default: 60, Log: true},
			equalizer("bass", "Bass", 0), equalizer("middle", "Middle", -1), equalizer("treble", "Treble", 7))})
}

// consoleFuzz is a guitar plugged straight into a channel of a studio desk, and
// that into a second one: clean until the rails, and there it breaks at once,
// with every edge left on, as no speaker takes them off. The equalizer stands
// between the two, so that it shapes what breaks.
type consoleFuzz struct {
	drive
	cut, bass, middle, treble, air section
	between, dull                  signal.OnePole
	gain                           signal.Smooth
	off                            offset
	first, last                    signal.Clip
}

func (c *consoleFuzz) Process(samples, knobs []float32, _ *Context) {
	c.cut.aim(signal.HighPass, knobs[1], 0.9, 0)
	c.bass.aim(signal.LowShelf, 250, 0.7071, knobs[2])
	c.middle.aim(signal.Bell, 1600, 0.7, knobs[3])
	c.treble.aim(signal.HighShelf, 3500, 0.7071, knobs[4])
	c.air.aim(signal.LowPass, 11000, 0.7071, 0)
	c.part(samples, knobs)
	filtered(samples, &c.cut)
	c.gain.Scale(samples, turned(knobs[0], 4, 150))
	values := c.up(samples)
	c.off.add(values, 0.35)
	c.first.Process(values)
	c.off.take(values, 0.35)
	c.between.HighPass(values)
	c.dull.LowPass(values)
	for i := range values {
		values[i] *= 2
	}
	c.last.Process(values)
	c.down(samples, values)
	filtered(samples, &c.bass, &c.middle, &c.treble, &c.air)
	c.join(samples, knobs, -26)
}
