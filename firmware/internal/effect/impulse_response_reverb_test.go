package effect

import (
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func load(t testing.TB, kind string, file []byte) Block {
	t.Helper()
	block := Find(kind).New()
	if err := block.(Loader).Load("test.wav", file); err != nil {
		t.Fatal(err)
	}
	return block
}

func TestImpulseKnobs(t *testing.T) {
	left, right := roomResponse(48000, 1.5, 1), roomResponse(48000, 1.5, 2)
	stereo := interleave(left, right, 48000)
	small := encode(cabinetResponse(48000, 5000, 0.1), 48000, 3, 32, 1, false)
	t.Run("impulse-response", func(t *testing.T) {
		// its phases differ only with the dry sound beside them
		other := encode(cabinetResponse(48000, 2500, 0.1), 48000, 3, 32, 1, false)
		knobs(t, Find("impulse-response"), func(knob string) Block {
			block := load(t, "impulse-response", small)
			if knob == "balance" || strings.HasPrefix(knob, "second") {
				second := other
				if knob == "second-delay" {
					second = small
				}
				if err := block.(Pair).LoadSecond("other.wav", second); err != nil {
					t.Fatal(err)
				}
			}
			return block
		}, map[string]map[string]float32{
			"polarity": {"mix": 50}, "phase": {"mix": 50}, "delay": {"mix": 65}, "second-delay": {"balance": 40, "second-polarity": 1},
		})
	})
	t.Run("impulse-response-reverb", func(t *testing.T) {
		wet := map[string]float32{"mix": 100}
		knobs(t, Find("impulse-response-reverb"), func(string) Block { return load(t, "impulse-response-reverb", stereo) }, map[string]map[string]float32{
			"size": wet, "decay": wet, "level": wet, "width": wet, "duck": wet, "attack": wet, "low": wet, "high": wet, "pre-delay": wet,
		})
	})
}

// A stereo file makes the chain stereo, and a mono one does not.
func TestImpulseSides(t *testing.T) {
	left, right := cabinetResponse(48000, 5000, 0.1), cabinetResponse(48000, 3000, 0.1)
	for _, stereo := range []bool{false, true} {
		file := encode(left, 48000, 3, 32, 1, false)
		if stereo {
			file = interleave(left, right, 48000)
		}
		kind := Find("impulse-response")
		chain := &Chain{Slots: []*Slot{NewSlot(1, kind, load(t, "impulse-response", file), true, nil), NewSlot(2, gainKind, gain{}, true, []float32{1})}}
		if twins := chain.Twins(); (len(twins) == 1) != stereo {
			t.Errorf("stereo %v: %d twins", stereo, len(twins))
		}
		if got := chain.Process(make([]float32, Frames), make([]float32, Frames), &Context{}); got != stereo {
			t.Errorf("stereo %v makes stereo %v", stereo, got)
		}
	}
}

// Knobs that turn all the time, those of the shape too, must not click: a low
// sine stays as smooth as it was. Nor may they allocate.
func TestImpulseTurns(t *testing.T) {
	left, right := roomResponse(48000, 0.5, 1), roomResponse(48000, 0.5, 2)
	for _, name := range []string{"impulse-response", "impulse-response-reverb"} {
		kind, block := Find(name), load(t, name, interleave(left, right, 48000))
		knobs, random := kind.Defaults(), rand.New(rand.NewPCG(3, 4))
		var last, most, loud float64
		samples, output := make([]float32, Frames), make([]float32, Frames)
		context := &Context{Tempo: 120}
		for n := range 6 * Rate / Frames {
			if n > Rate/Frames && n%20 == 0 {
				i := random.IntN(len(knobs))
				if parameter := kind.Parameters[i]; parameter.Choices == nil || parameter.Name == "phase" || parameter.Name == "direction" {
					knobs[i] = parameter.Min + random.Float32()*(parameter.Max-parameter.Min)
				}
			}
			for i := range samples {
				samples[i] = 0.5 * float32(math.Sin(2*math.Pi*110*float64(n*Frames+i)/Rate))
				output[i] = samples[i]
			}
			block.(Stereo).ProcessStereo(samples, output, knobs, context)
			for _, v := range samples {
				if n > 10 {
					most = max(most, math.Abs(float64(v)-last))
				}
				last = float64(v)
				loud = max(loud, math.Abs(last))
			}
			if n%50 == 0 {
				time.Sleep(time.Millisecond)
			}
		}
		// a sine of this level steps by at most 0.0144 of it
		t.Logf("%s: up to %.2f, steps up to %.4f of it", name, loud, most/loud)
		if loud > 8 || most > 0.04*loud {
			t.Errorf("%s: up to %.2f, steps up to %.4f of it", name, loud, most/loud)
		}
		if n := testing.AllocsPerRun(100, func() { block.(Stereo).ProcessStereo(samples, output, knobs, context) }); n != 0 {
			t.Errorf("%s: Process allocates %v times", name, n)
		}
	}
}

// Nor may a knob click that leaves the place where it changes nothing, at once.
func TestImpulseLeaps(t *testing.T) {
	file := encode(roomResponse(48000, 0.3, 1), 48000, 3, 32, 1, false)
	for _, name := range []string{"impulse-response", "impulse-response-reverb"} {
		kind := Find(name)
		for at, parameter := range kind.Parameters {
			if parameter.Choices != nil {
				continue
			}
			block, knobs := load(t, name, file), kind.Defaults()
			usual, samples := knobs[at], make([]float32, Frames)
			var last, most, loud float64
			for n := range Rate / Frames {
				knobs[at] = usual
				if n/150%2 == 1 {
					knobs[at] = parameter.Min + 0.7*(parameter.Max-parameter.Min)
				}
				for i := range samples {
					samples[i] = 0.5 * float32(math.Sin(2*math.Pi*110*float64(n*Frames+i)/Rate))
				}
				block.Process(samples, knobs, &Context{Tempo: 120})
				ready(block)
				for _, v := range samples {
					if n > 100 {
						most = max(most, math.Abs(float64(v)-last))
						loud = max(loud, math.Abs(float64(v)))
					}
					last = float64(v)
				}
			}
			if most > 0.02*loud { // the sine itself steps by 0.0144 of it
				t.Errorf("%s: %s makes steps of %.4f of the sound", name, parameter.Name, most/loud)
			}
		}
	}
}

// Ten seconds in stereo at 96 kHz play to the end, at once, and alike in
// blocks of any size.
func TestLongImpulse(t *testing.T) {
	left, right := roomResponse(96000, 10, 1), roomResponse(96000, 10, 2)
	file := interleave(left, right, 96000)
	start := time.Now()
	kind := Find("impulse-response-reverb")
	var want []float32
	for _, frames := range []int{32, 16, 64, 5} {
		block := load(t, "impulse-response-reverb", file)
		if want == nil {
			t.Logf("%d MB load in %v", len(file)>>20, time.Since(start))
		}
		knobs, samples := kind.Defaults(), make([]float32, 11*Rate)
		knobs[kind.index("mix")], knobs[kind.index("high")] = 100, 16000
		samples[0] = 1
		output := slices.Clone(samples)
		for n := 0; n < len(samples); n += frames {
			end := min(n+frames, len(samples))
			block.(Stereo).ProcessStereo(samples[n:end], output[n:end], knobs, &Context{Tempo: 120})
		}
		if peak(samples[:16]) < 0.01*peak(samples) {
			t.Error("it comes late")
		}
		if rootMeanSquare(samples[8*Rate:9*Rate]) == 0 {
			t.Error("it is cut short")
		}
		if want == nil {
			want = samples
		}
		for i := range samples {
			if d := math.Abs(float64(samples[i] - want[i])); d > 1e-5 {
				t.Fatalf("in blocks of %d, frame %d is %g off", frames, i, d)
			}
		}
	}
}

// A new block plays its file as it is, lows and highs too, and up to a mix of half
// the guitar stays as loud as it was.
func TestImpulseWhole(t *testing.T) {
	response := make([]float64, 4800)
	response[1000] = 0.5
	file := encode(response, 48000, 3, 32, 1, false)
	for name, mixes := range map[string][]float32{"impulse-response": {100}, "impulse-response-reverb": {0, 25, 50, 75, 100}} {
		for _, mix := range mixes {
			kind := Find(name)
			block, knobs, sound := load(t, name, file), kind.Defaults(), make([]float32, 4*Rate/10)
			knobs[kind.index("mix")] = mix
			if name == "impulse-response-reverb" {
				knobs[kind.index("pre-delay")] = 100
			}
			sound[0] = 1
			for at := 0; at+Frames <= len(sound); at += Frames {
				block.Process(sound[at:at+Frames], knobs, &Context{Tempo: 120})
			}
			wet, dry := min(mix/50, 1), min(2-mix/50, 1)
			for i, v := range sound {
				want := float32(0)
				switch {
				case name == "impulse-response" && i == 4, name != "impulse-response" && i == Rate/10+4:
					want = wet
				case name != "impulse-response" && i == 0:
					want = dry
				}
				if d := v - want; d > 1e-3 || d < -1e-3 {
					t.Fatalf("%s at a mix of %v: frame %d is %v, not %v", name, mix, i, v, want)
				}
			}
		}
	}
}

// Silence stays silent, and what rings on ends.
func TestImpulseQuiet(t *testing.T) {
	for _, name := range []string{"impulse-response", "impulse-response-reverb"} {
		kind, block := Find(name), load(t, name, encode(roomResponse(48000, 0.5, 1), 48000, 3, 32, 1, false))
		out := play(block, kind, append(guitar(1, 110), make([]float32, 3*Rate)...), nil)
		if p := peak(out[3*Rate:]); p > 1e-6 {
			t.Errorf("%s: silence comes out at %.0f dB", name, 20*math.Log10(p))
		}
		if out := play(kind.New(), kind, guitar(1, 110), nil); !slices.Equal(out, guitar(1, 110)[:len(out)]) {
			t.Errorf("%s: without a file it changes the sound", name)
		}
	}
}

// BenchmarkImpulse measures blocks of both sides, and the memory of a block.
func BenchmarkImpulse(b *testing.B) {
	for _, seconds := range []float64{0.04, 0.3, 1, 3, 10} {
		file := interleave(roomResponse(48000, seconds, 1), roomResponse(48000, seconds, 2), 48000)
		for _, kind := range []string{"impulse-response", "impulse-response-reverb"} {
			for _, frames := range []int{16, 32, 64} {
				b.Run(fmt.Sprintf("%s/%gs/%d", kind, seconds, frames), func(b *testing.B) {
					var before, after runtime.MemStats
					runtime.GC()
					runtime.ReadMemStats(&before)
					block := load(b, kind, file).(Stereo)
					runtime.GC()
					runtime.ReadMemStats(&after)
					knobs := Find(kind).Defaults()
					in := guitar(1, 110)
					left, right := make([]float32, frames), make([]float32, frames)
					best, count := time.Hour, 32768/frames // a whole round of the partitions
					for b.Loop() {
						start := time.Now()
						for i := range count {
							copy(left, in[i*frames%(len(in)-frames):])
							copy(right, left)
							block.ProcessStereo(left, right, knobs, &Context{})
						}
						best = min(best, time.Since(start))
					}
					b.ReportMetric(100*best.Seconds()*Rate/32768, "%block")
					b.ReportMetric(float64(after.HeapAlloc-before.HeapAlloc)/(1<<20), "MB")
				})
			}
		}
	}
}
