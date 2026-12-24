package effect

import (
	"math"
	"math/cmplx"
	"slices"
	"testing"
	"time"
)

// The levels of the repeats in dB against what is played, and of their third harmonic, were
// worked out from the circuit bucket by bucket at 16 times the rate.
func TestAnalogIsItsCircuit(t *testing.T) {
	kind := Find("analog")
	for _, row := range []struct{ time, feedback, drive, hertz, played, level, third float64 }{
		{340, 0, 0, 82, 0.05, 2.35, -42.5},
		{340, 0, 0, 400, 0.05, 2.21, -68.6},
		{340, 0, 0, 2400, 0.05, 1.20, -63.5},
		{340, 0, 0, 4000, 0.05, -20.26, -68.2},
		{33, 0, 0, 2400, 0.05, 6.03, -63.7},
		{33, 0, 0, 4000, 0.05, -9.59, -68.6},
		{1500, 0, 0, 400, 0.05, 1.95, -62.0},
		{340, 82, 0, 400, 0.05, 9.67, -77.7},
		{340, 0, 0, 400, 0.5, 2.30, -55.0},
		{340, 0, 20, 220, 0.5, 16.75, -15.1},
		{340, 0, -13, 400, 0.5, -10.70, -73.3},
	} {
		frames := 2 * Rate
		if row.time > 1000 {
			frames = 3 * Rate
		}
		out := playWith(kind, kind.New(), sine(row.hertz, row.played, frames), 120, map[string]float32{
			"time": float32(row.time), "feedback": float32(row.feedback), "mix": 100, "drive": float32(row.drive), "depth": 0})[frames-Rate/2:]
		line := func(hertz float64) float64 {
			sum := complex128(0)
			for i, v := range out {
				sum += cmplx.Rect(float64(v), -2*math.Pi*hertz*float64(i)/Rate)
			}
			return 2 * cmplx.Abs(sum) / float64(len(out))
		}
		first := line(row.hertz)
		if level := 20 * math.Log10(first/row.played); math.Abs(level-row.level) > 0.5 {
			t.Errorf("%+v: %.2f dB", row, level)
		}
		if third := 20 * math.Log10(line(3*row.hertz)/first); row.third > -60 && math.Abs(third-row.third) > 1.5 {
			t.Errorf("%+v: the third harmonic is at %.1f dB", row, third)
		}
	}
}

// Without a sound it makes none, though its loop is loudest for the quietest.
func TestAnalogIsSilent(t *testing.T) {
	kind := Find("analog")
	in := make([]float32, 4*Rate)
	in[0] = 1e-4
	if p := peak(playWith(kind, kind.New(), in, 120, map[string]float32{"feedback": 120})[2*Rate:]); p > 1e-4 {
		t.Errorf("%.1f dB of a crackle", 20*math.Log10(p))
	}
}

// BenchmarkAnalog shows the mean and the slowest block of 16 in % of the time there is, while
// Time stands still and while it leaps from end to end.
func BenchmarkAnalog(b *testing.B) {
	kind := Find("analog")
	for name, leaps := range map[string]bool{"still": false, "leaping": true} {
		b.Run(name, func(b *testing.B) {
			const block = 16
			took := make([]time.Duration, 6*Rate/block)
			for range b.N {
				analog, knobs, context := kind.New(), kind.Defaults(), Context{Tempo: 120}
				samples := make([]float32, block)
				for n := range took {
					copy(samples, testSound[n*block%(len(testSound)-block):])
					if leaps {
						knobs[0] = []float32{340, 20, 2000, 33, 550}[n*block/(Rate/2)%5]
					}
					start := time.Now()
					analog.Process(samples, knobs, &context)
					if now := time.Since(start); took[n] == 0 || now < took[n] {
						took[n] = now
					}
				}
			}
			sum := time.Duration(0)
			for _, v := range took {
				sum += v
			}
			const whole = float64(time.Second) * block / Rate / 100
			b.ReportMetric(0, "ns/op")
			b.ReportMetric(float64(sum)/float64(len(took))/whole, "%mean")
			b.ReportMetric(float64(slices.Max(took))/whole, "%most")
		})
	}
}
