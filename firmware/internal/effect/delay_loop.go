package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "tape-loop", Title: "Tape Loop", Group: "delay",
		About: "Two recorders and a long tape: what you play comes back in layers",
		New:   func() Block { return wide(newTapeLoop()) }, Parameters: []Parameter{
			secondsKnob("time", "Length", 0.5, longestTape, 1.6),
			switchKnob("bars", "Bars", 0, "free", "half", "one", "two"),
			percentKnob("feedback", "Layers", 0, 75),
			percentKnob("mix", "Mix", 0, 46),
			percentKnob("wear", "Wear", 0, 40),
			percentKnob("width", "Width", 0, 60),
			switchKnob("record", "Record", 0, "on", "hold").live(),
		}})
}

// tapeLoop is a tape that runs from one recorder to another some way off, and what
// that plays goes to the first again. Layer goes over layer, and each pass
// wears the older ones: duller, softer and a little out of tune. On hold it
// records nothing and plays what is there for as long as one likes.
type tapeLoop struct {
	rest
	lines            [2]*signal.Delay
	at, to, fade     float32 // frames, from one length to another
	keep, open, wear signal.Smooth
	width, dry, wet  signal.Smooth
	dull, thin       [2]signal.OnePole
	split            [2]signal.OnePole
	drift            drift
	silent           int     // frames since the last sound came in
	life             float32 // half a minute after it the layers are gone
	restraint        restraint
	fresh            float32 // frames recorded since then
	held             float32 // from 0 to 1 on hold
}

const longestTape = 8.0 // seconds: whatever lasts half a minute goes round three times

func newTapeLoop() *tapeLoop {
	loop := &tapeLoop{drift: drift{seed: 31}, life: 1, restraint: restraint{most: 1, press: 1}, fresh: longestTape * Rate}
	for i := range loop.lines {
		loop.lines[i] = signal.NewDelay((longestTape + 0.1) * Rate)
		loop.split[i].Tune(700)
	}
	return loop
}

// works says that all but the mix and the switch itself wait while the tape is on
// hold.
func (*tapeLoop) works(knob int, _ bool, knobs func(int) float32) bool {
	return knob == 3 || knob == 6 || choice(knobs(6), 2) == 0 && (knob != 0 || choice(knobs(1), 4) == 0)
}

// loopTime returns the frames of a loop, or of bars of four beats, halved until
// they fit.
func loopTime(seconds, bars float32, context *Context) float32 {
	if bars := choice(bars, 4); bars > 0 && context.Tempo > 0 {
		seconds = 120 / context.Tempo * float32(int(1)<<(bars-1))
		for seconds > longestTape {
			seconds /= 2
		}
	}
	return seconds * Rate
}

func (t *tapeLoop) ProcessStereo(left, right, knobs []float32, context *Context) {
	first := t.asleep(left)
	loud := t.in
	if t.asleep(right) && first {
		return
	}
	t.in = max(t.in, loud)
	hold := float32(choice(knobs[6], 2))
	if t.silent += len(left); t.in > 0.002 || hold > 0 {
		t.silent = 0
	}
	fall := float32(1)
	if last := max(14*Rate, 3*t.at); float32(t.silent) > last {
		fall = 1 - 10.5/(29.5*Rate-last)
	} else if t.life < 0.01 {
		t.life, t.fresh = 1, 0 // what was left on the tape stays unheard
	}
	length := loopTime(knobs[0], knobs[1], context)
	if t.at == 0 {
		t.at, t.to = length, length
	}
	if t.fade == 0 && length != t.at {
		t.to, t.fade = length, 1.0/headFade
	}
	layers, wear, width := knobs[2]/100, knobs[4]/100, sqrt(knobs[5]/100)
	keep := layers * (1.25 - 0.27*layers)
	wet, dry := balance(knobs[3])
	wet *= 1.12 + 0.15*width // what the tape swallows, and what the other side does not get
	for i := range t.dull {
		t.dull[i].Tune(16000 * signal.Exp2(-5.5*wear))
		t.thin[i].Tune(60 * signal.Exp2(2.7*wear))
	}
	loud = 0
	var came, stayed float32
	for i := range left {
		t.held += 0.001 * (hold - t.held)
		if t.fade > 0 {
			if t.fade += 1.0 / headFade; t.fade >= 1 {
				t.at, t.fade = t.to, 0
			}
		}
		bend := 0.018 * Rate * follow(&t.wear, wear*wear*(1-hold)) * (1 + t.drift.next())
		played, to := [2]float32{}, curve(t.fade)
		for s, line := range t.lines {
			if t.fresh >= t.at {
				played[s] = (1 - to) * ago(line, t.at+bend)
			}
			if t.fade > 0 && t.fresh >= t.to {
				played[s] += to * ago(line, t.to+bend)
			}
		}
		if t.fresh < longestTape*Rate {
			t.fresh++
		}
		if fall < 1 {
			t.life *= fall
		} else {
			t.life += 0.0005 * (1 - t.life)
		}
		over, open, back := t.width.Next(width), t.open.Next(1-hold), t.keep.Next(keep*t.restraint.press)
		in := [2]float32{open * left[i], open * right[i] * (1 - over)}
		came += left[i]*left[i] + right[i]*right[i]
		for s, line := range t.lines {
			// each layer goes to the other side at its next pass
			old := played[s] + over*(played[1-s]-played[s])
			worn, _ := t.dull[s].Process(back * old)
			_, worn = t.thin[s].Process(worn)
			stayed += worn * worn
			line.Write(t.life * blend(signal.Bound(in[s]+worn), played[s], t.held))
		}
		wetLeft, wetRight := t.life*played[0], t.life*played[1]
		// apart, the first recorder is light and the second deep, so that one ear hears it too
		low, high := t.split[0].Process(wetLeft)
		wetLeft = (1-0.75*over)*low + (1+0.5*over)*high
		low, high = t.split[1].Process(wetRight)
		wetRight = (1+0.2*over)*low + (1-0.7*over)*high
		loud = max(loud, wetLeft, -wetLeft, wetRight, -wetRight)
		d, w := t.dry.Next(dry), t.wet.Next(wet)
		left[i], right[i] = overlapping(d*left[i], w*wetLeft), overlapping(d*right[i], w*wetRight)
	}
	// the old layers together get as loud as the playing at most, so that a new one is
	// always heard
	t.restraint.follow(came, stayed, t.in > 0.002, len(left))
	t.update(loud, len(left), (longestTape+1)*Rate)
}
