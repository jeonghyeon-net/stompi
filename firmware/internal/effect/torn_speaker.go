package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "torn-speaker", Title: "Torn Speaker", Group: "drive",
		About: "A small amp with a pencil through its cone: the paper flaps with every swing",
		New:   newTornSpeaker,
		Parameters: driveParameters(percentKnob("volume", "Volume", 0, 60), percentKnob("tear", "Tear", 0, 76),
			Parameter{Name: "size", Title: "Resonance", Unit: "Hz", Min: 60, Max: 600, Default: 200, Log: true}, percentKnob("tone", "Tone", 0, 55))})
}

// tornSpeaker is a small amp turned up into a cone with holes in it. The paper
// holds on its way in; each time the lowest string swings it out the tear opens,
// which takes the sound away and lets the edges rattle in its place.
type tornSpeaker struct {
	drive
	coupling              signal.OnePole
	edge, rasp            signal.OnePole
	box, cone, wood, tone section
	gain, tear            signal.Smooth
	amp                   uneven
	lowest                lowest
	swing                 [MaxFrames]float32
	open                  float32
	paper                 signal.Bend
	torn                  [4 * MaxFrames]float32
}

func newTornSpeaker() Block {
	return &tornSpeaker{coupling: pole(60, 1), edge: pole(1500, 4), rasp: pole(1500, 4), lowest: newLowest()}
}

func (t *tornSpeaker) Process(samples, knobs []float32, _ *Context) {
	t.cone.aim(signal.Bell, knobs[2], 0.9, 8)
	t.wood.aim(signal.Bell, 2.7*knobs[2], 1.5, 9)
	t.box.aim(signal.HighPass, 0.75*knobs[2], 0.8, 0)
	t.tone.aim(signal.LowPass, turned(knobs[3], 1500, 8000), 0.9, 0)
	t.part(samples, knobs)
	t.coupling.HighPass(samples)
	swing := t.swing[:len(samples)]
	copy(swing, samples)
	t.lowest.process(swing)
	t.gain.Scale(samples, turned(knobs[0], 4, 160))
	values := t.up(samples)
	t.amp.process(values, 0.5)
	torn := t.torn[:len(values)]
	for i, v := range values {
		torn[i] = 12 * v
	}
	t.paper.Process(torn)
	t.edge.HighPass(torn)
	t.rasp.HighPass(torn)
	for i, v := range swing {
		// how far the tear is open, from 0 to 1
		open := min(max(1.6*v/(t.lowest.before.Level+0.002)-0.3, 0), 1)
		step := 0.25 * (open - t.open)
		tear := t.tear.Next(knobs[1] / 100)
		for j := 4 * i; j < 4*i+4; j++ {
			t.open += step
			values[j] = values[j]*(1-0.9*tear*t.open) + 5*tear*t.open*torn[j]
		}
	}
	t.down(samples, values)
	filtered(samples, &t.box, &t.cone, &t.wood, &t.tone)
	t.join(samples, knobs, -25.6-0.04*(knobs[0]-60))
}
