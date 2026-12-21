package dsp

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestResample(t *testing.T) {
	for _, from := range []int{44100, 88200, 96000, 192000} {
		for _, hz := range []float64{100, 1000, 15000} {
			x := make([]float64, from/10)
			for i := range x {
				x[i] = math.Sin(2 * math.Pi * hz * float64(i) / float64(from))
			}
			y := Resample(x, from, Rate)
			var worst float64
			for n := 200; n < len(y)-200; n++ { // away from the ends
				worst = max(worst, math.Abs(y[n]-math.Sin(2*math.Pi*hz*float64(n)/Rate)))
			}
			if worst > 1e-3 {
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

func TestImpulse(t *testing.T) {
	x := make([]float64, 30000)
	for i := 500; i < len(x); i++ {
		x[i] = math.Exp(-float64(i-500)/4000) * math.Cos(float64(i))
	}
	x[490] = 1e-4 // below -60 dB: silence
	h, err := Impulse(floatWAV(x, Rate), 16384)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 16384 {
		t.Errorf("%d taps", len(h))
	}
	if h[0] != 0 || h[3] != 0 || h[4] == 0 {
		t.Errorf("starts with %v: want 4 silent frames before it", h[:6])
	}
	if last := math.Abs(float64(h[len(h)-1]) / float64(h[len(h)-Rate/100])); last > 0.01 {
		t.Errorf("not faded out where it is cut: %v", last)
	}
}
