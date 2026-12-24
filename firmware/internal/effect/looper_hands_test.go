package effect

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
)

// session is a guitar and a foot at a looper, frame by frame.
type session struct {
	*testing.T
	looper  *Looper
	knobs   []float32
	context Context
	in, out []float32
	size    int
}

func newSession(t *testing.T, settings LooperSettings, in []float32) *session {
	looper := newLooper(20*Rate, 40*Rate)
	looper.Configure(settings)
	return &session{T: t, looper: looper, knobs: Find("looper").Defaults(), context: Context{Tempo: 120}, in: in, size: Frames}
}

// to plays up to a frame.
func (p *session) to(frame int) {
	for len(p.out) < frame {
		count := min(p.size, frame-len(p.out))
		left := append([]float32(nil), p.in[len(p.out):len(p.out)+count]...)
		right := append([]float32(nil), left...)
		p.context.Frame = len(p.out) + Rate
		p.looper.hear(left, p.context.Frame)
		p.looper.ProcessStereo(left, right, p.knobs, &p.context)
		p.looper.addClick(left, right)
		numbers(left)
		for _, v := range left {
			p.out = append(p.out, v-p.in[len(p.out)])
		}
	}
}

// foot presses at a frame, of which the looper hears some frames later.
func (p *session) foot(press LooperPress, frame, late int) {
	p.to(frame + late)
	p.looper.Press(press, frame+Rate)
}

func (p *session) is(mode LooperMode) {
	p.Helper()
	p.to(len(p.out) + p.size)
	if now := p.looper.State(); now.Mode != mode {
		p.Errorf("at %.3f s: %+v, want the mode %d", float64(len(p.out))/Rate, now, mode)
	}
}

// same checks that the output has a stretch of the input again.
func (p *session) same(what string, out, in, count int) {
	p.Helper()
	most, at := 0.0, 0
	for i := range count {
		if d := math.Abs(float64(p.out[out+i] - p.in[in+i])); d > most {
			most, at = d, i
		}
	}
	if most > 2e-6 {
		p.Errorf("%s: %.4f off after %d frames", what, most, at)
	}
}

// plucks are strings that are struck at some frames, with all of the attack.
func plucks(length int, at ...int) []float32 {
	samples := make([]float32, length)
	for n, from := range at {
		for i := range min(Rate/5, length-from) {
			samples[from+i] += 0.4 * float32(math.Exp(-float64(i)/2500)*math.Cos(float64(i)*0.03*(1+0.21*float64(n))))
		}
	}
	return samples
}

// A press that comes late begins and ends the loop where the foot was, and the first attack
// comes back as it was played.
func TestLooperKeepsTheAttack(t *testing.T) {
	const start, end = 10007, 10007 + 37123
	for _, late := range []int{0, 700, 4000} {
		p := newSession(t, LooperSettings{}, plucks(5*Rate, start, end))
		p.foot(PressSwitch, start, late)
		p.foot(PressSwitch, end, late)
		p.to(4 * Rate)
		p.same("the second round", end+end-start, start, end-start-fade)
		p.same("the third round", end+2*(end-start), start, end-start-fade)
		p.same("the first round, once it is in", end+late+2*quick, start+late+2*quick, end-start-fade-late-2*quick)
	}
}

// An overdub is on the frame where it was played, however late the press, the pedal or the
// overdub before.
func TestLooperOverdubsToTheFrame(t *testing.T) {
	const length = Rate
	for _, answer := range []int{0, roundTrip} {
		first, second, third := 1000, 1000+length+12000, 1000+3*length+30011
		p := newSession(t, LooperSettings{}, plucks(9*Rate, first, second+answer, third+answer))
		p.context.Late = answer
		p.foot(PressRecordSwitch, first, 0)
		p.foot(PressRecordSwitch, first+length, 300)
		p.foot(PressRecordSwitch, second, 1500) // right on the pick
		p.foot(PressRecordSwitch, second+length/2, 1500)
		p.foot(PressRecordSwitch, third-500, 100)
		p.foot(PressRecordSwitch, third+length/2, 100)
		p.to(8 * Rate)
		for round := 5; round < 7; round++ {
			p.same("the loop", first+round*length, first, Rate/6)
			p.same("the first overdub", second+(round-1)*length, second+answer, Rate/6)
			p.same("the second", third+(round-3)*length, third+answer, Rate/6)
		}
	}
}

// The clicks of a count-in are at the beats, the recording starts on the one, a loop of bars
// is as long as they are, and no click is on the tape.
func TestLooperCountsIn(t *testing.T) {
	for _, tempo := range []float32{40, 61.7, 120, 173, 300} {
		for _, beats := range []int{3, 4} {
			for _, overdubs := range []bool{false, true} {
				beat := 60 * Rate / float64(tempo)
				bar := int(math.Round(float64(beats) * beat))
				press := 5000
				one := press + 240 + bar
				p := newSession(t, LooperSettings{Start: StartCounted, Count: beats, Bars: 1, Beats: beats, Overdubs: overdubs, Click: ClickRecord, Threshold: -40},
					plucks(one+3*bar+Rate, one+roundTrip))
				p.context.Tempo, p.context.Late = tempo, roundTrip
				p.foot(PressSwitch, press, 240)
				p.is(LooperCounting)
				p.to(one + bar)
				for i := range 2 * beats {
					at := one - bar + int(math.Round(float64(i)*beat))
					if i >= beats { // while it records
						at = one + int(math.Round(float64(i-beats)*beat))
					}
					if before, after := peak(p.out[at-40:at]), peak(p.out[at:at+40]); before > 1e-4 || after < 0.1 {
						t.Errorf("%v: beat %d is not at %d: %.4f before, %.4f after", tempo, i, at, before, after)
					}
				}
				want := LooperPlaying
				if overdubs {
					want = LooperOverdubbing
				}
				p.is(want)
				if length := p.looper.State().Length; length != bar {
					t.Errorf("%v: a bar of %d frames is %d long", tempo, bar, length)
				}
				p.to(one + 3*bar)
				for round := 1; round < 3; round++ {
					p.same(fmt.Sprintf("%v, round %d", tempo, round), one+round*bar, one+roundTrip, bar-fade)
				}
			}
		}
	}
}

func noise(samples []float32, level float32) []float32 {
	random := rand.New(rand.NewPCG(1, 2))
	for i := range samples {
		samples[i] += level * (2*random.Float32() - 1)
	}
	return samples
}

// Armed, the looper waits through the noise and what still rings, and has all of the first
// note. The loop ends by itself.
func TestLooperStartsByPlaying(t *testing.T) {
	const note = 3*Rate + 1234
	for _, slow := range []int{0, 5, 20} { // milliseconds that the note takes to be there
		in := plucks(9*Rate, note)
		for i := range slow * Rate / 1000 {
			in[note+i] *= float32(i) / float32(slow*Rate/1000)
		}
		for i := range 2 * Rate { // the last chord still rings, louder than the threshold
			in[Rate/2+i] += 0.05 * float32(math.Exp(-float64(i)/30000)*math.Sin(float64(i)*0.02))
		}
		p := newSession(t, LooperSettings{Start: StartPlayed, Bars: 1, Threshold: -40}, noise(in, 0.0008))
		p.foot(PressSwitch, Rate, 0)
		p.is(LooperArmed)
		p.to(note + 30*Rate/1000)
		p.is(LooperRecording)
		p.to(note + 2*Rate)
		p.is(LooperPlaying)
		start := p.looper.origin - Rate
		if early := note - start; early < 0 || early > 60*Rate/1000 {
			t.Errorf("a note that rises for %d ms at %d starts the loop at %d", slow, note, start)
		}
		p.to(8 * Rate)
		p.same("all of the note", note+2*Rate, note, Rate/2)
	}
}

// As many overdubs as there is room for can be undone, and come back.
func TestLooperUndoesMany(t *testing.T) {
	const length, layers = Rate, 11
	var at []int
	for i := range layers {
		at = append(at, i*2*length+i*3000+100)
	}
	p := newSession(t, LooperSettings{}, plucks(80*length, at...))
	p.foot(PressRecord, 0, 0)
	for i := range layers - 1 {
		p.foot(PressOverdub, (2*i+1)*length, 0)
		p.foot(PressPlay, (2*i+3)*length, 0)
	}
	now := (2*layers + 1) * length
	has := func(count int) {
		t.Helper()
		now += 2 * length
		p.to(now)
		for i, from := range at {
			start := now - length + from%length
			level, other := 0.0, 0.0
			for n := range 200 {
				level += float64(p.out[start+n] * p.in[from+n])
				other += float64(p.in[from+n] * p.in[from+n])
			}
			if there := level > other/2; there != (i < count) && start+200 < now {
				t.Errorf("with %d layers number %d is there: %v", count, i, there)
			}
		}
	}
	has(layers)
	for i := range mostLayers {
		p.foot(PressUndo, now, 0)
		has(layers - 1 - i)
	}
	p.foot(PressUndo, now, 0)
	has(layers - mostLayers)
	if state := p.looper.State(); state.Layers != 0 || state.Undone != mostLayers {
		t.Errorf("all undone: %+v", state)
	}
	for i := range mostLayers {
		p.foot(PressRedo, now, 0)
		has(layers - mostLayers + 1 + i)
	}
}

// A loop does not change by a bit in a thousand rounds of overdubbing nothing.
func TestLooperLosesNothing(t *testing.T) {
	const length = Rate / 4
	in := noise(make([]float32, 1100*length), 0.3)
	clear(in[2*length:])
	p := newSession(t, LooperSettings{}, in)
	p.foot(PressRecord, length, 0)
	p.foot(PressOverdub, 2*length, 0)
	p.to(1099 * length)
	for i := range length {
		if p.out[1098*length+i] != p.out[4*length+i] {
			t.Fatalf("frame %d was %v and is %v", i, p.out[4*length+i], p.out[1098*length+i])
		}
	}
}

// The size of the blocks changes nothing.
func TestLooperIsTheSameInAnyBlock(t *testing.T) {
	in := noise(plucks(14*Rate, 20000, 60000, 110000, 200000, 300000), 0.01)
	var outs [][]float32
	for _, size := range []int{1, 16, 32, 77} {
		p := newSession(t, LooperSettings{Click: ClickAlways, Start: StartCounted, Count: 2, Bars: 1}, in)
		p.size = size
		for i, step := range []LooperPress{PressSwitch, PressOverdub, PressPlay, PressUndo, PressRedo, PressOverdub, PressUndo, PressStop, PressPlay, PressOnce, PressClear, PressUndo, PressPlay} {
			if i > 0 {
				p.to(77 * 16 * 32 * (3 + i))
			}
			p.looper.Press(step, len(p.out)+Rate)
			switch i {
			case 3:
				p.knobs[3] = 1
			case 6:
				p.knobs[4] = 1
			}
		}
		p.to(77 * 16 * 32 * 17)
		outs = append(outs, p.out)
	}
	for n, out := range outs[1:] {
		for i, v := range out {
			if d := v - outs[0][i]; d > 1e-6 || d < -1e-6 {
				t.Fatalf("case %d: %v off at frame %d", n, d, i)
			}
		}
	}
	if peak(outs[0]) < 0.3 {
		t.Error("nothing plays")
	}
}

// One switch does everything.
func TestLooperOneSwitch(t *testing.T) {
	in := noise(make([]float32, 60*Rate), 0.1)
	var p *session
	press := func() { p.looper.Press(PressSwitch, len(p.out)+Rate) }
	wait := func(seconds float64) { p.to(len(p.out) + int(seconds*Rate)) }
	double := func() { press(); wait(0.25); press() }
	hold := func() { press(); wait(1); p.looper.Press(PressHold, len(p.out)+Rate) }
	layers := func(layers, undone int) {
		t.Helper()
		if state := p.looper.State(); state.Layers != layers || state.Undone != undone {
			t.Errorf("%+v, want %d layers and %d undone", state, layers, undone)
		}
	}
	for name, how := range map[string]func(){"double": double, "hold": hold} {
		t.Log(name)
		p = newSession(t, LooperSettings{}, in)
		how() // empty: nothing came of it
		p.is(LooperEmpty)
		p.looper.Configure(LooperSettings{Start: StartCounted, Count: 4})
		press()
		wait(1)
		p.is(LooperCounting)
		how()
		p.is(LooperEmpty)
		p.looper.Configure(LooperSettings{Start: StartPlayed})
		press()
		p.looper.Configure(LooperSettings{})
		wait(0.5)
		press() // the noise has started it
		wait(1)
		p.is(LooperPlaying)
		press()
		wait(1)
		p.is(LooperOverdubbing)
		press()
		wait(1)
		p.is(LooperPlaying)
		layers(1, 0)
		if how(); name == "hold" {
			p.is(LooperPlaying)
			layers(0, 1)
			wait(1)
			how()
			p.is(LooperPlaying)
			layers(1, 0)
			press()
			wait(1)
			how() // while it overdubs
			p.is(LooperPlaying)
			layers(1, 1)
			wait(1)
			double()
		}
		p.is(LooperStopped)
		wait(1)
		press()
		wait(0.5)
		p.is(LooperPlaying)
		press()
		wait(1)
		p.is(LooperOverdubbing)
		double()
		p.is(LooperStopped)
		wait(1)
		how()
		p.is(LooperEmpty)
		p.looper.Press(PressUndo, len(p.out)+Rate)
		p.is(LooperStopped)
		wait(1)
		press()
		wait(1)
		p.is(LooperPlaying)
		p.looper.Press(PressClear, len(p.out)+Rate)
		press()
		wait(1)
		p.is(LooperRecording)
		how()
		if name == "hold" {
			p.is(LooperEmpty)
		} else {
			p.is(LooperStopped)
			if length := p.looper.State().Length; length < Rate-2*Frames || length > Rate+2*Frames {
				t.Errorf("stopped by two presses, a loop of a second has %d frames", length)
			}
		}
	}
}

// It stops at once, at the end, or slowly, and at once when it is asked again.
func TestLooperStops(t *testing.T) {
	in := sine(330, 0.3, 20*Rate)
	clear(in[2*Rate:])
	for _, test := range []struct {
		stop         int
		again        bool
		silent, last float64
	}{{0, false, 2.71, 0}, {StopEnd, false, 3.001, 2.98}, {StopFade, false, 4.71, 4}, {StopEnd, true, 2.81, 2.75}, {StopFade, true, 2.81, 2.75}} {
		p := newSession(t, LooperSettings{Stop: test.stop, Fade: 2}, in)
		p.foot(PressSwitch, Rate, 0)
		p.foot(PressSwitch, 2*Rate, 0)
		p.foot(PressStop, 2*Rate+7*Rate/10, 0)
		if test.again {
			p.foot(PressStop, 2*Rate+8*Rate/10, 0)
		}
		p.to(6 * Rate)
		if p := peak(p.out[int(test.silent*Rate):]); p != 0 {
			t.Errorf("%+v: %.4f", test, p)
		}
		if test.last > 0 && peak(p.out[int(test.last*Rate):]) < 0.01 {
			t.Errorf("%+v: silent too early", test)
		}
		if r := roughness(p.out[2*Rate+fade:]); r > 0.002 {
			t.Errorf("%+v: a roughness of %.4f", test, r)
		}
		p.is(LooperStopped)
	}
}

// Once plays to the end, and starts again when it is asked again.
func TestLooperPlaysOnce(t *testing.T) {
	p := newSession(t, LooperSettings{}, plucks(9*Rate, Rate))
	p.foot(PressSwitch, Rate, 0)
	p.foot(PressStop, 2*Rate, 0)
	p.foot(PressOnce, 3*Rate, 0)
	p.foot(PressOnce, 3*Rate+Rate/2, 0)
	p.is(LooperPlaying)
	p.to(5 * Rate)
	p.is(LooperStopped)
	for from, count := range map[int]int{3 * Rate: Rate / 3, 3*Rate + Rate/2: Rate - fade} {
		p.same("once", from+quick, Rate+quick, count-quick)
	}
	if peak(p.out[4*Rate+Rate/2+10:]) != 0 {
		t.Error("it goes on after the end")
	}
}

// An overdub waits for the start of the loop, or for the guitar.
func TestLooperOverdubWaits(t *testing.T) {
	for _, wait := range []int{StartCounted, StartPlayed} {
		in := plucks(9*Rate, Rate, 2*Rate+Rate*3/4, 3*Rate+Rate/3)
		p := newSession(t, LooperSettings{Overdub: wait, Threshold: -40}, in)
		p.foot(PressSwitch, Rate, 0)
		p.foot(PressSwitch, 2*Rate, 0)
		p.foot(PressSwitch, 2*Rate+Rate/2, 0)
		p.is(LooperPlaying)
		p.to(4 * Rate)
		p.is(LooperOverdubbing)
		p.to(6 * Rate)
		if missed := peak(p.out[5*Rate+Rate*3/4 : 6*Rate]); missed > 0.2 != (wait == StartPlayed) {
			t.Errorf("%d: before the start of the loop there is %.2f", wait, missed)
		}
	}
}
