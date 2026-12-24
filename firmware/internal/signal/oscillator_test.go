package signal

import (
	"math"
	"math/cmplx"
	"testing"
)

const turnOfBins = 4096

// levels returns the decibels of each bin of a wave that repeats after turnOfBins frames.
func levels(next func() float32) (bins [turnOfBins / 2]float64) {
	wave := make([]float64, turnOfBins)
	for range turnOfBins {
		next()
	}
	for i := range wave {
		wave[i] = float64(next())
	}
	for bin := range bins {
		var sum complex128
		turn, step := complex(1, 0), cmplx.Rect(1, -2*math.Pi*float64(bin)/turnOfBins)
		for _, frame := range wave {
			sum += complex(frame, 0) * turn
			turn *= step
		}
		bins[bin] = 20 * math.Log10(cmplx.Abs(sum)*2/turnOfBins+1e-12)
	}
	return bins
}

func kilohertz(bin int) float64 { return float64(bin) * Rate / turnOfBins / 1000 }

// What comes back from above the limit may not be heard, up to 5 kHz.
func TestWaveHoldsNoFalseTones(t *testing.T) {
	flat := func(bin int, harmonic int) float64 { return 2 / math.Pi / float64(harmonic) }
	for name, one := range map[string]struct {
		corners []Corner
		exact   func(bin, harmonic int) float64
	}{
		"sawtooth": {Sawtooth(), flat},
		"pulse": {Pulse(0.3), func(_, harmonic int) float64 {
			return 4 / math.Pi / float64(harmonic) * math.Abs(math.Sin(math.Pi*0.3*float64(harmonic)))
		}},
		"triangle": {Slope(0.5), func(_, harmonic int) float64 {
			return 8 / (math.Pi * math.Pi) / float64(harmonic*harmonic) * float64(harmonic%2)
		}},
	} {
		for _, period := range []int{7, 37, 89, 213, 427} { // 82, 434, 1043, 2496 and 5004 Hz
			wave, out, hertz := Wave{Corners: one.corners}, []float32{0}, []float32{float32(period) * Rate / turnOfBins}
			all := levels(func() float32 { wave.Process(out, hertz); return out[0] })
			worst := math.Inf(-1)
			for bin := 1; kilohertz(bin) < 10; bin++ {
				if bin%period != 0 {
					worst = max(worst, all[bin]-all[period])
				}
			}
			if worst > -80 {
				t.Errorf("%s at %.0f Hz: a false tone of %.1f dB", name, hertz[0], worst)
			}
			for harmonic := 1; kilohertz(harmonic*period) < 17; harmonic++ {
				exact := one.exact(0, harmonic)
				if got := all[harmonic*period]; exact > 1e-3 && math.Abs(got-20*math.Log10(exact)) > 0.12 {
					t.Errorf("%s at %.0f Hz: harmonic %d has %.2f dB, exactly %.2f", name, hertz[0], harmonic, got, 20*math.Log10(exact))
				}
			}
		}
	}
}

// A wave that another restarts repeats exactly with the other, though all of its moments lie between frames.
func TestWaveRestartsBetweenFrames(t *testing.T) {
	const master = 89
	wave := Wave{Corners: Sawtooth()}
	frame := 0
	all := levels(func() float32 {
		from, to := float64(frame*master)/turnOfBins, float64((frame+1)*master)/turnOfBins
		frame = (frame + 1) % turnOfBins
		hertz := float32(master * 1.7 * Rate / turnOfBins)
		if at := math.Floor(to); at > from {
			return wave.Restart(float32((at-from)/(to-from)), 0, hertz)
		}
		out := []float32{0}
		wave.Process(out, []float32{hertz})
		return out[0]
	})
	worst := math.Inf(-1)
	for bin := 1; kilohertz(bin) < 10; bin++ {
		if bin%master != 0 {
			worst = max(worst, all[bin]-all[master])
		}
	}
	// harmonics of a sawtooth from 0 to 1.7 periods: the integral over the two pieces
	for harmonic := 1; harmonic < 15; harmonic++ {
		var sum complex128
		const parts = 170000
		for i := range parts {
			phase := (float64(i) + 0.5) / parts
			saw := 2*(phase*1.7-math.Floor(phase*1.7)) - 1
			sum += complex(saw, 0) * cmplx.Rect(2.0/parts, -2*math.Pi*phase*float64(harmonic))
		}
		if exact := 20 * math.Log10(cmplx.Abs(sum)); math.Abs(all[harmonic*master]-exact) > 0.12 {
			t.Errorf("harmonic %d has %.2f dB, exactly %.2f", harmonic, all[harmonic*master], exact)
		}
	}
	if worst > -80 {
		t.Errorf("a false tone of %.1f dB", worst)
	}
}

// A pulse whose width sweeps has tones close around its harmonics, and none between them.
func TestWaveKeepsCleanWhileItsWidthMoves(t *testing.T) {
	const period = 213
	wave := Wave{Corners: Pulse(0.5)}
	out, hertz := []float32{0}, []float32{period * float32(Rate) / turnOfBins}
	frame := 0
	all := levels(func() float32 {
		wave.Corners[1].At = 0.5 + 0.3*float32(math.Sin(2*math.Pi*float64(frame)/turnOfBins))
		frame++
		wave.Process(out, hertz)
		return out[0]
	})
	for bin := 1; kilohertz(bin) < 10; bin++ {
		if beside := bin % period; beside > 70 && beside < period-70 && all[bin]-all[period] > -80 {
			t.Errorf("a false tone of %.1f dB at %.2f kHz", all[bin]-all[period], kilohertz(bin))
		}
	}
}

// Another tempo changes how fast a sweep goes, never where it is.
func TestWaveGoesOnAtAnotherTempo(t *testing.T) {
	wave := Wave{Corners: Slope(0.5)}
	hertz, out := make([]float32, 4*Rate), make([]float32, 4*Rate)
	exact, phase := make([]float64, len(out)), 0.0
	for i := range hertz {
		hertz[i] = []float32{0.02, 7, 1.3, 12}[i/Rate]
		phase += float64(hertz[i]) / Rate
		phase -= math.Floor(phase)
		exact[i] = 1 - math.Abs(4*phase-2)
	}
	wave.Process(out, hertz)
	const between = 2 - StepsLate
	for i := 2; i < len(out); i++ {
		late := exact[i-2] + between*(exact[i-1]-exact[i-2])
		if off := math.Abs(float64(out[i]) - late); off > 2*4*12.0/Rate { // what it moves in two frames
			t.Fatalf("%v at %d, exactly %v", out[i], i, late)
		}
	}
}

func TestWaveTakesAnything(t *testing.T) {
	wave, out := Wave{Corners: Pulse(0.3)}, make([]float32, 64)
	wave.Process(out[:4], []float32{float32(math.NaN()), float32(math.Inf(1)), -1, 1e30})
	out[4] = wave.Restart(float32(math.NaN()), float32(math.NaN()), float32(math.NaN()))
	wave.Process(out[5:], make([]float32, len(out)-5))
	for i, frame := range out {
		if !(max(frame, -frame) < 2) {
			t.Fatalf("%v at %d", frame, i)
		}
	}
}

func BenchmarkWave(b *testing.B) {
	out, hertz := make([]float32, 480), make([]float32, 480)
	for _, one := range []struct {
		name      string
		corners   []Corner
		frequency float32
	}{
		{"slow", Slope(0.5), 1},
		{"sawtooth", Sawtooth(), 440},
		{"pulse", Pulse(0.3), 440},
		{"drawn", Drawn(32, func(phase float32) float32 { return Sine(phase) }), 440},
	} {
		wave := Wave{Corners: one.corners}
		for i := range hertz {
			hertz[i] = one.frequency
		}
		b.Run(one.name, func(b *testing.B) {
			for b.Loop() {
				wave.Process(out, hertz)
			}
		})
	}
}
