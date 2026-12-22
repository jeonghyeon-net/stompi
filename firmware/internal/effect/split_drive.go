package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	eq := func(name, title string, normal float32) Param {
		return Param{Name: name, Title: title, Unit: "dB", Min: -15, Max: 15, Default: normal}
	}
	params := driveParams(percentKnob("drive", "Drive", 0, 60), eq("bass", "Bass", 4), eq("treble", "Treble", 2), eq("presence", "Presence", 6))
	params[len(params)-2].Default = 200
	register(&Kind{Name: "split", Title: "Split Drive", Group: "drive",
		About:  "Drives the highs and leaves the lows clean and firm",
		Params: params, New: newSplitDrive})
}

// splitDrive keeps the lows whole beside the drive: below the crossover
// they pass clean, and the grit of two tube-like stages sits on the highs with
// its low mids scooped. Presence goes in before the clipping, for the clank of
// the strings, and the bass and the treble shape both together.
type splitDrive struct {
	drive
	presence, scoop, low, high, speaker section
	between, dull                       signal.OnePole
	gain                                signal.Smooth
	first, last                         uneven
}

func newSplitDrive() Block { return &splitDrive{between: pole(150, 4), dull: pole(6000, 4)} }

func (b *splitDrive) Process(x, p []float32, _ *Context) {
	b.presence.aim(signal.Bell, 3000, 0.7, p[3])
	b.scoop.aim(signal.Bell, 600, 0.7, -10)
	b.speaker.aim(signal.LowPass, 5500, 0.8, 0)
	b.low.aim(signal.LowShelf, 120, 0.7071, p[1])
	b.high.aim(signal.HighShelf, 2000, 0.7071, p[2])
	b.part(x, p)
	filtered(x, &b.presence)
	b.gain.Scale(x, turned(p[0], 1, 80))
	v := b.up(x)
	b.first.process(v, 0.5)
	b.between.HighPass(v)
	b.dull.LowPass(v)
	for i := range v {
		v[i] *= -3
	}
	b.last.process(v, 0.3)
	b.down(x, v)
	filtered(x, &b.scoop, &b.speaker)
	b.join(x, p, -20)
	filtered(x, &b.low, &b.high)
}
