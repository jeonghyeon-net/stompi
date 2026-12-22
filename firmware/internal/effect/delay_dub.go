package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := echoKnobs(375, 68, 35,
		Parameter{Name: "filter", Title: "Filter", Unit: "Hz", Min: 70, Max: 3000, Default: 320, Log: true},
		Parameter{Name: "high", Title: "High cut", Unit: "Hz", Min: 700, Max: 9000, Default: 3000, Log: true},
		percentKnob("splash", "Splash", 0, 55),
		Parameter{Name: "throw", Title: "Throw", Unit: "ms", Min: 30, Max: 1000, Default: 140, Log: true},
		Parameter{Name: "drive", Title: "Drive", Unit: "dB", Max: 30, Default: 10},
	)
	parameters[0].Min = 80
	parameters[2].Max = 120 // past 100 it sings on its own
	register(&Kind{Name: "dub-echo", Title: "Dub Echo", Group: "delay",
		About: "Catches each stroke and throws it into thin, splashing echoes",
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
	open         float32 // seconds since the last stroke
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
)

func newDubEcho() Block {
	return &dubEcho{line: newLine(1), coil: signal.NewLine(dubCoil), strokes: newStrokes(), open: 1e6, preamplifier: newPreamplifier(0.2)}
}

func (d *dubEcho) Process(samples, knobs []float32, context *Context) {
	if d.asleep(samples, samples, knobs, context) {
		return
	}
	if d.open += float32(len(samples)) / Rate; d.strokes.next(samples) {
		d.open = 0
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
		output, s := ago(d.line, at), ago(d.line, max(at-dubCoil-dubSpring*dubStretch, 1)) // the spring takes its time too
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
		s = d.send.Next(open)*driven[i] + back*s
		_, s = d.first.Process(s)
		_, _, s = d.steep.Process(s)
		s, _, _ = d.high.Process(s)
		d.line.Write(0.7 * signal.Tanh(s/0.7))
		samples[i] = d.mix(in, d.still.Process(1.45*output))
	}
	d.update(len(samples))
}

// strokes hears a pick hit the strings: the highs jump then, while strings that ring
// on beat against each other in the lows.
type strokes struct {
	thin               signal.StateVariable
	level, least, wait float32
}

func newStrokes() strokes {
	var strokes strokes
	strokes.thin.Tune(1800, 0.7)
	return strokes
}

// next reports whether a stroke begins in this block.
func (s *strokes) next(samples []float32) bool {
	seconds := float32(len(samples)) / Rate
	s.level *= signal.Exp2(-seconds / 0.055)
	for _, v := range samples {
		_, _, v = s.thin.Process(v)
		s.level = max(s.level, v, -v)
	}
	if s.wait -= seconds; s.wait > 0 {
		s.least = s.level
		return false
	}
	if s.level > 0.0008 && s.level > 2.2*s.least {
		s.wait = 0.06
		return true
	}
	// what swells slowly is no stroke
	s.least = min(s.level, s.least+2*seconds*(s.level-s.least))
	return false
}
