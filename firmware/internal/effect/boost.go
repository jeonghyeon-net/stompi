package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/dsp"

func init() {
	register(&Kind{Name: "boost", Title: "Boost", Group: "drive", New: func() Block { return &boost{} },
		Params: []Param{
			{Name: "gain", Title: "Gain", Unit: "dB", Min: 0, Max: 24, Default: 3},
			{Name: "voicing", Title: "Voicing", Choices: []string{"flat", "treble", "mid"}, Max: 2},
		}})
}

// boosts are the choices of voicing, as the gains in dB of a high shelf from 1.5 kHz,
// of a wide bell at 800 Hz and of all, so that each is about as loud; they
// glide from one to another.
var boosts = [3][3]float32{{0, 0, 0}, {9, 0, -7}, {0, 6, -3}}

// boost makes the sound louder, clean, to push what follows. Past full
// scale it bends softly rather than clip.
type boost struct {
	shelf, bell section
	gain        dsp.Smooth
	over        dsp.Oversampler
	clip        dsp.SoftClip
	ready       bool
}

func (b *boost) Process(x, p []float32, _ *Context) {
	v := boosts[choice(p[1], 3)]
	b.shelf.aim(highShelf, 1500, 0.7071, v[0])
	b.bell.aim(bell, 800, 0.7, v[1])
	gain := dsp.DB(p[0] + v[2])
	if !b.ready {
		b.gain.Value, b.ready = gain, true
		b.clip.Knees(2, 2)
	}
	for i := range x {
		y := b.bell.process(b.shelf.process(x[i])) * b.gain.Next(gain)
		x[i] = b.over.Process(y, b.clip.Process)
	}
}
