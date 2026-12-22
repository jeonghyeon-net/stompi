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
	surprise     surprise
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
	dubLate    = 0.02 * Rate  // frames that a stroke is thrown late, and its echo read early
)

func newDubEcho() Block {
	return &dubEcho{line: newLine(1), coil: signal.NewLine(dubCoil), late: signal.NewLine(dubLate), surprise: newSurprise(), open: 1e6, preamplifier: newPreamplifier(0.2)}
}

func (d *dubEcho) Process(samples, knobs []float32, context *Context) {
	if d.asleep(samples, samples, knobs, context) {
		return
	}
	if d.open += float32(len(samples)) / Rate; d.surprise.next(samples) {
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

// surprise hears a pick hit the strings. What rings on can be foretold from what was
// just heard, however it beats, and a stroke cannot: a filter that learns to foretell
// the highs, by normalized least mean squares, errs more then.
type surprise struct {
	thin    signal.OnePole
	past    [2 * strokeTaps]float32 // twice, so that no window is torn
	at      int
	weights [strokeTaps]float32
	power   float32 // of the errors in this step
	count   int
	errors  [strokeSteps]float32 // the powers of the last steps, the newest first
	wait    float32              // seconds
}

const (
	strokeTaps  = 48
	strokeStep  = 32 // frames
	strokeNow   = 12 // steps that are now
	strokeHalf  = 22 // steps of each half of what was before
	strokeSteps = strokeNow + 2 + 2*strokeHalf
)

func newSurprise() surprise {
	var surprise surprise
	surprise.thin.Tune(2000)
	return surprise
}

// next reports whether a stroke begins in this block.
func (s *surprise) next(samples []float32) bool {
	begins := false
	for _, v := range samples {
		_, v = s.thin.Process(v)
		window := s.past[s.at:][:strokeTaps]
		wrong := v - signal.Dot(s.weights[:], window)
		s.power += wrong * wrong
		signal.Add(s.weights[:], window, 0.05*wrong/(signal.Dot(window, window)+1e-6))
		if s.at--; s.at < 0 {
			s.at = strokeTaps - 1
		}
		s.past[s.at], s.past[s.at+strokeTaps] = v, v
		if s.count++; s.count == strokeStep {
			begins = s.step() || begins
		}
	}
	return begins
}

// step ends a step, and reports whether the errors have just risen.
func (s *surprise) step() bool {
	copy(s.errors[1:], s.errors[:])
	s.errors[0] = s.power / strokeStep
	s.power, s.count = 0, 0
	mean := func(from, count int) float32 {
		var sum float32
		for _, v := range s.errors[from : from+count] {
			sum += v
		}
		return sqrt(sum/float32(count)) + 0.0001
	}
	const before = strokeNow + 2
	s.wait -= strokeStep / float32(Rate)
	if s.wait > 0 || mean(0, strokeNow) < 1.38*max(mean(before, strokeHalf), mean(before+strokeHalf, strokeHalf)) {
		return false
	}
	s.wait = 0.06
	return true
}
