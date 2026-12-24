package circuit

import (
	"math"
	"math/cmplx"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// spun is how large a wave is in a sound, after a fade in and out.
func spun(samples []float32, hertz float64) float64 {
	var sum complex128
	var whole float64
	for i, v := range samples {
		turn := 2 * math.Pi * float64(i) / float64(len(samples))
		fade := 0.42 - 0.5*math.Cos(turn) + 0.08*math.Cos(2*turn)
		sum += complex(fade*float64(v), 0) * cmplx.Exp(complex(0, -2*math.Pi*hertz*float64(i)/signal.Rate))
		whole += fade
	}
	return cmplx.Abs(2 * sum / complex(whole, 0))
}

func tone(frames int, hertz, size float64) []float32 {
	samples := make([]float32, frames)
	for i := range samples {
		samples[i] = float32(size * math.Sin(2*math.Pi*hertz*float64(i)/signal.Rate))
	}
	return samples
}

func steady(frames int, value float32) []float32 {
	values := make([]float32, frames)
	for i := range values {
		values[i] = value
	}
	return values
}

func decibels(ratio float64) float64 { return 20 * math.Log10(ratio) }

// The levels were worked out with 2048 particles in each of four layers of a tape, with a
// bias of 100 kHz and the field of the tape itself. That model agrees with the data sheet of a
// studio tape: third harmonic, bias and the most that fits on the tape at 10 kHz.
func TestTapeAgreesWithParticles(t *testing.T) {
	fields := []float64{0.3, 1, 2.5, 4}
	for _, row := range []struct {
		speed         float32
		hertz         float64
		level, thirds []float64
	}{
		{0.1905, 315, []float64{-20.69, -10.19, -3.53, -1.31}, []float64{0, 0.64, 4.86, 9.64}},
		{0.1905, 1000, []float64{-24.41, -13.86, -6.65, -4.21}, []float64{0, 0.40, 2.62, 6.88}},
		{0.1905, 3000, []float64{-30.78, -20.3, -12.84, -10.87}, nil},
		{0.1905, 6300, []float64{-37.13, -26.79, -19.49, -18.12}, nil},
		{0.1905, 10000, []float64{-42.31, -31.97, -24.8, -23.9}, nil},
		{0.1905, 14000, []float64{-46.98, -36.59, -29.57, -29.19}, nil},
		{0.0953, 1000, []float64{-27.91, -17.43, -10.08, -7.85}, nil},
		{0.0953, 3000, []float64{-36.43, -26.11, -18.86, -17.54}, nil},
		{0.0953, 6300, []float64{-44.99, -34.8, -27.84, -27.29}, nil},
		{0.381, 3000, []float64{-26.69, -16.14, -8.64, -6.21}, nil},
		{0.381, 10000, []float64{-35.36, -24.86, -17.35, -15.71}, nil},
	} {
		for i, field := range fields {
			samples := tone(9600, row.hertz, field*0.3137)
			tape := NewTape(Machine{Full: 1}, 0.05, row.speed, 0.01)
			for at := 0; at < len(samples); at += 32 {
				tape.Roll(steady(32, row.speed))
				tape.Magnetize(samples[at : at+32])
			}
			level := spun(samples[4800:], row.hertz)
			if apart := decibels(level) - row.level[i]; math.Abs(apart) > 1.4 {
				t.Errorf("%.4f m/s, %.0f Hz, field %.1f: %.2f dB apart", row.speed, row.hertz, field, apart)
			}
			if row.thirds != nil && row.thirds[i] > 0 {
				third := 100 * spun(samples[4800:], 3*row.hertz) / level
				if apart := decibels(third / row.thirds[i]); math.Abs(apart) > 1.7 {
					t.Errorf("%.4f m/s, %.0f Hz, field %.1f: third harmonic %.2f dB apart", row.speed, row.hertz, field, apart)
				}
			}
		}
	}
}

// Quiet highs beside a loud low one lose as much as on the model of particles.
func TestTapePressesHighsUnderLows(t *testing.T) {
	quiet := 0.0
	for _, row := range [][2]float64{{0, 0}, {1, -0.7}, {2, -2.4}, {3, -5.33}} {
		samples := tone(9600, 500, row[0]*0.3137)
		for i, v := range tone(9600, 8000, 0.3*0.3137) {
			samples[i] += v
		}
		tape := NewTape(Machine{Full: 1}, 0.05, 0.1905, 0.01)
		tape.Roll(steady(9600, 0.1905))
		tape.Magnetize(samples)
		level := decibels(spun(samples[4800:], 8000))
		if row[0] == 0 {
			quiet = level
		}
		if apart := level - quiet - row[1]; math.Abs(apart) > 1.2 {
			t.Errorf("under a field of %.0f: %.2f dB apart", row[0], apart)
		}
	}
}

// Three heads hear the same wave one after the other, at the pitch that a new speed gives it.
func TestHeadsStandInARow(t *testing.T) {
	in := make([]float32, 48000)
	in[100] = 1
	tape := NewTape(Machine{Full: 1}, 0.05, 0.2, 0.02, 0.04, 0.08)
	out := [3][]float32{make([]float32, 48000), make([]float32, 48000), make([]float32, 48000)}
	for at := 0; at < len(in); at += 32 {
		tape.Roll(steady(32, 0.2))
		for head := range out {
			tape.Play(out[head][at:at+32], head, 0)
		}
		tape.Record(append([]float32(nil), in[at:at+32]...))
	}
	for head, meters := range []float64{0.02, 0.04, 0.08} {
		most, place := float32(0), 0
		for i, v := range out[head] {
			if v > most {
				most, place = v, i
			}
		}
		if want := 100 + meters/0.2*signal.Rate; math.Abs(float64(place)-want) > 2 {
			t.Errorf("head %d heard it after %d frames, not %.0f", head, place, want)
		}
	}
}

func TestLiftedHeadLosesHighsFirst(t *testing.T) {
	// The way to the head costs 54.6 decibels for each length of the wave.
	for _, hertz := range []float64{500, 2000, 6000} {
		const away = 3e-6
		var level [2]float64
		for i := range level {
			tape, out := NewTape(Machine{Full: 1}, 0.05, 0.1905, 0.01), make([]float32, 9600)
			in := tone(9600, hertz, 0.01)
			tape.Roll(steady(9600, 0.1905))
			tape.Record(in)
			tape.Play(out, 0, float32(i)*away)
			level[i] = decibels(spun(out[4800:], hertz))
		}
		if apart := level[1] - level[0] + 54.6*away*hertz/0.1905; math.Abs(apart) > 1.5 {
			t.Errorf("%.0f Hz: %.2f dB apart", hertz, apart)
		}
	}
}

func TestDriftHasTheSizeOfTheMachine(t *testing.T) {
	for _, row := range []struct{ wow, flutter, want float64 }{{0, 0, 0}, {0, 1, 1.0e-3}, {1, 0, 6.8e-4}} {
		drift, sum, mean := NewDrift(Reel, 5e-4, 7), 0.0, 0.0
		const blocks = 60 * signal.Rate / 32
		for range blocks {
			speed := steady(32, 1)
			drift.Process(speed, float32(row.wow), float32(row.flutter))
			away := float64(speed[31]) - 1
			sum += away * away
			mean += away
		}
		size := math.Sqrt(sum / blocks)
		if math.Abs(size-row.want) > 0.25*row.want {
			t.Errorf("wow %v, flutter %v: %.5f, not %.5f", row.wow, row.flutter, size, row.want)
		}
		if math.Abs(mean/blocks) > 2e-4 {
			t.Errorf("the speed is off by %.5f", mean/blocks)
		}
	}
}
