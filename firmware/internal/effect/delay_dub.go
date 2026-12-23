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
// peak, and through a spring that scatters them into a splash, again and again. The tape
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
	spring       [5]*signal.Line
	crawl        float32 // frames that the spring takes
	bright       signal.StateVariable
	splash       signal.Smooth
	preamplifier preamplifier
	still        signal.OffsetBlocker
}

const (
	dubPeak = 1.1         // the most that the filters make louder
	dubLate = 0.03 * Rate // frames that a stroke is thrown late, and its echo read early
)

func newDubEcho() Block {
	dub := &dubEcho{line: newLine(1), late: signal.NewLine(dubLate), strokes: newStrokes(), open: 1e6, preamplifier: newPreamplifier(0.2)}
	for i, milliseconds := range [5]float32{4.7, 7.9, 12.1, 19.3, 29.9} {
		frames := int(milliseconds * Rate / 1000)
		dub.spring[i] = signal.NewLine(frames)
		dub.crawl += float32(frames)
	}
	dub.restraint.most = 1.5
	dub.bright.Tune(1500, 0.7)
	return dub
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
	loaded := signal.Gain(0.2*knobs[8] - 2.6)
	splash := 0.0075 * knobs[6]
	for i, in := range samples {
		at := d.reel.next(d.time, 0.3)
		output, s := ago(d.line, at-dubLate), ago(d.line, max(at-d.crawl, 1)) // the spring takes its time too
		back := d.back() / dubPeak
		coefficient := d.splash.Next(splash)
		for _, line := range d.spring {
			s = allpass(line, s, coefficient)
		}
		_, _, bright := d.bright.Process(s)
		output += 1.5 * coefficient * bright
		s = loaded*d.send.Next(open)*d.late.Process(driven[i]) + back*s
		_, s = d.first.Process(s)
		_, _, s = d.steep.Process(s)
		s, _, _ = d.high.Process(s)
		d.line.Write(0.5 * signal.Tanh(s/0.5))
		samples[i] = d.mix(in, d.still.Process(1.38*output))
	}
	d.update(len(samples))
}
