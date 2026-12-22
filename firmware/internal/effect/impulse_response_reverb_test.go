package effect

import (
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
	"time"
)

func load(t testing.TB, kind string, file []byte) Block {
	t.Helper()
	b := Find(kind).New()
	if err := b.(Loader).Load("test.wav", file); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestImpulseKnobs(t *testing.T) {
	l, r := roomIR(48000, 1.5, 1), roomIR(48000, 1.5, 2)
	stereo := interleave(l, r, 48000)
	small := encode(cabinetIR(48000, 5000, 0.1), 48000, 3, 32, 1, false)
	t.Run("impulse-response", func(t *testing.T) {
		// its phases differ only with the dry sound beside them
		knobs(t, Find("impulse-response"), func(knob string) Block { return load(t, "impulse-response", small) }, map[string]map[string]float32{
			"polarity": {"mix": 50}, "phase": {"mix": 50}, "delay": {"mix": 65},
		})
	})
	t.Run("impulse-response-reverb", func(t *testing.T) {
		wet := map[string]float32{"mix": 100}
		knobs(t, Find("impulse-response-reverb"), func(string) Block { return load(t, "impulse-response-reverb", stereo) }, map[string]map[string]float32{
			"width": wet, "duck": wet, "attack": wet, "low": wet, "high": wet, "pre-delay": wet,
		})
	})
}

// A stereo file makes the chain stereo, and a mono one does not.
func TestImpulseSides(t *testing.T) {
	l, r := cabinetIR(48000, 5000, 0.1), cabinetIR(48000, 3000, 0.1)
	for _, stereo := range []bool{false, true} {
		file := encode(l, 48000, 3, 32, 1, false)
		if stereo {
			file = interleave(l, r, 48000)
		}
		k := Find("impulse-response")
		c := &Chain{Slots: []*Slot{NewSlot(1, k, load(t, "impulse-response", file), true, nil), NewSlot(2, gainKind, gain{}, true, []float32{1})}}
		if twins := c.Twins(); (len(twins) == 1) != stereo {
			t.Errorf("stereo %v: %d twins", stereo, len(twins))
		}
		if got := c.Process(make([]float32, Frames), make([]float32, Frames), &Context{}); got != stereo {
			t.Errorf("stereo %v makes stereo %v", stereo, got)
		}
	}
}

// Knobs that turn all the time, those of the shape too, must not click: a low
// sine stays as smooth as it was. Nor may they allocate.
func TestImpulseTurns(t *testing.T) {
	l, r := roomIR(48000, 0.5, 1), roomIR(48000, 0.5, 2)
	for _, kind := range []string{"impulse-response", "impulse-response-reverb"} {
		k, b := Find(kind), load(t, kind, interleave(l, r, 48000))
		p, rnd := k.Defaults(), rand.New(rand.NewPCG(3, 4))
		var last, most, loud float64
		x, y := make([]float32, Frames), make([]float32, Frames)
		ctx := &Context{Tempo: 120}
		for n := range 6 * Rate / Frames {
			if n > Rate/Frames && n%20 == 0 {
				i := rnd.IntN(len(p))
				if param := k.Params[i]; param.Choices == nil || param.Name == "phase" || param.Name == "direction" {
					p[i] = param.Min + rnd.Float32()*(param.Max-param.Min)
				}
			}
			for i := range x {
				x[i] = 0.5 * float32(math.Sin(2*math.Pi*110*float64(n*Frames+i)/Rate))
				y[i] = x[i]
			}
			b.(Stereo).ProcessStereo(x, y, p, ctx)
			for _, v := range x {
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
		t.Logf("%s: up to %.2f, steps up to %.4f of it", kind, loud, most/loud)
		if loud > 8 || most > 0.04*loud {
			t.Errorf("%s: up to %.2f, steps up to %.4f of it", kind, loud, most/loud)
		}
		if n := testing.AllocsPerRun(100, func() { b.(Stereo).ProcessStereo(x, y, p, ctx) }); n != 0 {
			t.Errorf("%s: Process allocates %v times", kind, n)
		}
	}
}

// Ten seconds in stereo at 96 kHz play to the end, at once, and alike in
// blocks of any size.
func TestLongImpulse(t *testing.T) {
	l, r := roomIR(96000, 10, 1), roomIR(96000, 10, 2)
	file := interleave(l, r, 96000)
	start := time.Now()
	k := Find("impulse-response-reverb")
	var want []float32
	for _, frames := range []int{32, 16, 64, 5} {
		b := load(t, "impulse-response-reverb", file)
		if want == nil {
			t.Logf("%d MB load in %v", len(file)>>20, time.Since(start))
		}
		p, x := k.Defaults(), make([]float32, 11*Rate)
		p[k.index("mix")], p[k.index("high")] = 100, 16000
		x[0] = 1
		y := slices.Clone(x)
		for n := 0; n < len(x); n += frames {
			end := min(n+frames, len(x))
			b.(Stereo).ProcessStereo(x[n:end], y[n:end], p, &Context{Tempo: 120})
		}
		if peak(x[:16]) < 0.01*peak(x) {
			t.Error("it comes late")
		}
		if rootMeanSquare(x[8*Rate:9*Rate]) == 0 {
			t.Error("it is cut short")
		}
		if want == nil {
			want = x
		}
		for i := range x {
			if d := math.Abs(float64(x[i] - want[i])); d > 1e-5 {
				t.Fatalf("in blocks of %d, frame %d is %g off", frames, i, d)
			}
		}
	}
}

// Silence stays silent, and what rings on ends.
func TestImpulseQuiet(t *testing.T) {
	for _, kind := range []string{"impulse-response", "impulse-response-reverb"} {
		k, b := Find(kind), load(t, kind, encode(roomIR(48000, 0.5, 1), 48000, 3, 32, 1, false))
		out := play(b, k, append(guitar(1, 110), make([]float32, 3*Rate)...), nil)
		if p := peak(out[3*Rate:]); p > 1e-6 {
			t.Errorf("%s: silence comes out at %.0f dB", kind, 20*math.Log10(p))
		}
		if out := play(k.New(), k, guitar(1, 110), nil); !slices.Equal(out, guitar(1, 110)[:len(out)]) {
			t.Errorf("%s: without a file it changes the sound", kind)
		}
	}
}

// BenchmarkImpulse measures blocks of both sides, and the memory of a block.
func BenchmarkImpulse(b *testing.B) {
	for _, seconds := range []float64{0.04, 0.3, 1, 3, 10} {
		file := interleave(roomIR(48000, seconds, 1), roomIR(48000, seconds, 2), 48000)
		for _, kind := range []string{"impulse-response", "impulse-response-reverb"} {
			for _, frames := range []int{16, 32, 64} {
				b.Run(fmt.Sprintf("%s/%gs/%d", kind, seconds, frames), func(b *testing.B) {
					var before, after runtime.MemStats
					runtime.GC()
					runtime.ReadMemStats(&before)
					block := load(b, kind, file).(Stereo)
					runtime.GC()
					runtime.ReadMemStats(&after)
					p := Find(kind).Defaults()
					in := guitar(1, 110)
					l, r := make([]float32, frames), make([]float32, frames)
					best, count := time.Hour, 32768/frames // a whole round of the partitions
					for b.Loop() {
						start := time.Now()
						for i := range count {
							copy(l, in[i*frames%(len(in)-frames):])
							copy(r, l)
							block.ProcessStereo(l, r, p, &Context{})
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
