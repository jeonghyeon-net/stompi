package dsp

import (
	"math"
	"testing"
)

// gain returns the level in dB that a sine at hz comes out of f with, once it
// has settled.
func gain(hz float64, f func(float32) float32) float64 {
	var in, out float64
	for i := range 2 * Rate / 10 {
		x := float32(math.Sin(2 * math.Pi * hz * float64(i) / Rate))
		y := f(x)
		if i >= Rate/10 {
			in += float64(x) * float64(x)
			out += float64(y) * float64(y)
		}
	}
	return 10 * math.Log10(out/in)
}

func near(t *testing.T, what string, got, want, within float64) {
	t.Helper()
	if math.Abs(got-want) > within {
		t.Errorf("%s: %.3f, want %.3f", what, got, want)
	}
}

func TestSVF(t *testing.T) {
	var f SVF
	f.Tune(1000, 1/math.Sqrt2)
	low := func(x float32) float32 { l, _, _ := f.Process(x); return l }
	high := func(x float32) float32 { _, _, h := f.Process(x); return h }
	near(t, "low at 1 kHz", gain(1000, low), -3, 0.1)
	near(t, "high at 1 kHz", gain(1000, high), -3, 0.1)
	near(t, "low at 100 Hz", gain(100, low), 0, 0.05)
	// moving its frequency at audio rate stays bounded
	var peak float32
	for i := range Rate {
		f.Tune(1000+800*Sine(float32(i)*5/Rate), 10)
		l, _, _ := f.Process(float32(math.Sin(float64(i) * 0.05)))
		peak = max(peak, l, -l)
	}
	if peak > 20 {
		t.Errorf("the swept filter reached %v", peak)
	}
}

func TestTan(t *testing.T) {
	for x := float32(0); x < 1.539; x += 0.001 {
		if d := math.Abs(float64(Tan(x))/math.Tan(float64(x)) - 1); d > 1e-3 {
			t.Fatalf("Tan(%v) is off by %.4f%%", x, 100*d)
		}
	}
}

func TestSine(t *testing.T) {
	for p := float32(-1); p < 2; p += 0.0001 {
		if d := math.Abs(float64(Sine(p)) - math.Sin(2*math.Pi*float64(p))); d > 1.1e-3 {
			t.Fatalf("Sine(%v) is off by %v", p, d)
		}
	}
}

func TestDelay(t *testing.T) {
	d := NewDelay(100)
	for i := range 300 {
		d.Write(float32(i))
	}
	for _, n := range []float32{1, 2, 50, 99} {
		if v := d.Read(n); v != 299-n { // 299 was the last
			t.Errorf("Read(%v) = %v", n, v)
		}
	}
	if v := d.Read(10.5); math.Abs(float64(v)-288.5) > 1e-3 {
		t.Errorf("Read(10.5) = %v", v)
	}
}

func TestOversampling(t *testing.T) {
	// one runs a curve on a frame at twice the rate, or at four times it
	one := func(up func(v, x []float32), down func(x, v []float32), times int, curve func(float32) float32) func(float32) float32 {
		return func(x float32) float32 {
			frame, v := []float32{x}, make([]float32, times)
			up(v, frame)
			for i := range v {
				v[i] = curve(v[i])
			}
			down(frame, v)
			return frame[0]
		}
	}
	twice := func(curve func(float32) float32) func(float32) float32 {
		t := new(Twice)
		return one(t.Up, t.Down, 2, curve)
	}
	quad := func(curve func(float32) float32) func(float32) float32 {
		q := new(Quad)
		return one(q.Up, q.Down, 4, curve)
	}
	same := func(v float32) float32 { return v }
	for _, hz := range []float64{100, 1000, 10000, 18000} {
		near(t, "passes", gain(hz, twice(same)), 0, 0.05)
		near(t, "passes at 4x", gain(hz, quad(same)), 0, 0.05)
	}
	// a soft clipper driven by 5 kHz makes a 7th harmonic at 35 kHz, which
	// folds to 13 kHz without oversampling
	clip := func(v float32) float32 { return Tanh(4 * v) }
	plain := alias(clip, 0.5, 13000)
	if over := alias(twice(clip), 0.5, 13000); plain-over < 40 {
		t.Errorf("the alias at 13 kHz is %.1f dB plain and %.1f dB oversampled", plain, over)
	}
	// a hard clipper makes harmonics far above: the 19th, at 95 kHz, folds to
	// 1 kHz at four times the rate
	hard := func(v float32) float32 { return min(max(8*v, -1), 1) }
	if over := alias(quad(hard), 0.5, 1000); over > -50 {
		t.Errorf("the alias at 1 kHz of a hard clipper at 4x is %.1f dB", over)
	}
}

// alias returns the level in dB at hz of what f makes of a sine at 5 kHz.
func alias(f func(float32) float32, amplitude, hz float64) float64 {
	var re, im float64
	for i := range Rate {
		y := float64(f(float32(amplitude * math.Sin(2*math.Pi*5000*float64(i)/Rate))))
		re += y * math.Cos(2*math.Pi*hz*float64(i)/Rate)
		im += y * math.Sin(2*math.Pi*hz*float64(i)/Rate)
	}
	return 20 * math.Log10(2*math.Hypot(re, im)/Rate+1e-12)
}

func TestClippers(t *testing.T) {
	var soft SoftClip
	soft.Knees(1, 0.5)
	var rectifier Rectifier
	// slowly, they follow their curves, half a frame late
	for i := range 2000 {
		x := 3 * math.Sin(float64(i)*0.001)
		mid := 3 * math.Sin((float64(i)-0.5)*0.001)
		if i == 0 {
			continue
		}
		near(t, "soft", float64(soft.Process(float32(x))), float64(soft.Curve(float32(mid))), 1e-4)
		near(t, "rectifier", float64(rectifier.Process(float32(x))), math.Abs(mid), 1e-4)
	}
}

func TestEnvelope(t *testing.T) {
	var e Envelope
	e.Times(0.001, 0.1)
	for range Rate / 100 {
		e.Next(0.5)
	}
	near(t, "after 10 ms", float64(e.Level), 0.5, 0.01)
	for range Rate / 10 {
		e.Next(0)
	}
	near(t, "100 ms later", float64(e.Level), 0.5*math.Exp(-1), 0.01)
}
