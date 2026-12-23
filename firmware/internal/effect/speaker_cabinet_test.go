package effect

import (
	"math"
	"math/rand/v2"
	"testing"
)

// The second microphone is heard once it is on, and best alone.
func init() {
	setup("speaker-cabinet", "second", map[string]float32{"balance": 100})
	for _, knob := range []string{"second-position", "second-distance", "second-angle"} {
		setup("speaker-cabinet", knob, map[string]float32{"second": 1, "balance": 100})
	}
	setup("speaker-cabinet", "second-delay", map[string]float32{"second": 1})
	setup("speaker-cabinet", "balance", map[string]float32{"second": 4})
}

// recorded makes plucked strings as dark as a guitar comes out of its pickups.
func recorded(samples []float32) []float32 {
	low := pole(500, 1)
	for i, v := range samples {
		samples[i], _ = low.Process(v)
		samples[i] *= 1.5
	}
	return samples
}

func TestSpeaker(t *testing.T) {
	kind := Find("speaker-cabinet")
	level := func(frequency float64, values map[string]float32) float64 {
		return at(settled(kind, frequency, 0.01, values), frequency)
	}
	for _, test := range []struct {
		what        string
		frequency   float64
		loud, quiet map[string]float32
		by          float64
	}{
		{"the centre is brighter than the edge", 4500, map[string]float32{"position": 0}, map[string]float32{"position": 100}, 6},
		{"lows swell close to the microphone", 110, map[string]float32{"distance": 1}, map[string]float32{"distance": 50}, 6},
		{"a condenser hears more highs than a ribbon", 8000, map[string]float32{"microphone": 1}, map[string]float32{"microphone": 2}, 6},
		{"a 1x15 goes deeper than a 1x8", 60, map[string]float32{"type": 4}, map[string]float32{"type": 0}, 12},
		{"a horn plays the highs that cones do not", 8000, map[string]float32{"type": 15}, map[string]float32{"type": 5}, 12},
	} {
		if d := level(test.frequency, test.loud) - level(test.frequency, test.quiet); d < test.by {
			t.Errorf("%s: only by %.1f dB", test.what, d)
		}
	}
	swell := func(microphone float32) float64 {
		return level(110, map[string]float32{"microphone": microphone, "distance": 1}) - level(110, map[string]float32{"microphone": microphone, "distance": 50})
	}
	if d := swell(0) - swell(3); d < 6 {
		t.Errorf("lows swell close to a dynamic microphone only %.1f dB more than close to a broadcast one", d)
	}
	middle := (level(400, nil) + level(800, nil) + level(1600, nil) + level(3200, nil)) / 4
	if d := middle - level(12000, nil); d < 25 {
		t.Errorf("12 kHz is only %.1f dB under the middle", d)
	}
	// every cabinet and microphone is about as loud as the guitar
	in := recorded(guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6))
	for b, name := range boxNames {
		for m, microphone := range microphoneNames {
			out := play(kind.New(), kind, in, with(kind, map[string]float32{"type": float32(b), "microphone": float32(m)}))
			if d := 20 * math.Log10(rootMeanSquare(out)/rootMeanSquare(in)); math.Abs(d) > 4 {
				t.Errorf("%s with a %s is %.1f dB louder than the guitar", name, microphone, d)
			}
		}
	}
}

// While the second microphone is off, or again off, nothing of it is heard, and the
// knobs that presets know by their place stay where they were.
func TestSecondMicrophoneOff(t *testing.T) {
	kind, in := Find("speaker-cabinet"), recorded(guitar(2, 110, 196))
	for i, name := range []string{"type", "microphone", "position", "distance", "angle", "drive", "room", "low", "high", "level"} {
		if kind.Parameters[i].Name != name {
			t.Errorf("knob %d is %s, not %s", i, kind.Parameters[i].Name, name)
		}
	}
	want := play(kind.New(), kind, in, with(kind, map[string]float32{"room": 0}))
	got := play(kind.New(), kind, in, func(frame int, knobs []float32) {
		knobs[6] = 0
		if knobs[10] = 0; frame >= Rate/8 && frame < Rate/2 {
			knobs[10] = 3
		}
	})
	for i, v := range want {
		if d := math.Abs(float64(got[i] - v)); d > 0 && i < Rate/8 || d > 1e-5 && i > Rate {
			t.Fatalf("frame %d is %.6f off", i, d)
		}
	}
}

// A second microphone makes the sound not louder. In the place of the first it changes
// nothing, until its delay does, and further away it takes some frequencies from it.
func TestSecondMicrophone(t *testing.T) {
	kind, in := Find("speaker-cabinet"), recorded(guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6))
	loud := func(values map[string]float32) float64 {
		return 20 * math.Log10(rootMeanSquare(play(kind.New(), kind, in, with(kind, values))))
	}
	for _, box := range []int{0, 2, 8, 15} {
		alone := loud(map[string]float32{"type": float32(box)})
		for second, microphone := range microphoneNames {
			for _, balance := range []float64{0, 50, 100} {
				values := map[string]float32{"type": float32(box), "second": float32(second + 1), "balance": float32(balance)}
				if d := loud(values) - alone; math.Abs(d) > 0.6+balance*0.022 {
					t.Errorf("%s with %v %% of a %s is %.1f dB louder", boxNames[box], balance, microphone, d)
				}
			}
		}
	}
	level := func(frequency float64, distance, balance, delay float32) float64 {
		return at(settled(kind, frequency, 0.01, map[string]float32{"second": 1, "second-position": 40, "second-angle": 0, "second-distance": distance, "second-delay": delay, "balance": balance, "room": 0}), frequency)
	}
	hole := func(frequency float64, distance float32) float64 {
		return min(level(frequency, distance, 0, 0), level(frequency, distance, 100, 0)) - level(frequency, distance, 50, 0)
	}
	deepest := 0.0
	for frequency := 100.0; frequency < 5000; frequency *= 1.2 {
		if d := hole(frequency, 3); math.Abs(d) > 0.1 {
			t.Errorf("two in one place change %.0f Hz by %.1f dB", frequency, d)
		}
		deepest = max(deepest, hole(frequency, 14))
	}
	if deepest < 6 {
		t.Errorf("a second one further away leaves a hole of only %.1f dB", deepest)
	}
	if d := level(1000, 3, 50, 0) - level(1000, 3, 50, 0.5); d < 10 {
		t.Errorf("a delay of half a wave takes only %.1f dB away", d)
	}
}

// Switched on, the second microphone stands beside the first and does not lay a blanket
// over it: in front of no cabinet do the highs fall by more than 4 dB against the body, or
// 6 with a ribbon, and no guitar cabinet falls below the darkest of 197 real ones. The
// middle keeps what two real microphones at their real distances leave of it.
func TestSecondMicrophoneIsNoBlanket(t *testing.T) {
	kind := Find("speaker-cabinet")
	const darkest = -16.4 // of the real ones, for a plain guitar
	hear := func(box, second int) (bright, middle float64) {
		knobs := kind.Defaults()
		knobs[0], knobs[10] = float32(box), float32(second)
		speaker := newSpeaker()
		speaker.Process(make([]float32, Frames), knobs, &Context{})
		between := func(from, to float32) (sum float64) {
			for bin := int(from / binWidth); bin < int(to/binWidth); bin++ {
				v := speaker.design.spectrum[bin]
				sum += float64(guitarPower[0][bin] * powerOf(complex(v[0], v[1])))
			}
			return 10 * math.Log10(sum)
		}
		body := between(150, 1000)
		return between(2000, 5000) - body, between(800, 1600) - 20*math.Log10(float64(speaker.design.loud.size()))
	}
	for box, name := range boxNames {
		alone, middle := hear(box, 0)
		guitar := box < 4 || box > 5 && box < 14
		for second, microphone := range microphoneNames {
			most, hole := 4.0, 11.0
			if microphone == "ribbon" {
				most, hole = 6, 13
			}
			bright, left := hear(box, second+1)
			if d := alone - bright; d > most {
				t.Errorf("%s loses %.1f dB of the highs to a %s", name, d, microphone)
			}
			if guitar && bright < darkest && alone >= darkest {
				t.Errorf("%s with a %s is at %.1f dB darker than every real one", name, microphone, bright)
			}
			if d := middle - left; d > hole {
				t.Errorf("%s loses %.1f dB of the middle to a %s", name, d, microphone)
			}
		}
	}
}

// The amps and the cabinet sound the same in blocks of any size, and turning
// their knobs allocates nothing.
func TestAmplifierBlocks(t *testing.T) {
	names := []string{"speaker-cabinet"}
	for name := range gains {
		names = append(names, name)
	}
	in := guitar(1, 110, 196)
	var context Context
	for _, name := range names {
		kind := Find(name)
		knobs := kind.Defaults()
		want, got := play(kind.New(), kind, in, nil), append([]float32(nil), in...)
		block, random := kind.New(), rand.New(rand.NewPCG(7, 8))
		for n := 0; n < len(got); {
			m := min(1+random.IntN(MaxFrames), len(got)-n)
			block.Process(got[n:n+m], knobs, &context)
			n += m
		}
		for i := range want[:len(want)/Frames*Frames] {
			if d := math.Abs(float64(got[i] - want[i])); d > 1e-4 {
				t.Errorf("%s: frame %d is %.5f off", name, i, d)
				break
			}
		}
		samples := make([]float32, Frames)
		if allocations := testing.AllocsPerRun(100, func() {
			for i, parameter := range kind.Parameters {
				knobs[i] = parameter.Min + random.Float32()*(parameter.Max-parameter.Min)
			}
			block.Process(samples, knobs, &context)
		}); allocations > 0 {
			t.Errorf("%s allocates %v times a block", name, allocations)
		}
	}
}
