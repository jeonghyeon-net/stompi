package signal

import (
	"math"
	"testing"
)

// shaped runs a sine through a shaper between a Quad's ways, a second long,
// and returns the level in dB at each whole kHz but the first.
func shaped(hz, amplitude float64, f func([]float32)) []float64 {
	var q Quad
	x, v := make([]float32, Rate), make([]float32, 256)
	for i := range x {
		x[i] = float32(amplitude * math.Sin(2*math.Pi*hz*float64(i)/Rate))
	}
	for i := 0; i < Rate; i += 64 {
		q.Up(v, x[i:i+64])
		f(v)
		q.Down(x[i:i+64], v)
	}
	levels := make([]float64, 20)
	for k := 1; k < 20; k++ {
		var re, im float64
		for i, y := range x[Rate/2:] {
			re += float64(y) * math.Cos(2*math.Pi*1000*float64(k*i)/Rate)
			im += float64(y) * math.Sin(2*math.Pi*1000*float64(k*i)/Rate)
		}
		levels[k] = 20 * math.Log10(4*math.Hypot(re, im)/Rate+1e-12)
	}
	return levels
}

func TestQuad(t *testing.T) {
	for _, k := range []int{1, 5, 10, 18} {
		near(t, "passes", shaped(float64(1000*k), 1, func([]float32) {})[k], 0, 0.05)
	}
}

// Whatever a shaper makes of a loud 5 kHz between its harmonics folded back.
func TestShapers(t *testing.T) {
	var bend Bend
	var half Half
	var clip Clip
	rectify := Rectify{amount: Smooth{1}}
	var fold Fold
	for _, c := range []struct {
		name      string
		amplitude float64
		f         func([]float32)
	}{
		{"bend", 50, bend.Process}, {"half", 50, half.Process}, {"clip", 50, clip.Process}, {"fold", 10, fold.Process},
		{"rectify", 1, func(v []float32) { rectify.Process(v, 1) }},
	} {
		levels := shaped(5000, c.amplitude, c.f)
		top, worst := max(levels[5], levels[10], levels[15]), -200.0
		for k, l := range levels[1:] {
			if (k+1)%5 != 0 {
				worst = max(worst, l)
			}
		}
		t.Logf("%s: %.1f dB under the note", c.name, top-worst)
		if top-worst < 65 {
			t.Errorf("%s: an alias is only %.1f dB under the note", c.name, top-worst)
		}
	}
	// slowly, they follow their curves, a frame of theirs late
	x := make([]float32, 8000)
	for i := range x {
		x[i] = float32(3 * math.Sin(float64(i)*0.001))
	}
	follow := func(name string, f func([]float32), curve func(float64) float64) {
		v := append([]float32(nil), x...)
		f(v)
		for i := 10; i < len(v); i += 7 {
			near(t, name, float64(v[i]), curve(3*math.Sin((float64(i)-0.5)*0.001)), 2e-3)
		}
	}
	follow("bend", new(Bend).Process, func(x float64) float64 { return x / math.Sqrt(1+x*x) })
	follow("half", new(Half).Process, func(x float64) float64 { return max(x, 0) / math.Sqrt(1+x*x) })
	follow("clip", new(Clip).Process, func(x float64) float64 { return max(min(x, 1), -1) })
	follow("fold", new(Fold).Process, math.Sin)
	follow("rectify", func(v []float32) { (&Rectify{amount: Smooth{1}}).Process(v, 1) }, math.Abs)
}

// The kernels do what their curves say, in steps of any size.
func TestShapersAsPlain(t *testing.T) {
	x := hiss(4000)
	for i := range x {
		switch size := float32(int(4) << (i / 1000)); {
		case i%400 > 300:
			x[i] = x[i-1] // still
		default:
			x[i] *= size
		}
	}
	bent := func(from, to float32) float32 { return (from + to) / (Root(from) + Root(to)) }
	clipped := func(from, to float32) float32 {
		return 0.5*(from+to) - above(from-1, to-1) + above(-1-from, -1-to)
	}
	for name, shaper := range map[string]struct {
		process func([]float32)
		mean    func(from, to float32) float32
	}{"bend": {new(Bend).Process, bent}, "clip": {new(Clip).Process, clipped}} {
		got := append([]float32(nil), x...)
		for i := 0; i < len(got); i += 80 {
			shaper.process(got[i : i+80])
		}
		var plain halfway
		if name == "bend" {
			got = got[2:] // it has no root of its first frame yet
		}
		for i, v := range got {
			to := x[i+len(x)-len(got)]
			if i == 0 && name == "bend" {
				plain.x = x[1]
				plain.last = bent(0.5*(x[0]+x[1]), x[1])
			}
			middle := 0.5 * (plain.x + to)
			want := plain.join(shaper.mean(plain.x, middle), shaper.mean(middle, to))
			if plain.x = to; !same(v, want) {
				t.Fatalf("%s: frame %d is %v, not %v", name, i, v, want)
			}
		}
	}
}

func BenchmarkShapers(b *testing.B) {
	var q Quad
	var bend Bend
	var clip Clip
	var fold Fold
	x, v := make([]float32, 64), make([]float32, 256)
	for i := range x {
		x[i] = float32(3 * math.Sin(float64(i)/10))
	}
	for name, f := range map[string]func(){"quad": func() { q.Up(v, x); q.Down(x, v) }, "bend": func() { q.Up(v, x); bend.Process(v) },
		"clip": func() { q.Up(v, x); clip.Process(v) }, "fold": func() { q.Up(v, x); fold.Process(v) }, "up": func() { q.Up(v, x) }} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				f()
			}
		})
	}
}
