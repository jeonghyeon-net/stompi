package signal

import (
	"math"
	"math/cmplx"
	"math/rand/v2"
	"testing"
)

func turning(count int) []Stage {
	stages := make([]Stage, count)
	for i := range stages {
		stages[i] = Stage{Low: 1, High: -1}
	}
	return stages
}

var chains = map[string]struct {
	stages   []Stage
	feedback float32
}{
	"four":                   {turning(4), 0},
	"six with feedback":      {turning(6), 0.73},
	"six against themselves": {turning(6), -0.73},
	"uneven ends":            {append(append([]Stage{{-0.5, 1, 1539}}, turning(6)...), Stage{-2, 1, 787}), 0.5},
	"without lows around":    {append(turning(4), Stage{0, 1, 20}), 0.8},
}

// through is what the circuit does to a frequency.
func through(stages []Stage, feedback float32, corner, frequency float64) complex128 {
	turn := complex(1, 0)
	for _, stage := range stages {
		at := corner
		if stage.Corner > 0 {
			at = float64(stage.Corner)
		}
		low := 1 / complex(1, frequency/at)
		turn *= complex(float64(stage.Low), 0)*low + complex(float64(stage.High), 0)*(1-low)
	}
	return turn / (1 - complex(float64(feedback), 0)*turn)
}

// notches returns where a response dips below -6 dB up to 3 kHz, in steps of 5 cents.
func notches(response func(frequency float64) complex128) (at []float64) {
	last, now := math.Inf(1), math.Inf(1)
	for step := range 1350 {
		frequency := 60 * math.Exp2(float64(step)/240)
		next := cmplx.Abs(response(frequency))
		if now < last && now <= next && now < 0.5 {
			at = append(at, frequency)
		}
		last, now = now, next
	}
	return at
}

func TestPhasesPutTheirNotchesInPlace(t *testing.T) {
	for name, chain := range chains {
		for _, corner := range []float64{300, 600, 2000} {
			wet, corners := make([]float32, 8192), make([]float32, 8192)
			wet[0] = 1
			for i := range corners {
				corners[i] = float32(corner)
			}
			NewPhases(Rate, 1e9, chain.stages...).Process(wet, corners, chain.feedback)
			got := notches(func(frequency float64) complex128 {
				var sum complex128
				turn, step := complex(1, 0), cmplx.Rect(1, -2*math.Pi*frequency/Rate)
				for _, frame := range wet {
					sum += complex(float64(frame), 0) * turn
					turn *= step
				}
				return 1 + sum
			})
			exact := notches(func(frequency float64) complex128 {
				return 1 + through(chain.stages, chain.feedback, corner, frequency)
			})
			if len(got) != len(exact) {
				t.Errorf("%s, corner %.0f: notches at %.0f, exactly %.0f", name, corner, got, exact)
				continue
			}
			for i := range got {
				if math.Abs(got[i]/exact[i]-1) > 0.01 {
					t.Errorf("%s, corner %.0f: notches at %.0f, exactly %.0f", name, corner, got, exact)
				}
			}
		}
	}
}

// exactly sweeps the circuit itself: its differential equations in 8 steps a frame, each of four parts.
func exactly(stages []Stage, feedback, rate float64, frames int, input, corner func(seconds float64) float64) []float64 {
	charges := make([]float64, len(stages))
	end := func(seconds float64, charges, flows []float64) float64 {
		slope, more := 1.0, 0.0
		for k, stage := range stages {
			slope *= float64(stage.High)
			more = more*float64(stage.High) + float64(stage.Low-stage.High)*charges[k]
		}
		sample := input(seconds)
		sample += feedback * (slope*sample + more) / (1 - feedback*slope)
		for k, stage := range stages {
			at := corner(seconds)
			if stage.Corner > 0 {
				at = float64(stage.Corner)
			}
			flows[k] = 2 * math.Pi * at * (sample - charges[k])
			sample = float64(stage.High)*(sample-charges[k]) + float64(stage.Low)*charges[k]
		}
		return sample
	}
	const steps = 8
	out, step := make([]float64, frames), 1/(rate*steps)
	var flows [4][]float64
	for i := range flows {
		flows[i] = make([]float64, len(stages))
	}
	moved := make([]float64, len(stages))
	for i := range (frames - 1) * steps {
		seconds := float64(i) * step
		for part, size := range [4]float64{0, 0.5, 0.5, 1} {
			for k := range moved {
				moved[k] = charges[k]
				if part > 0 {
					moved[k] += size * step * flows[part-1][k]
				}
			}
			end(seconds+size*step, moved, flows[part])
		}
		for k := range charges {
			charges[k] += step / 6 * (flows[0][k] + 2*flows[1][k] + 2*flows[2][k] + flows[3][k])
		}
		if i%steps == steps-1 {
			out[i/steps+1] = end(seconds+step, charges, moved)
		}
	}
	return out
}

// What is wrong falls by 12 dB when the rate doubles, so that the sweep is that of the circuit.
func TestPhasesSweepAsTheCircuit(t *testing.T) {
	input := func(seconds float64) float64 {
		return 0.5*math.Sin(2*math.Pi*110*seconds) + 0.3*math.Sin(2*math.Pi*880*seconds) + 0.1*math.Sin(2*math.Pi*2500*seconds)
	}
	for name, chain := range chains {
		for _, speed := range []float64{2, 200} {
			corner := func(seconds float64) float64 { return 700 * math.Pow(4, math.Sin(2*math.Pi*speed*seconds)) }
			var wrong [2]float64
			for times := range wrong {
				rate := float64(Rate * (times + 1))
				frames := int(rate / 8)
				wet, corners := make([]float32, frames), make([]float32, frames)
				for i := range wet {
					wet[i], corners[i] = float32(input(float64(i)/rate)), float32(corner(float64(i)/rate))
				}
				NewPhases(float32(rate), 1e9, chain.stages...).Process(wet, corners, chain.feedback)
				var off, size float64
				for i, exact := range exactly(chain.stages, float64(chain.feedback), rate, frames, input, corner) {
					off += (float64(wet[i]) - exact) * (float64(wet[i]) - exact)
					size += exact * exact
				}
				wrong[times] = 10 * math.Log10(off/size)
			}
			if wrong[0] > -25 || wrong[1] > wrong[0]-11 {
				t.Errorf("%s, swept %v times a second: %.1f dB beside the circuit, %.1f at twice the rate", name, speed, wrong[0], wrong[1])
			}
		}
	}
}

// At the edge of swinging, swept faster than any pedal does, a chain may ring but not run away.
func TestPhasesStayWithinTheirRail(t *testing.T) {
	for _, feedback := range []float32{0.999, -0.999, 1, -1, 1.2} {
		for _, speed := range []float64{0.1, 5, 300, 5000} {
			p := NewPhases(Rate, 4, turning(12)...)
			wet, corners := make([]float32, 4*Rate), make([]float32, 4*Rate)
			for i := range wet {
				if i < 2*Rate {
					wet[i] = rand.Float32()*2 - 1
				}
				corners[i] = float32(1000 * math.Pow(20, math.Sin(2*math.Pi*speed*float64(i)/Rate)))
			}
			p.Process(wet, corners, feedback)
			var most, rest float32
			for i, frame := range wet {
				most = max(most, frame, -frame)
				if i > len(wet)-Rate/10 {
					rest = max(rest, frame, -frame)
				}
			}
			if swings := feedback >= 1 || feedback <= -1; !(most < 20) || !swings && rest > 0.5 {
				t.Errorf("feedback %v, %v times a second: at most %v, %v two seconds after", feedback, speed, most, rest)
			}
		}
	}
}

func TestPhasesTakeAnything(t *testing.T) {
	p := NewPhases(Rate, 4, turning(4)...)
	wrong := []float32{float32(math.NaN()), float32(math.Inf(1)), -1e30, 1, 1, 1}
	p.Process(wrong, []float32{100, 100, 100, float32(math.NaN()), float32(math.Inf(1)), -1}, 0.9)
	rest := make([]float32, Rate)
	corners := make([]float32, Rate)
	for i := range corners {
		corners[i] = 500
	}
	p.Process(rest, corners, 0.9)
	if end := rest[Rate-1]; !(max(end, -end) < 1e-3) {
		t.Errorf("%v after a second of silence", end)
	}
}

func BenchmarkPhases(b *testing.B) {
	wet, corners := make([]float32, 480), make([]float32, 480)
	for i := range corners {
		corners[i] = 500 + float32(i)
	}
	for _, count := range []int{1, 4, 6, 12} {
		p := NewPhases(Rate, 4, turning(count)...)
		b.Run([]string{1: "one", 4: "four", 6: "six", 12: "twelve"}[count], func(b *testing.B) {
			for b.Loop() {
				p.Process(wet, corners, 0.5)
			}
		})
	}
}
