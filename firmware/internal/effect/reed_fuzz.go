package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "reed-fuzz", Title: "Reed Fuzz", Group: "drive",
		About: "The first fuzz: a thin, brassy buzz like a saxophone",
		New:   newReedFuzz,
		Parameters: driveParameters(percentKnob("attack", "Attack", 0, 50), percentKnob("body", "Body", 0, 30),
			percentKnob("tone", "Tone", 0, 55))})
}

// reedFuzz is the circuit of US patent 3,213,181, made to sound like a faulty
// channel of a mixing desk: one transistor cuts the one side of the wave, the next
// the other, and a small capacitor leaves only the edges of the square, as a
// reed does. The first conducts a little at rest, so that soft notes come through
// almost clean and louder ones ever more cut.
type reedFuzz struct {
	drive
	coupling, between, dull signal.OnePole
	edge, tone              section
	attack, gain            signal.Smooth
	first                   signal.Half
	last                    uneven
}

func newReedFuzz() Block {
	return &reedFuzz{coupling: pole(60, 1), between: pole(20, 4), dull: pole(5000, 4)}
}

func (r *reedFuzz) Process(samples, knobs []float32, _ *Context) {
	r.edge.aim(signal.LowShelf, turned(knobs[1], 1500, 150), 0.5, -18)
	r.tone.aim(signal.LowPass, turned(knobs[2], 1500, 9000), 0.7071, 0)
	r.part(samples, knobs)
	r.coupling.HighPass(samples)
	attack := float32(0)
	for range samples {
		attack = r.attack.Next(knobs[0])
	}
	gain := turned(attack, 8, 90)
	for i, v := range samples {
		samples[i] = r.gain.Next(gain)*v + 0.65
	}
	values := r.up(samples)
	r.first.Process(values)
	r.between.HighPass(values)
	r.dull.LowPass(values)
	for i := range values {
		values[i] *= 6
	}
	r.last.process(values, -1.8)
	r.down(samples, values)
	filtered(samples, &r.edge, &r.tone)
	r.join(samples, knobs, -12.5-0.05*(knobs[1]-30)-0.1*(attack-50))
}
