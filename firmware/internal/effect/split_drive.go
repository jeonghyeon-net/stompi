package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	equalizer := func(name, title string, normal float32) Parameter {
		return Parameter{Name: name, Title: title, Unit: "dB", Min: -15, Max: 15, Default: normal}
	}
	parameters := driveParameters(percentKnob("drive", "Drive", 0, 65), equalizer("bass", "Bass", 6), equalizer("treble", "Treble", 4), equalizer("presence", "Presence", 9))
	parameters[len(parameters)-2].Default = 200
	register(&Kind{Name: "split", Title: "Split Drive", Group: "drive",
		About:      "Two in one: deep clean lows, and a shredded top above them",
		Parameters: parameters, New: newSplitDrive})
}

// splitDrive keeps the lows whole beside the drive: below the crossover
// they pass clean, and the grit of two tube-like stages sits on the highs with
// a hole between the two. Presence goes in before the clipping, for the clank of
// the strings, and the bass and the treble shape both together.
type splitDrive struct {
	drive
	presence, scoop, low, high, speaker section
	between, dull                       signal.OnePole
	gain                                signal.Smooth
	first, last                         uneven
}

func newSplitDrive() Block { return &splitDrive{between: pole(150, 4), dull: pole(6000, 4)} }

func (b *splitDrive) Process(samples, knobs []float32, _ *Context) {
	b.presence.aim(signal.Bell, 3000, 0.7, knobs[3])
	b.scoop.aim(signal.Bell, 550, 0.6, -14)
	b.speaker.aim(signal.LowPass, 6500, 0.8, 0)
	b.low.aim(signal.LowShelf, 120, 0.7071, knobs[1])
	b.high.aim(signal.HighShelf, 2000, 0.7071, knobs[2])
	b.part(samples, knobs)
	filtered(samples, &b.presence)
	b.gain.Scale(samples, turned(knobs[0], 3, 80))
	values := b.up(samples)
	b.first.process(values, 0.5)
	b.between.HighPass(values)
	b.dull.LowPass(values)
	for i := range values {
		values[i] *= 3
	}
	b.last.process(values, -0.3)
	b.down(samples, values)
	filtered(samples, &b.scoop, &b.speaker)
	b.out(samples, -21.3-0.1*(knobs[2]-4))
	for i, v := range samples {
		samples[i] = b.drive.low[i] + v
	}
	filtered(samples, &b.low, &b.high)
	b.mix(samples, knobs)
}
