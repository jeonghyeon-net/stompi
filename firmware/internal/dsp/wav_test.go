package dsp

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestResample(t *testing.T) {
	for _, from := range []int{22050, 44100, 47123, 88200, 96000, 192000} {
		for _, hz := range []float64{100, 1000, 9000} {
			x := make([]float32, from/10)
			for i := range x {
				x[i] = float32(math.Sin(2 * math.Pi * hz * float64(i) / float64(from)))
			}
			y := Resample(x, float64(from)/Rate)
			var worst float64
			for n := 200; n < len(y)-200; n++ { // away from the ends
				worst = max(worst, math.Abs(float64(y[n])-math.Sin(2*math.Pi*hz*float64(n)/Rate)))
			}
			if worst > 1e-4 {
				t.Errorf("%d Hz from %d: off by %.1e", int(hz), from, worst)
			}
		}
	}
}

// floatWAV makes a WAV file of 32-bit floating point, mono.
func floatWAV(x []float64, rate int) []byte {
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x03\x00\x01\x00")
	b = binary.LittleEndian.AppendUint32(b, uint32(rate))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate*4))
	b = append(b, 4, 0, 32, 0)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(4*len(x)))
	for _, v := range x {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
	}
	return b
}

func TestReadImpulse(t *testing.T) {
	x := make([]float64, 60000)
	for i := 500; i < 52000; i++ {
		x[i] = math.Exp(-float64(i-500)/4000) * math.Cos(float64(i))
	}
	x[490] = 1e-4 // below -60 dB: silence
	all, err := ReadImpulse(floatWAV(x, Rate))
	if err != nil {
		t.Fatal(err)
	}
	h := all[0]
	if h[0] != 0 || h[3] != 0 || h[4] == 0 {
		t.Errorf("starts with %v: want 4 silent frames before it", h[:6])
	}
	if seconds := float64(len(h)) / Rate; seconds < 0.8 || seconds > 0.9 { // e^-10.4 is -90 dB
		t.Errorf("%.2f s are left", seconds)
	}
}

func TestMinimumPhase(t *testing.T) {
	// a zero outside of the circle goes to its mirror inside
	h := make([]float32, 3000)
	h[700], h[701], h[702] = 0.5, 1, 0.1
	m := MinimumPhase(h)
	var early, all float64
	for i, v := range m {
		all += float64(v * v)
		if i < 3 {
			early += float64(v * v)
		}
	}
	if math.Abs(all-1.26) > 1e-3 || early < 0.99*all {
		t.Errorf("energy %.4f, %.4f of it at the start", all, early)
	}
}

func BenchmarkReadImpulse(b *testing.B) {
	x := make([]float64, 960000)
	for i := range x {
		x[i] = math.Cos(float64(i)) * math.Exp(-float64(i)/2e5)
	}
	file := floatWAV(x, 96000)
	for b.Loop() {
		if _, err := ReadImpulse(file); err != nil {
			b.Fatal(err)
		}
	}
}
