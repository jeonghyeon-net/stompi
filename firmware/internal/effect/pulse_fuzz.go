package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "pulse-fuzz", Title: "Pulse Fuzz", Group: "drive",
		About: "Huge, square and synthetic, pinched from fat to a rasp",
		New:   newPulseFuzz,
		Parameters: driveParameters(percentKnob("wool", "Wool", 0, 60), percentKnob("pinch", "Pinch", 0, 50),
			percentKnob("tone", "Tone", 0, 45))})
}

// pulseFuzz has capacitors so large that nothing of the lows is lost, and gain
// so high that only on and off are left. Pinch moves the point between them up
// the wave, which makes the pulses narrower, until the note no longer reaches it.
type pulseFuzz struct {
	drive
	rumble, dull, tilt signal.OnePole
	loud               touch
	gain, pinch, tone  signal.Smooth
	first              signal.Bend
	last               signal.Clip
}

func newPulseFuzz() Block {
	return &pulseFuzz{rumble: pole(15, 1), dull: pole(1200, 1), tilt: pole(500, 1), loud: newTouch(0.002, 0.08)}
}

func (p *pulseFuzz) Process(samples, knobs []float32, _ *Context) {
	p.part(samples, knobs)
	p.rumble.HighPass(samples)
	p.dull.LowPass(samples)
	gain := turned(knobs[0], 6, 150)
	for i, value := range samples {
		// a part of the loudness, and a little more that a dying note does not reach
		point := p.pinch.Next(knobs[1] / 100)
		samples[i] = p.gain.Next(gain) * (value - point*(0.9*p.loud.next(value)+0.004))
	}
	values := p.up(samples)
	p.first.Process(values)
	for i := range values {
		values[i] *= 2
	}
	p.last.Process(values)
	p.down(samples, values)
	for i, value := range samples {
		tone := p.tone.Next(knobs[2] / 100)
		low, high := p.tilt.Process(value)
		samples[i] = 1.5*(1-tone)*low + 2.2*tone*high
	}
	p.join(samples, knobs, -22.2)
}
