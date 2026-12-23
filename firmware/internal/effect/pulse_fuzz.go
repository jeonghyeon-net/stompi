package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "pulse-fuzz", Title: "Pulse Fuzz", Group: "drive",
		About: "A square-wave synthesizer: every note opens fat and is pinched to a rasp",
		New:   newPulseFuzz,
		Parameters: driveParameters(percentKnob("wool", "Wool", 0, 60), percentKnob("pinch", "Pinch", 0, 70),
			percentKnob("tone", "Tone", 0, 35))})
}

// pulseFuzz has capacitors so large that nothing of the lows is lost, and gain
// so high that only on and off are left. Pinch moves the point between them up
// the wave, which makes the pulses narrower, within half a second after each pick.
type pulseFuzz struct {
	drive
	rumble, dull, tilt signal.OnePole
	loud               touch
	picks              picks
	onsets             int
	closed             float32 // how far a note is pinched already, from 0 to 1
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
		p.picks.next(value)
		if p.onsets != p.picks.onsets && p.closed > 0 {
			p.closed = max(p.closed-0.004, 0)
		} else {
			p.onsets = p.picks.onsets
			p.closed += (1 - p.closed) / (0.25 * Rate)
		}
		// a part of the loudness, and a little more that a dying note does not reach
		point := p.pinch.Next(knobs[1]/100) * (0.15 + 0.85*p.closed)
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
	p.join(samples, knobs, -19.2)
}
