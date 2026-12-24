package signal

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// charge is the law of a rectifier in volts before a gain cell in decibels.
func charge(steep float64) func(float32) float32 {
	return func(level float32) float32 { return float32(steep * (math.Pow(10, float64(level)/20) - 1)) }
}

func straight(slope, from float32) func(float32) float32 {
	return func(level float32) float32 { return slope*level + from }
}

var dynamics = map[string]struct {
	Dynamics
	exact [11]float32
}{
	"two capacitors": {
		Dynamics{Threshold: -19, Law: charge(83), Most: 100, Attack: 0.0039, Release: 0.0416, Slow: 4.177, Share: 0.0652, Back: true},
		[11]float32{-9.83, -11.00, -11.11, -11.40, -11.33, -11.59, -10.74, -9.05, -5.66, -4.86, -4.52},
	},
	"transistor as a resistor": {
		Dynamics{
			Threshold: -30, Law: charge(0.25), Most: 1, Attack: 0.0001, Release: 1.1, Back: true,
			Gain: func(control float32) float32 { return -20 * float32(math.Log10(1+54*float64(control*control))) },
		},
		[11]float32{-16.54, -16.69, -16.68, -16.69, -16.69, -16.70, -16.62, -16.42, -15.36, -12.83, -9.42},
	},
	"high pass in the loop": {
		Dynamics{Key: Edge{100, 0, 1}, Threshold: -30, Law: charge(40), Most: 60, Attack: 0.002, Release: 0.08, Back: true},
		[11]float32{-15.32, -15.27, -21.21, -19.21, -19.11, -19.32, -17.95, -14.88, -5.47, -0.45, -0.01},
	},
	"mean square in the loop": {
		Dynamics{Power: true, Rise: 0.01, Fall: 0.01, Threshold: -30, Law: straight(3, 0), Most: 60, Back: true},
		[11]float32{-11.75, -14.24, -14.69, -16.13, -15.67, -16.05, -9.17, 0, 0, 0, 0},
	},
	"expander in decibels a second": {
		Dynamics{Power: true, Rise: 0.035, Fall: 0.035, Threshold: -20, Law: straight(-2, 0), Most: 60, Up: 22, Down: 500},
		[11]float32{-2.22, -2.17, -0.75, 0, 0, 0, 0, 0, -0.25, -4.65, -11.25},
	},
	"gate": {
		Dynamics{
			Threshold: -20, Law: func(level float32) float32 {
				if level > 0 {
					return 1
				}
				return 0
			}, Most: 1, Stay: 5.6, Hold: 0.02, Attack: 0.01, Release: 0.2,
			Gain: func(control float32) float32 { return -60 * (1 - control) * (1 - control) },
		},
		[11]float32{-50.59, -41.48, -23.04, -1.65, -0.14, -0.14, -0.14, -0.14, -7.86, -35.14, -53.88},
	},
	"half of a compander": {
		Dynamics{Rise: 0.01, Fall: 0.01, Law: straight(1, 60), Most: 120, Gain: straight(-1, 60), Back: true},
		[11]float32{12.21, 9.15, 7.23, 4.84, 4.98, 4.84, 9.18, 19.08, 21.98, 21.98, 21.98},
	},
}

// The exact numbers are the same circuits in 256 steps a frame, for a tone of
// 220 Hz at -40 dB that stands at -6 dB from 0.1 to 0.5 s.
func TestDetectorIsExact(t *testing.T) {
	key := make([]float32, 1.2*Rate)
	for i := range key {
		size := 0.01
		if i >= 0.1*Rate && i < 0.5*Rate {
			size = 0.5011872
		}
		key[i] = float32(size * math.Sin(2*math.Pi*220*float64(i)/Rate))
	}
	for name, one := range dynamics {
		gain := make([]float32, len(key))
		NewDetector(Rate, one.Dynamics).Process(gain, key)
		for i, seconds := range [11]float64{0.101, 0.102, 0.105, 0.12, 0.2, 0.49, 0.505, 0.52, 0.6, 0.8, 1.1} {
			if got := gain[int(math.Round(seconds*Rate))]; math.Abs(float64(got-one.exact[i])) > 0.08 {
				t.Errorf("%s: %.2f dB at %v s, exactly %.2f", name, got, seconds, one.exact[i])
			}
		}
	}
}

// A capacitor of 100 us behind a loop that hastens it: a step is caught within 20 us, and let go in seconds.
func TestDetectorCatchesWithinTwentyMicroseconds(t *testing.T) {
	const rate = 4 * Rate
	d := NewDetector(rate, Dynamics{Threshold: -20, Law: charge(20), Most: 100, Attack: 0.0001, Release: 3, Back: true})
	key, gain := make([]float32, 3*rate), make([]float32, 3*rate)
	for i := range 100 {
		key[i] = 1
	}
	d.Process(gain, key)
	// from v' = (20 (10^((20-v)/20) - 1) - v) / 100 us, by steps of 1 ns
	exact, frame := 0.0, 0
	for step := 1; step <= 520000; step++ {
		exact += 1e-9 / 0.0001 * (20*(math.Pow(10, (20-exact)/20)-1) - exact)
		if at := int(float64(step) * 1e-9 * rate); at > frame {
			if off := math.Abs(exact + float64(gain[frame])); off > 1.2 { // that is within 2 us
				t.Errorf("%.2f dB after %d frames, exactly %.2f", gain[frame], at, -exact)
			}
			frame = at
		}
	}
	if gain[3] > 0.632*gain[99] {
		t.Errorf("%v dB after 20 us of %v dB", gain[3], gain[99])
	}
	if left := gain[99+3*rate/2] / gain[99]; math.Abs(float64(left)-math.Exp(-0.5)) > 0.01 {
		t.Errorf("%v of the control is left after 1.5 s", left)
	}
}

func TestDetectorDoesNotKnowBlocks(t *testing.T) {
	key := make([]float32, 9600)
	for i := range key {
		key[i] = rand.Float32()*2 - 1
	}
	for name, one := range dynamics {
		whole, parts := make([]float32, len(key)), make([]float32, len(key))
		NewDetector(Rate, one.Dynamics).Process(whole, key)
		d := NewDetector(Rate, one.Dynamics)
		for from, size := 0, 1; from < len(key); from, size = from+size, size%37+1 {
			to := min(from+size, len(key))
			d.Process(parts[from:to], key[from:to])
		}
		for i := range whole {
			if whole[i] != parts[i] {
				t.Fatalf("%s: frame %d is %v in one block and %v in many", name, i, whole[i], parts[i])
			}
		}
	}
}

// Whatever comes, the gain that a detector gives must be the one that it hears.
func TestDetectorSettlesWithinTheFrame(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for name, one := range dynamics {
		if one.Rise > 0 || one.Hold > 0 || !one.Back || one.Key != (Edge{}) {
			continue
		}
		d, gain := NewDetector(Rate, one.Dynamics), []float32{0}
		one.fill()
		for frame := range 100000 {
			drained := d.first - d.first*d.release + d.second - d.second*d.slow
			sample := float32(math.Pow(10, random.Float64()*8-6))
			d.Process(gain, []float32{sample})
			wanted := min(max(one.Law(float32(20*math.Log10(float64(sample)))+gain[0]-one.Threshold), 0), one.Most)
			if wrong := drained + d.attack*max(wanted-drained, 0) - d.control; math.Abs(float64(wrong)) > 0.003*float64(one.Most) {
				t.Fatalf("%s: frame %d is off by %v of %v", name, frame, wrong, one.Most)
			}
		}
	}
}

// The frames that need no answer of the Law come out to the bit as if it had been asked.
func TestDetectorSkipsNothing(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	key := make([]float32, 4*Rate)
	for i := range key {
		size := math.Pow(10, 2*math.Sin(float64(i)/7000)-2)
		key[i] = float32(size * (math.Sin(2*math.Pi*196*float64(i)/Rate) + 0.3*random.NormFloat64()))
	}
	for name, one := range dynamics {
		for _, most := range []float32{one.Most, one.Most / 10} {
			one.Most = most
			quick, asked := NewDetector(Rate, one.Dynamics), NewDetector(Rate, one.Dynamics)
			skips := quick.calm[255] > 0
			asked.calm = [256]float32{}
			first, second := make([]float32, len(key)), make([]float32, len(key))
			quick.Process(first, key)
			asked.Process(second, key)
			if *quick != *asked && !skips || !slices.Equal(first, second) {
				t.Errorf("%s, at most %v: another result", name, most)
			}
			if skips != (one.Rise == 0 && one.Hold == 0 && one.Down == 0 && one.Key == (Edge{})) {
				t.Errorf("%s: skips is %v", name, skips)
			}
		}
	}
}

func (d *Dynamics) fill() {
	if d.Gain == nil {
		d.Gain = straight(-1, 0)
	}
}

func TestDetectorTakesAnything(t *testing.T) {
	wrong := []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)), 1e30, -1e30, 0, 1e-42}
	for name, one := range dynamics {
		d := NewDetector(Rate, one.Dynamics)
		gain := make([]float32, Rate/2)
		d.Process(gain[:len(wrong)], wrong)
		d.Process(gain, make([]float32, len(gain)))
		for i, decibels := range gain {
			if !(max(decibels, -decibels) <= 200) {
				t.Fatalf("%s: %v dB at frame %d", name, decibels, i)
			}
		}
	}
}

func BenchmarkDetector(b *testing.B) {
	key, gain := make([]float32, 4800), make([]float32, 4800)
	for i := range key {
		key[i] = 0.5 * float32(math.Sin(2*math.Pi*110*float64(i)/Rate)*math.Exp(-float64(i)/2400))
	}
	for name, one := range dynamics {
		d := NewDetector(Rate, one.Dynamics)
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				d.Process(gain, key)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(len(key)), "ns/frame")
		})
	}
}
