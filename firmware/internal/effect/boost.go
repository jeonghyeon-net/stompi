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
// 1.5 kHz, of a wide bell at 420 Hz, of a low shelf to 130 Hz and of all, so that each is about as loud;
// they glide from one to another.
var boosts = [3][4]float32{{0, 0, 0, 0}, {18, 0, 0, -6}, {-8, 14, 5.5, -8.5}}

// boost makes the sound louder, to push what follows: clean at first, and warm where
// it comes near full scale, which it bends to on one side first.
type boost struct {
	clipping
	shelf, bell, fat, cut section
	gain                  signal.Smooth
	bend                  uneven
}

func (b *boost) Process(samples, knobs []float32, _ *Context) {
	voice := boosts[choice(knobs[1], 3)]
	b.shelf.aim(signal.HighShelf, 1500, 0.7071, voice[0])
	b.bell.aim(signal.Bell, 420, 0.8, voice[1])
	b.fat.aim(signal.LowShelf, 130, 0.7071, voice[2])
	b.cut.aim(signal.HighPass, knobs[2], 0.7071, 0)
	filtered(samples, &b.shelf, &b.bell, &b.fat, &b.cut)
	b.gain.Scale(samples, signal.Gain(knobs[0]+voice[3]+4.8))
	weights := b.up(samples)
	b.bend.process(weights, 0.3)
	b.down(samples, weights)
	b.out(samples, -7)
}
