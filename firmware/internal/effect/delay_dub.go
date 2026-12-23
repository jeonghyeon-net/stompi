package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := echoKnobs(375, 88, 58,
		Parameter{Name: "filter", Title: "Filter", Unit: "Hz", Min: 70, Max: 5000, Default: 450, Log: true},
		Parameter{Name: "high", Title: "High cut", Unit: "Hz", Min: 700, Max: 9000, Default: 4000, Log: true},
		percentKnob("splash", "Splash", 0, 70),
		Parameter{Name: "throw", Title: "Throw", Unit: "ms", Min: 30, Max: 1000, Default: 220, Log: true},
		Parameter{Name: "drive", Title: "Drive", Unit: "dB", Max: 36, Default: 14},
	)
	parameters[0].Min = 80
	parameters[2].Max = 120 // past 100 it sings on its own
	register(&Kind{Name: "dub-echo", Title: "Dub Echo", Group: "delay",
		About: "Throws each stroke into a long train of ever thinner, splashing echoes",
		New:   newDubEcho, Parameters: parameters})
}

// dubEcho is a mixing desk in Jamaica: only the start of each stroke is thrown into
// a tape echo, whose repeats go through one big knob, a steep high pass with a
// peak, and through a spring that lets the highs crawl, again and again. The tape
// saturates, so the loop may be turned up until it howls.
type dubEcho struct {
	echo
	line         *signal.Delay
	reel         reel
	strokes      strokes
	onsets       int
	open         float32      // seconds since the last stroke
	late         *signal.Line // what is thrown waits here until its stroke is heard
	send         signal.Smooth
	first        signal.OnePole
	steep        signal.StateVariable
	high         signal.StateVariable
	least, most  tuned
	spring       [dubSpring][dubStretch]float32
	at           int
	coil         *signal.Line
	splash       signal.Smooth
	preamplifier preamplifier
	still        signal.OffsetBlocker
}

const (
	dubSpring  = 28           // allpasses in a row, each
	dubStretch = 6            // frames long, so that 4 kHz comes last
	dubCoil    = 0.037 * Rate // frames from one end of the spring to the other
	dubPeak    = 1.1          // the most that the filters make louder
	dubLate    = 0.03 * Rate  // frames that a stroke is thrown late, and its echo read early
)

func newDubEcho() Block {
	return &dubEcho{line: newLine(1), coil: signal.NewLine(dubCoil), late: signal.NewLine(dubLate), strokes: newStrokes(), open: 1e6, preamplifier: newPreamplifier(0.2)}
}

func (d *dubEcho) Process(samples, knobs []float32, context *Context) {
	if d.asleep(samples, samples, knobs, context) {
		return
	}
	for _, v := range samples {
		d.strokes.next(v)
	}
	if d.open += float32(len(samples)) / Rate; d.onsets != d.strokes.onsets {
		if d.onsets = d.strokes.onsets; d.open > 0.1 { // a slow strum is one stroke
			d.open = 0
		}
	}
	open := float32(0)
	if d.open < knobs[7]/1000 {
		open = 1
	}
	filter := d.least.next(knobs[4])
	d.first.Tune(filter)
	d.steep.Tune(filter, 1.3)
	d.high.Tune(d.most.next(knobs[5]), 0.8)
	driven := d.preamplifier.drive(samples, signal.Gain(knobs[8]))
	splash := 0.008 * knobs[6]
	for i, in := range samples {
		at := d.reel.next(d.time, 0.3)
		output, s := ago(d.line, at-dubLate), ago(d.line, max(at-dubCoil-dubSpring*dubStretch, 1)) // the spring takes its time too
		back := d.back() / dubPeak
		coefficient := d.splash.Next(splash)
		// the spring is in an allpass of its own: it echoes but does not color
		coil := d.coil.Peek()
		for j := range d.spring {
			// 1 at every frequency, but each comes out at another time
			state := &d.spring[j][d.at]
			v := coil - coefficient**state
			coil, *state = *state+coefficient*v, v
		}
		if d.at++; d.at == dubStretch {
			d.at = 0
		}
		v := s - 0.6*coefficient*coil
		d.coil.Process(v)
		s = coil + 0.6*coefficient*v
		s = d.send.Next(open)*d.late.Process(driven[i]) + back*s
		_, s = d.first.Process(s)
		_, _, s = d.steep.Process(s)
		s, _, _ = d.high.Process(s)
		d.line.Write(0.7 * signal.Tanh(s/0.7))
		samples[i] = d.mix(in, d.still.Process(1.45*output))
	}
	d.update(len(samples))
}
