package signal

import (
	"math"
	"testing"
)

// gain returns the level in dB that a sine at a frequency comes out of a filter
// with, once it has settled.
func gain(frequency float64, filter func(float32) float32) float64 {
	var in, out float64
	for i := range 2 * Rate / 10 {
		x := float32(math.Sin(2 * math.Pi * frequency * float64(i) / Rate))
		y := filter(x)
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

func TestStateVariable(t *testing.T) {
	var filter StateVariable
	filter.Tune(1000, 1/math.Sqrt2)
	low := func(sample float32) float32 { l, _, _ := filter.Process(sample); return l }
	high := func(sample float32) float32 { _, _, h := filter.Process(sample); return h }
	near(t, "low at 1 kHz", gain(1000, low), -3, 0.1)
	near(t, "high at 1 kHz", gain(1000, high), -3, 0.1)
	near(t, "low at 100 Hz", gain(100, low), 0, 0.05)
	// moving its frequency at audio rate stays bounded
	var peak float32
	for i := range Rate {
		filter.Tune(1000+800*Sine(float32(i)*5/Rate), 10)
		l, _, _ := filter.Process(float32(math.Sin(float64(i) * 0.05)))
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
	delay := NewDelay(100)
	for i := range 300 {
		delay.Write(float32(i))
	}
	for _, n := range []float32{1, 2, 50, 99} {
		if v := delay.Read(n); v != 299-n { // 299 was the last
			t.Errorf("Read(%v) = %v", n, v)
		}
	}
	if v := delay.Read(10.5); math.Abs(float64(v)-288.5) > 1e-3 {
		t.Errorf("Read(10.5) = %v", v)
	}
}

func TestOversampling(t *testing.T) {
	// one runs a curve on a frame at twice the rate, or at four times it
	one := func(up func(values, samples []float32), down func(frames, quadrupled []float32), times int, curve func(float32) float32) func(float32) float32 {
		return func(sample float32) float32 {
			frame, values := []float32{sample}, make([]float32, times)
			up(values, frame)
			for i := range values {
				values[i] = curve(values[i])
			}
			down(frame, values)
			return frame[0]
		}
	}
	twice := func(curve func(float32) float32) func(float32) float32 {
		doubler := new(Twice)
		return one(doubler.Up, doubler.Down, 2, curve)
	}
	quad := func(curve func(float32) float32) func(float32) float32 {
		quadruple := new(Quad)
		return one(quadruple.Up, quadruple.Down, 4, curve)
	}
	same := func(value float32) float32 { return value }
	for _, frequency := range []float64{100, 1000, 10000, 18000} {
		near(t, "passes", gain(frequency, twice(same)), 0, 0.05)
		near(t, "passes at 4x", gain(frequency, quad(same)), 0, 0.05)
	}
	// a soft clipper driven by 5 kHz makes a 7th harmonic at 35 kHz, which
	// folds to 13 kHz without oversampling
	clip := func(value float32) float32 { return Tanh(4 * value) }
	plain := alias(clip, 0.5, 13000)
	if over := alias(twice(clip), 0.5, 13000); plain-over < 40 {
		t.Errorf("the alias at 13 kHz is %.1f dB plain and %.1f dB oversampled", plain, over)
	}
	// a hard clipper makes harmonics far above: the 19th, at 95 kHz, folds to
	// 1 kHz at four times the rate
	hard := func(value float32) float32 { return min(max(8*value, -1), 1) }
	if over := alias(quad(hard), 0.5, 1000); over > -50 {
		t.Errorf("the alias at 1 kHz of a hard clipper at 4x is %.1f dB", over)
	}
}

// alias returns the level in dB at a frequency of what a curve makes of a sine
// at 5 kHz.
func alias(curve func(float32) float32, amplitude, frequency float64) float64 {
	var real, imaginary float64
	for i := range Rate {
		y := float64(curve(float32(amplitude * math.Sin(2*math.Pi*5000*float64(i)/Rate))))
		real += y * math.Cos(2*math.Pi*frequency*float64(i)/Rate)
		imaginary += y * math.Sin(2*math.Pi*frequency*float64(i)/Rate)
	}
	return 20 * math.Log10(2*math.Hypot(real, imaginary)/Rate+1e-12)
}

func TestClippers(t *testing.T) {
	soft := SoftClip{Up: 1, Down: 0.5}
	var rectifier Rectifier
	// slowly, they follow their curves, half a frame late
	for i := range 2000 {
		input := 3 * math.Sin(float64(i)*0.001)
		middle := 3 * math.Sin((float64(i)-0.5)*0.001)
		if i == 0 {
			continue
		}
		near(t, "soft", float64(soft.Process(float32(input))), float64(soft.Curve(float32(middle))), 1e-4)
		near(t, "rectifier", float64(rectifier.Process(float32(input))), math.Abs(middle), 1e-4)
	}
}

func TestEnvelope(t *testing.T) {
	var envelope Envelope
	envelope.Times(0.001, 0.1)
	for range Rate / 100 {
		envelope.Next(0.5)
	}
	near(t, "after 10 ms", float64(envelope.Level), 0.5, 0.01)
	for range Rate / 10 {
		envelope.Next(0)
	}
	near(t, "100 ms later", float64(envelope.Level), 0.5*math.Exp(-1), 0.01)
}

// A block that glides and is put in is what one gets frame by frame.
func TestDelayGlide(t *testing.T) {
	one, other := NewDelay(60), NewDelay(60)
	var block [16]float32
	from := float32(20)
	for n := range 40 {
		to := 30 + 12*Sine(float32(n)/9)
		other.Glide(block[:], from, to)
		for i := range block {
			sample := Sine(float32(16*n+i) / 31)
			one.Write(sample)
			if want := one.Read(from + (to-from)*float32(i+1)/16); max(want-block[i], block[i]-want) > 1e-4 {
				t.Fatalf("frame %d of block %d is %v instead of %v", i, n, block[i], want)
			}
			block[i] = sample
		}
		other.Put(block[:])
		from = to
	}
}
