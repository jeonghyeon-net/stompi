package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "pulse-fuzz", Title: "Pulse Fuzz", Group: "drive",
		About: "A square-wave synthesizer: every note opens fat and is pinched to a rasp",
		New:   newPulseFuzz,
		Parameters: driveParameters(percentKnob("wool", "Wool", 0, 60), percentKnob("pinch", "Pinch", 0, 70),
			percentKnob("tone", "Tone", 0, 44))})
}

// pulseFuzz has capacitors so large that nothing of the lows is lost, and gain
// so high that only on and off are left. Pinch moves the point between them up
// the wave, which makes the pulses narrower, within half a second after each pick.
type pulseFuzz struct {
	drive
	rumble, dull, tilt signal.OnePole
	loud               touch
	picks              picks
	quick              signal.Envelope
	onsets, since      int     // the picks so far, and frames since the last
	lately             float32 // how loud it was within the last tenth of a second
	before, highs      float32 // that, and the power of the highs, before the last pick
	open               bool    // while it goes back to fat
	closed             float32 // how far a note is pinched already, from 0 to 1
	points             [MaxFrames]float32
	gain, pinch, tone  signal.Smooth
	thin               signal.Smooth // the lows of a narrow pulse go to its highs
	first              signal.Bend
	last               signal.Clip
}

func newPulseFuzz() Block {
	pulse := &pulseFuzz{rumble: pole(15, 1), dull: pole(1200, 1), tilt: pole(900, 1), loud: newTouch(0.006, 0.03)}
	pulse.quick.Times(0.001, 0.02)
	return pulse
}

func (p *pulseFuzz) Process(samples, knobs []float32, _ *Context) {
	const most = 0.8 // with only the highs, a pulse is a click
	for i, value := range samples {
		p.points[i] = p.pinched(value)
	}
	p.part(samples, knobs)
	p.rumble.HighPass(samples)
	p.dull.LowPass(samples)
	gain := turned(knobs[0], 6, 150)
	for i, value := range samples {
		// a part of the loudness, and a little more that a dying note does not reach
		point := p.pinch.Next(knobs[1] / 100)
		samples[i] = p.gain.Next(gain) * (value - point*((0.15+0.85*p.points[i])*p.loud.next(value)+0.004))
	}
	values := p.up(samples)
	p.first.Process(values)
	for i := range values {
		values[i] *= 2
	}
	p.last.Process(values)
	p.down(samples, values)
	for i, value := range samples {
		tone, thin := p.tone.Next(most*knobs[2]/100), p.thin.Next(knobs[1]/100)*p.points[i]
		low, high := p.tilt.Process(value)
		samples[i] = 1.5*(1-tone)*(1-0.7*thin)*low + 2.2*tone*(0.8+1.9*thin)*high
	}
	p.join(samples, knobs, -18.9+0.03*(knobs[1]-70)-0.07*(most*knobs[2]-35))
}

// pinched returns how far a note is pinched. It hears the whole guitar, and opens for a pick
// that is louder than what rang before, or far brighter: strings that beat against each
// other are neither.
func (p *pulseFuzz) pinched(sample float32) float32 {
	p.picks.next(sample)
	quick := p.quick.Next(sample)
	if p.since++; p.onsets != p.picks.onsets {
		p.onsets, p.since, p.before, p.highs = p.picks.onsets, 0, p.lately, p.picks.slow
	}
	if p.since < Rate/33 && (quick > 1.4*p.before || p.picks.fast > 9*p.highs) {
		p.open = true
	}
	p.lately = max(quick, p.lately*(1-1/(0.1*Rate)))
	if p.open {
		p.closed = max(p.closed-0.004, 0)
		p.open = p.closed > 0
	} else {
		p.closed = min(p.closed+(1.02-p.closed)/(0.2*Rate), 1) // so that it stands still at last
	}
	return p.closed
}
