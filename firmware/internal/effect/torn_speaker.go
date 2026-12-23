package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "torn-speaker", Title: "Torn Speaker", Group: "drive",
		About: "A small amp with a pencil through its cone",
		New:   newTornSpeaker,
		Parameters: driveParameters(percentKnob("volume", "Volume", 0, 60), percentKnob("tear", "Tear", 0, 60),
			Parameter{Name: "size", Title: "Size", Unit: "Hz", Min: 60, Max: 600, Default: 120, Log: true}, percentKnob("tone", "Tone", 0, 60))})
}

// tornSpeaker is a small amp turned up into a cone with holes in it. The paper
// holds on its way in; on its way out the tear opens and the edges flap, so that
// each swing of the lowest string rips up all that rides on it and rattles the paper.
type tornSpeaker struct {
	drive
	coupling, rasp  signal.OnePole
	box, cone, tone section
	gain, tear      signal.Smooth
	amp             uneven
	flap            signal.Half
	swing           signal.StateVariable
	resonance       glide
	away            [4 * MaxFrames]float32
}

func newTornSpeaker() Block { return &tornSpeaker{coupling: pole(60, 1), rasp: pole(1200, 4)} }

func (t *tornSpeaker) Process(samples, knobs []float32, _ *Context) {
	t.cone.aim(signal.Bell, knobs[2], 0.9, 8)
	t.box.aim(signal.HighPass, 0.6*knobs[2], 0.7071, 0)
	t.tone.aim(signal.LowPass, turned(knobs[3], 1500, 8000), 0.9, 0)
	if t.resonance.aim(knobs[2]) {
		t.swing.Tune(t.resonance.frequency()/4, 0.9)
	}
	t.part(samples, knobs)
	t.coupling.HighPass(samples)
	t.gain.Scale(samples, turned(knobs[0], 3, 80))
	values := t.up(samples)
	t.amp.process(values, 0.5)
	away := t.away[:len(values)]
	for i := range samples {
		if t.resonance.next() {
			t.swing.Tune(t.resonance.frequency()/4, 0.9)
		}
		for j := 4 * i; j < 4*i+4; j++ {
			_, band, _ := t.swing.Process(values[j])
			away[j] = 30 * (band - 0.04)
		}
	}
	t.flap.Process(away)
	for i := range samples {
		tear := 2.5 * t.tear.Next(knobs[1]/100)
		for j := 4 * i; j < 4*i+4; j++ {
			_, rasp := t.rasp.Process(away[j])
			values[j] = values[j]*(1-tear*away[j]) + 1.1*tear*rasp
		}
	}
	t.down(samples, values)
	filtered(samples, &t.box, &t.cone, &t.tone)
	t.join(samples, knobs, -20.3-0.06*(knobs[0]-60))
}
