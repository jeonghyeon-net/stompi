package circuit

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func power(at, exponent, dark float64) func(float32) float32 {
	return func(light float32) float32 { return float32(at*math.Pow(float64(light), exponent) + dark) }
}

// Fitted to the curves of the data sheets of a quick and a slow cell with an LED, whose light is its current in mA/10.
var (
	quickCell = Photocell{Law: power(1.0/1577, 0.626, 1e-8), Middle: 1e-4, Rise: 0.0153, Fall: 0.00196, Bend: 0.816, Share: 0.266, SlowRise: 0.3556, SlowFall: 0.0046}
	slowCell  = Photocell{Law: power(1.0/157, 0.562, 1e-8), Middle: 1e-4, Rise: 0.05768, Fall: 0.10313, Bend: 0.645, Share: 0.127, SlowRise: 0.0058, SlowFall: 0.1179}
	// and to a measured one, one of four around a lamp ("Digital Grey Box Model
	// of the Uni-Vibe Effects Pedal", DAFx-19, figure 8)
	lampCell = Photocell{Law: power(1.8708e-5, 1.3198, 3.5118e-7), Middle: 1e-6, Rise: 0.03671, Fall: 0.03421, Bend: 1.0929, Share: 0.02479, SlowRise: 1.6628, SlowFall: 0.7435}
	// and to recordings of a levelling amplifier with a panel that glows; its conductance is in the resistor before it
	panelCell = Photocell{
		Law: func(light float32) float32 { return float32(897655 * math.Exp(-1/math.Sqrt(float64(light)))) }, Middle: 1,
		Rise: 1 / (37.04 * 0.214), Fall: 1 / 37.04, Bend: 0.527, Share: 0.155, SlowRise: 1 / 2.091, SlowFall: 1 / 1.718,
	}
)

// The exact resistances are the same equations in 64 steps a frame and 64 bits.
func TestCellIsExact(t *testing.T) {
	for _, one := range []struct {
		name  string
		cell  Photocell
		exact [10]float64
	}{
		{"quick", quickCell, [10]float64{61175, 20253, 5476, 2164.4, 2051.2, 5765, 23603, 1.3433e5, 4.1834e5, 9.5517e5}},
		{"slow", slowCell, [10]float64{2102, 876.5, 317.99, 160.4, 157.01, 174.88, 249.05, 527.43, 1037.3, 1903}},
	} {
		cell := NewCell(signal.Rate, one.cell)
		frame := 0
		for i, seconds := range [10]float64{0.001, 0.002, 0.005, 0.02, 0.0499, 0.051, 0.055, 0.07, 0.1, 0.149} {
			var got float64
			for ; frame < int(math.Round(seconds*signal.Rate)); frame++ {
				light := float32(1)
				if frame >= 0.05*signal.Rate {
					light = 0
				}
				got = 1 / float64(cell.Next(light))
			}
			if math.Abs(got/one.exact[i]-1) > 0.02 {
				t.Errorf("%s: %.0f ohm after %v s, exactly %.0f", one.name, got, seconds, one.exact[i])
			}
		}
	}
}

// A sweep is slow enough for a step every 16 frames.
func TestLampThrobsAsMeasured(t *testing.T) {
	for _, rate := range []float64{signal.Rate, signal.Rate / 16} {
		lamp, cell := NewLamp(float32(rate), 0.05744, 10), NewCell(float32(rate), lampCell)
		step := 0
		for i, exact := range []float64{59.491, 15.989, 13.562, 28.854, 126.21, 498.29, 949.45, 1240.6, 1415.4, 1191.4} {
			var got float64
			for ; step < int(math.Round((2.05+0.05*float64(i))*rate)); step++ {
				turn := 2 * math.Pi * 2 * float64(step+1) / rate
				volts := 0.772 * (1 + 0.6947*(math.Sin(turn)-0.0858*math.Cos(2*turn)))
				got = 1e-3 / float64(cell.Next(lamp.Next(float32(volts))))
			}
			if math.Abs(got/exact-1) > 0.025 {
				t.Errorf("%.1f thousand ohm at %.2f s, exactly %.1f, in steps of %v s", got, 2.05+0.05*float64(i), exact, 1/rate)
			}
		}
	}
}

// The light of a levelling amplifier is its own sound, a frame ago.
func TestCellLevelsItsOwnLight(t *testing.T) {
	cell := NewCell(signal.Rate, panelCell)
	frame, gain := 0, float32(1)
	exact := []float64{-7.457, -8.950, -9.721, -9.746, -9.833, -6.686, -3.416, -2.020, -1.444}
	for i, seconds := range []float64{0.101, 0.105, 0.12, 0.2, 0.49, 0.52, 0.6, 0.8, 0.99} {
		for ; frame < int(math.Round(seconds*signal.Rate)); frame++ {
			now := float64(frame+1) / signal.Rate
			size := 0.05
			if now > 0.1 && now < 0.5 {
				size = 0.5
			}
			gain = 1 / (1 + cell.Next(0.05*gain*float32(math.Abs(size*math.Sin(2*math.Pi*440*now)))))
		}
		if got := 20 * math.Log10(float64(gain)); math.Abs(got-exact[i]) > 0.12 {
			t.Errorf("%.3f dB at %v s, exactly %.3f", got, seconds, exact[i])
		}
	}
}

func TestDivideSolvesItsEquation(t *testing.T) {
	for _, bend := range []float64{1, 1.13, 1.26, 1.5} {
		for load := 1e-3; load < 1e4; load *= 3 {
			for volts := 1e-5; volts < 100; volts *= 2 {
				left := float64(Divide(float32(-volts), float32(load), float32(bend)))
				if sum := -left + load*math.Pow(-left, bend); math.Abs(sum/volts-1) > 1e-4 {
					t.Fatalf("%v V behind %v with a bend of %v: %v, which adds up to %v", volts, load, bend, left, sum)
				}
			}
		}
	}
}

func TestCellTakesAnything(t *testing.T) {
	cell, lamp := NewCell(signal.Rate, quickCell), NewLamp(signal.Rate, 0.05, 10)
	for _, wrong := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e30, -1, 1e-42} {
		light := lamp.Next(float32(wrong))
		for _, light := range []float32{light, float32(wrong)} {
			if got := cell.Next(light); !(got >= 0 && got < math.MaxFloat32) {
				t.Errorf("%v S in a light of %v", got, light)
			}
		}
	}
}

var sink float32

func BenchmarkCell(b *testing.B) {
	cell, lamp := NewCell(signal.Rate, lampCell), NewLamp(signal.Rate, 0.05744, 10)
	b.Run("cell", func(b *testing.B) {
		for b.Loop() {
			for i := range 480 {
				sink = cell.Next(float32(i) / 480)
			}
		}
	})
	b.Run("lamp", func(b *testing.B) {
		for b.Loop() {
			for i := range 480 {
				sink = lamp.Next(float32(i) / 480)
			}
		}
	})
	b.Run("divider", func(b *testing.B) {
		for b.Loop() {
			for i := range 480 {
				sink = Divide(float32(i)/480, 2, 1.16)
			}
		}
	})
}
