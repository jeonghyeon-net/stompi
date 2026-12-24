package effect

import (
	"math"
	"slices"
	"testing"
)

func init() { neutral["looper"] = true } // it waits for a foot

// press holds the switch of a looper for some seconds.
type press struct {
	loop    LooperPress
	seconds float64
}

// loopWith plays a sound through a looper as a foot goes through the steps,
// and returns what comes out, without what goes in.
func loopWith(in []float32, set map[string]float32, steps ...press) []float32 {
	kind := Find("looper")
	block, knobs, context := Find("looper").New().(*Looper), kind.Defaults(), Context{Tempo: 120}
	for name, v := range set {
		knobs[knobIndex(kind, name)] = v
	}
	for _, side := range block.tape.sides {
		for i := range side {
			side[i] = float32(math.NaN())
		}
	}
	block.Process(make([]float32, Frames), knobs, &context)
	out := slices.Clone(in)
	frame := 0
	for _, press := range steps {
		knobs[0] = float32(press.loop)
		for to := frame + int(press.seconds*Rate); frame+Frames <= min(to, len(out)); frame += Frames {
			block.Process(out[frame:frame+Frames], knobs, &context)
		}
	}
	for i := range out {
		out[i] -= in[i]
	}
	numbers(out)
	return out[:frame]
}

// only keeps a stretch of a sound, in seconds.
func only(samples []float32, from, to float64) []float32 {
	output := make([]float32, len(samples))
	copy(output[int(from*Rate):int(to*Rate)], samples[int(from*Rate):])
	return output
}

func TestLooperRepeats(t *testing.T) {
	in := only(guitar(4, 110, 146.8, 196), 0, 1.024)
	out := loopWith(in, nil, press{PressRecord, 1.024}, press{PressPlay, 2.9})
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
	in := sine(220, 0.3, 15*Rate)
	steps := []press{{PressStop, 0.1}, {PressRecord, 0.777}, {PressPlay, 1}, {PressOverdub, 1.1}, {PressPlay, 0.4}, {PressStop, 0.3}, {PressPlay, 0.31},
		{PressRecord, 0.5}, {PressOverdub, 0.9}, {PressRecord, 0.45}, {PressStop, 0.2}, {PressOverdub, 0.8}, {PressClear, 0.2}, {PressOverdub, 0.4}, {PressPlay, 1},
		{PressUndo, 0.3}, {PressRedo, 0.31}, {PressUndo, 0.005}, {PressRedo, 0.3}, {PressUndo, 0.3}, {PressOverdub, 0.7}, {PressUndo, 0.4}, {PressStop, 0.1}}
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
	kind := Find("looper")
	block, knobs, context := Find("looper").New().(*Looper), kind.Defaults(), Context{Tempo: 120}
	in := only(sine(220, 0.3, 6*Rate), 0, 1)
	out := slices.Clone(in)
	for n := 0; n+Frames <= len(out); n += Frames {
		if knobs[0] = float32(PressRecord); n == 0 {
			knobs[0] = float32(PressStop)
		} else if n > Rate {
			knobs[0] = float32(PressPlay)
			knobs[3], knobs[4] = float32(n/(Rate/3)%2), float32(n/(Rate/2)%2)
		}
		block.Process(out[n:n+Frames], knobs, &context)
	}
	if r := roughness(out[Rate+fade:]); r > 0.002 {
		t.Errorf("a roughness of %.4f", r)
	}
}

func TestLooperSpeedAndDirection(t *testing.T) {
	in := only(sine(880, 0.3, 4*Rate), 0, 1)
	click := make([]float32, 4*Rate)
	click[Rate/4] = 0.5
	for _, test := range []struct {
		speed, direction float32
		frequency, at    float64
	}{{0, 0, 880, 1.25}, {1, 0, 440, 1.5}, {0, 1, 880, 1.75}, {1, 1, 440, 2.5}} {
		set := map[string]float32{"speed": test.speed, "direction": test.direction}
		steps := []press{{PressRecord, 1}, {PressPlay, 3}}
		if frequency := loudestTone(loopWith(in, set, steps...)[Rate*3/2:]); math.Abs(frequency-test.frequency) > 6 {
			t.Errorf("%v: 880 Hz plays at %.0f Hz, want %.0f", set, frequency, test.frequency)
		}
		if at := float64(loudestFrame(loopWith(click, set, steps...)[:2*Rate+Rate*7/10], 0)) / Rate; math.Abs(at-test.at) > 0.003 {
			t.Errorf("%v: the click plays at %.3f s, want %.3f", set, at, test.at)
		}
	}
}

// Overdubs add up, also at half speed and backwards, and the feedback says how
// much of the loop stays.
func TestLooperOverdub(t *testing.T) {
	click := func(at ...float64) []float32 {
		samples := make([]float32, 8*Rate)
		for _, s := range at {
			copy(samples[int(s*Rate):], sine(500, 0.3, Rate/100))
		}
		return samples
	}
	for _, set := range []map[string]float32{{}, {"speed": 1}, {"direction": 1}, {"speed": 1, "direction": 1}, {"feedback": 50}} {
		round := 1.0
		if set["speed"] == 1 {
			round = 2
		}
		out := loopWith(click(0.25, 1.4), set, press{PressRecord, 1}, press{PressOverdub, round}, press{PressPlay, 2 * round})
		again := int((1.4 + round) * Rate)
		if p := peak(out[again : again+Rate/100]); math.Abs(p-0.3) > 0.03 {
			t.Errorf("%v: the overdub comes back at %.2f, want 0.3", set, p)
		}
		want := 0.3
		if f, ok := set["feedback"]; ok {
			want *= float64(f) / 100
		}
		out = loopWith(click(0.25), set, press{PressRecord, 1}, press{PressOverdub, round}, press{PressPlay, round})
		if p := peak(out[int((1+round)*Rate):]); math.Abs(p-want) > 0.03 {
			t.Errorf("%v: the loop stays at %.2f, want %.2f", set, p, want)
		}
	}
}

func TestLooperQuantize(t *testing.T) {
	click := make([]float32, 8*Rate)
	copy(click[Rate/4:], sine(500, 0.3, Rate/100))
	for _, test := range []struct{ quantize, held, again float64 }{{1, 1.1, 1.25}, {1, 0.9, 1.25}, {2, 1.4, 2.25}, {2, 2.6, 4.25}} {
		out := loopWith(click, map[string]float32{"quantize": float32(test.quantize)}, press{PressRecord, test.held}, press{PressPlay, 5})
		first := int(test.again * Rate)
		if p := peak(out[first-10 : first+Rate/100]); p < 0.25 || peak(out[:first-10]) > 0.01 {
			t.Errorf("held for %.1f s, the loop does not come round at %v s", test.held, test.again)
		}
	}
}

func TestLooperStopsAndClears(t *testing.T) {
	in := only(guitar(6, 110, 146.8, 196), 0, 1)
	out := loopWith(in, nil, press{PressRecord, 1}, press{PressPlay, 0.7}, press{PressStop, 0.5}, press{PressPlay, 0.5}, press{PressClear, 0.5}, press{PressPlay, 0.5})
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
	out = loopWith(long, nil, press{PressRecord, 61})
	if p := peak(out[60*Rate:]); p < 0.25 {
		t.Errorf("a full loop does not play: %v", p)
	}
}

// Undo takes the last overdub off, also one of many rounds, half speed or a turn of the
// tape, and redo brings it back. The next overdub begins from what is heard.
func TestLooperUndo(t *testing.T) {
	ring := func(from float64, frequency float64) []float32 {
		samples := make([]float32, 40*Rate)
		copy(samples[int(from*Rate):], sine(frequency, 0.2, Rate*7/10))
		return samples
	}
	add := func(all ...[]float32) []float32 {
		sum := slices.Clone(all[0])
		for _, other := range all[1:] {
			for i, v := range other {
				sum[i] += v
			}
		}
		return sum
	}
	const first, second, third = 400, 700, 1100
	has := func(out []float32, from float64, what string, wanted ...float64) {
		t.Helper()
		for _, frequency := range []float64{first, second, third} {
			level := toneIn(out[int(from*Rate):int((from+1)*Rate)], frequency)
			if want := slices.Contains(wanted, frequency); want != (level > 0.05) || !want && level > 0.002 {
				t.Errorf("%s: %v Hz at %.4f", what, frequency, level)
			}
		}
	}
	for _, set := range []map[string]float32{{}, {"direction": 1}} {
		in := add(ring(0.1, first), ring(1.1, second), ring(12.1, third))
		out := loopWith(in, set, press{PressRecord, 1}, press{PressOverdub, 3}, press{PressUndo, 2}, press{PressRedo, 2}, press{PressStop, 1},
			press{PressUndo, 1}, press{PressPlay, 1}, press{PressRedo, 1}, press{PressOverdub, 3}, press{PressUndo, 2}, press{PressRedo, 2})
		has(out, 2.5, "overdubbed", first, second)
		has(out, 4.5, "undone", first)
		has(out, 6.5, "back again", first, second)
		has(out, 10, "undone while it plays", first)
		has(out, 11, "back once more", first, second)
		has(out, 13.9, "overdubbed twice", first, second, third)
		has(out, 15.5, "the second undone", first, second)
		has(out, 17.5, "the second back", first, second, third)
	}
	// pressed at once, over a loop that is too long to be on the other tape yet
	in := add(ring(0.1, first), ring(30.3, second))
	out := loopWith(in, nil, press{PressRecord, 30}, press{PressOverdub, 0.4}, press{PressUndo, 9})
	has(out, 30.1, "undone at once", first)
	if level := toneIn(out[32*Rate:39*Rate], second); level > 0.001 {
		t.Errorf("of the undone overdub %.4f is left", level)
	}
}

// Its knobs are heard, as those of the other kinds are, once a loop plays.
func TestLooperKnobsAreHeard(t *testing.T) {
	steps := []press{{PressRecord, 1}, {PressOverdub, 2}, {PressPlay, 2}}
	kind := Find("looper")
	for _, parameter := range kind.Parameters[1:] {
		at := func(value float32) picture {
			set := map[string]float32{parameter.Name: value}
			presses := slices.Clone(steps)
			if parameter.Name == "quantize" {
				presses[0].seconds = 0.8
			}
			wet := loopWith(testSound, set, presses...)
			for i := range wet {
				wet[i] += testSound[i]
			}
			return listen(wet)
		}
		difference := apart(at(parameter.Min), at(parameter.Max))
		if parameter.Name == "quantize" {
			difference = apart(at(0), at(1))
		}
		if difference < 3 {
			t.Errorf("%s: only %.1f dB from end to end", parameter.Name, difference)
		}
	}
}

// The tapes hold anything until something is recorded, and nothing of that is heard.
func TestLooperPlaysOnlyWhatWasRecorded(t *testing.T) {
	in := sine(300, 0.2, 30*Rate)
	for _, set := range []map[string]float32{{}, {"direction": 1}, {"speed": 1}, {"quantize": 2}} {
		out := loopWith(in, set, press{PressRecord, 1}, press{PressOverdub, 0.3}, press{PressUndo, 1}, press{PressRedo, 1}, press{PressRecord, 2.5},
			press{PressPlay, 3}, press{PressRecord, 0.2}, press{PressOverdub, 2}, press{PressUndo, 2}, press{PressClear, 1}, press{PressOverdub, 1}, press{PressPlay, 2})
		for i, v := range out {
			if v != v {
				t.Fatalf("%v: something else after %.2f s", set, float64(i)/Rate)
			}
		}
	}
}
