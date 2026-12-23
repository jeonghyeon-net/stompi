package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "boost", Title: "Boost", Group: "drive",
		About: "Louder and fatter, flat or with a big push in the middles or the top",
		New:   func() Block { return &boost{} },
		Parameters: []Parameter{
			{Name: "gain", Title: "Gain", Unit: "dB", Min: 0, Max: 24, Default: 6},
			switchKnob("voicing", "Voicing", 2, "flat", "treble", "middle"),
			{Name: "tight", Title: "Low cut", Unit: "Hz", Min: 40, Max: 1000, Default: 40, Log: true},
		}})
}

// boosts are the choices of voicing, as the gains in dB of a high shelf from
// 1.5 kHz, of a wide bell at 900 Hz and of all, so that each is about as loud;
// they glide from one to another.
var boosts = [3][3]float32{{0, 0, 0}, {18, 0, -6}, {0, 19, -10}}

// boost makes the sound louder, to push what follows: clean at first, and warm where
// it comes near full scale, which it bends to on one side first.
type boost struct {
	clipping
	shelf, bell, cut section
	gain             signal.Smooth
	bend             uneven
}

func (b *boost) Process(samples, knobs []float32, _ *Context) {
	voice := boosts[choice(knobs[1], 3)]
	b.shelf.aim(signal.HighShelf, 1500, 0.7071, voice[0])
	b.bell.aim(signal.Bell, 600, 0.6, voice[1])
	b.cut.aim(signal.HighPass, knobs[2], 0.7071, 0)
	filtered(samples, &b.shelf, &b.bell, &b.cut)
	b.gain.Scale(samples, signal.Gain(knobs[0]+voice[2]+4.8))
	weights := b.up(samples)
	b.bend.process(weights, 0.3)
	b.down(samples, weights)
	b.out(samples, -7)
}
