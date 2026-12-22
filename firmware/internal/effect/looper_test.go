package effect

import (
	"math"
	"slices"
	"testing"
)

func init() { neutral["looper"] = true } // it waits for a foot

// press holds the switch of a looper for some seconds.
type press struct {
	loop    int
	seconds float64
}

// loopWith plays a sound through a looper as a foot goes through the steps,
// and returns what comes out, without what goes in.
func loopWith(in []float32, set map[string]float32, steps ...press) []float32 {
	k := Find("looper")
	b, p, ctx := newLooper(), k.Defaults(), Context{Tempo: 120}
	for name, v := range set {
		p[knobIndex(k, name)] = v
	}
	b.Process(make([]float32, Frames), p, &ctx)
	out := slices.Clone(in)
	n := 0
	for _, s := range steps {
		p[0] = float32(s.loop)
		for to := n + int(s.seconds*Rate); n+Frames <= min(to, len(out)); n += Frames {
			b.Process(out[n:n+Frames], p, &ctx)
		}
	}
	for i := range out {
		out[i] -= in[i]
	}
	return out[:n]
}

// only keeps a stretch of a sound, in seconds.
func only(x []float32, from, to float64) []float32 {
	y := make([]float32, len(x))
	copy(y[int(from*Rate):int(to*Rate)], x[int(from*Rate):])
	return y
}

func TestLooperRepeats(t *testing.T) {
	in := only(guitar(4, 110, 146.8, 196), 0, 1.024)
	out := loopWith(in, nil, press{loopRecord, 1.024}, press{loopPlay, 2.9})
	length := int(1.024*Rate) / Frames * Frames
	for i := 2 * fade; i < length-fade; i += 7 {
		for _, round := range []int{1, 2} {
			if d := out[round*length+i] - in[i]; d > 1e-5 || d < -1e-5 {
				t.Fatalf("round %d differs by %v at frame %d", round, d, i)
			}
		}
	}
}

// A sine whose cycles do not fit the loop has no click at the seam, nor when
// any switch is turned at any time.
func TestLooperDoesNotClick(t *testing.T) {
	in := sine(220, 0.3, 12*Rate)
	steps := []press{{loopRecord, 0.777}, {loopPlay, 1}, {loopOverdub, 1.1}, {loopPlay, 0.4}, {loopStop, 0.3}, {loopPlay, 0.31},
		{loopRecord, 0.5}, {loopOverdub, 0.9}, {loopRecord, 0.45}, {loopStop, 0.2}, {loopOverdub, 0.8}, {loopClear, 0.2}, {loopOverdub, 0.4}, {loopPlay, 1}}
	for _, set := range []map[string]float32{
		{}, {"speed": 1}, {"direction": 1}, {"speed": 1, "direction": 1}, {"quantize": 1}, {"feedback": 50},
	} {
		// four sines on top of each other are as rough as 0.0001
		if r := roughness(loopWith(in, set, steps...)); r > 0.002 {
			t.Errorf("%v: a roughness of %.4f", set, r)
		}
	}
}

func TestLooperTurnsSpeedSmoothly(t *testing.T) {
	k := Find("looper")
	b, p, ctx := newLooper(), k.Defaults(), Context{Tempo: 120}
	in := only(sine(220, 0.3, 6*Rate), 0, 1)
	out := slices.Clone(in)
	for n := 0; n+Frames <= len(out); n += Frames {
		if p[0] = loopRecord; n == 0 {
			p[0] = loopStop
		} else if n > Rate {
			p[0] = loopPlay
			p[3], p[4] = float32(n/(Rate/3)%2), float32(n/(Rate/2)%2)
		}
		b.Process(out[n:n+Frames], p, &ctx)
	}
	if r := roughness(out[Rate+fade:]); r > 0.002 {
		t.Errorf("a roughness of %.4f", r)
	}
}

func TestLooperSpeedAndDirection(t *testing.T) {
	in := only(sine(880, 0.3, 4*Rate), 0, 1)
	click := make([]float32, 4*Rate)
	click[Rate/4] = 0.5
	for _, c := range []struct {
		speed, direction float32
		hz, at           float64
	}{{0, 0, 880, 1.25}, {1, 0, 440, 1.5}, {0, 1, 880, 1.75}, {1, 1, 440, 2.5}} {
		set := map[string]float32{"speed": c.speed, "direction": c.direction}
		steps := []press{{loopRecord, 1}, {loopPlay, 3}}
		if hz := loudestTone(loopWith(in, set, steps...)[Rate*3/2:]); math.Abs(hz-c.hz) > 6 {
			t.Errorf("%v: 880 Hz plays at %.0f Hz, want %.0f", set, hz, c.hz)
		}
		if at := float64(loudestFrame(loopWith(click, set, steps...)[:2*Rate+Rate*7/10], 0)) / Rate; math.Abs(at-c.at) > 0.003 {
			t.Errorf("%v: the click plays at %.3f s, want %.3f", set, at, c.at)
		}
	}
}

// Overdubs add up, also at half speed and backwards, and the feedback says how
// much of the loop stays.
func TestLooperOverdub(t *testing.T) {
	click := func(at ...float64) []float32 {
		x := make([]float32, 8*Rate)
		for _, s := range at {
			copy(x[int(s*Rate):], sine(500, 0.3, Rate/100))
		}
		return x
	}
	for _, set := range []map[string]float32{{}, {"speed": 1}, {"direction": 1}, {"speed": 1, "direction": 1}, {"feedback": 50}} {
		round := 1.0
		if set["speed"] == 1 {
			round = 2
		}
		out := loopWith(click(0.25, 1.4), set, press{loopRecord, 1}, press{loopOverdub, round}, press{loopPlay, 2 * round})
		again := int((1.4 + round) * Rate)
		if p := peak(out[again : again+Rate/100]); math.Abs(p-0.3) > 0.03 {
			t.Errorf("%v: the overdub comes back at %.2f, want 0.3", set, p)
		}
		want := 0.3
		if f, ok := set["feedback"]; ok {
			want *= float64(f) / 100
		}
		out = loopWith(click(0.25), set, press{loopRecord, 1}, press{loopOverdub, round}, press{loopPlay, round})
		if p := peak(out[int((1+round)*Rate):]); math.Abs(p-want) > 0.03 {
			t.Errorf("%v: the loop stays at %.2f, want %.2f", set, p, want)
		}
	}
}

func TestLooperQuantize(t *testing.T) {
	click := make([]float32, 8*Rate)
	copy(click[Rate/4:], sine(500, 0.3, Rate/100))
	for _, c := range []struct{ quantize, held, again float64 }{{1, 1.1, 1.25}, {1, 0.9, 1.25}, {2, 1.4, 2.25}, {2, 2.6, 4.25}} {
		out := loopWith(click, map[string]float32{"quantize": float32(c.quantize)}, press{loopRecord, c.held}, press{loopPlay, 5})
		first := int(c.again * Rate)
		if p := peak(out[first-10 : first+Rate/100]); p < 0.25 || peak(out[:first-10]) > 0.01 {
			t.Errorf("held for %.1f s, the loop does not come round at %v s", c.held, c.again)
		}
	}
}

func TestLooperStopsAndClears(t *testing.T) {
	in := only(guitar(6, 110, 146.8, 196), 0, 1)
	out := loopWith(in, nil, press{loopRecord, 1}, press{loopPlay, 0.7}, press{loopStop, 0.5}, press{loopPlay, 0.5}, press{loopClear, 0.5}, press{loopPlay, 0.5})
	if p := peak(out[Rate*18/10 : Rate*22/10]); p != 0 {
		t.Errorf("stopped, it still plays at %v", p)
	}
	start := int(2.2 * Rate)
	for i := 2 * fade; i < Rate/3; i += 7 {
		if d := out[start+i] - in[i]; d > 1e-5 || d < -1e-5 {
			t.Fatalf("after a stop it does not play from the start: %v off at frame %d", d, i)
		}
	}
	if p := peak(out[Rate*28/10:]); p != 0 {
		t.Errorf("cleared, it still plays at %v", p)
	}
	// a minute fits, and what is longer plays from there on
	long := make([]float32, 61*Rate)
	copy(long[Rate/10:], sine(500, 0.3, Rate/100))
	out = loopWith(long, nil, press{loopRecord, 61})
	if p := peak(out[60*Rate:]); p < 0.25 {
		t.Errorf("a full loop does not play: %v", p)
	}
}

// Its knobs are heard, as those of the other kinds are, once a loop plays.
func TestLooperKnobsAreHeard(t *testing.T) {
	steps := []press{{loopRecord, 1}, {loopOverdub, 2}, {loopPlay, 2}}
	k := Find("looper")
	for _, param := range k.Params[1:] {
		at := func(v float32) picture {
			set := map[string]float32{param.Name: v}
			s := slices.Clone(steps)
			if param.Name == "quantize" {
				s[0].seconds = 0.8
			}
			wet := loopWith(testSound, set, s...)
			for i := range wet {
				wet[i] += testSound[i]
			}
			return listen(wet)
		}
		d := apart(at(param.Min), at(param.Max))
		if param.Name == "quantize" {
			d = apart(at(0), at(1))
		}
		if d < 3 {
			t.Errorf("%s: only %.1f dB from end to end", param.Name, d)
		}
	}
}
