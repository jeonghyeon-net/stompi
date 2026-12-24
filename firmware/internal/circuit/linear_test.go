package circuit

import (
	"math"
	"math/cmplx"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// equalizer has seven bands that load each other.
const equalizer = `
IN in
OUT y
R0 in p 3.3k
E1 y 0 p m 1e6
R25 y m 3.3k
R1 0 p 100M
W1 m w0 p 10k low
C1 w0 g0 1.5u
R30 g0 q0 330
C20 g0 h0 56n
R50 h0 0 100k
E2 q0 0 h0 q0 1e6
W2 m w1 p 10k high
C2 w1 g1 680n
R31 g1 q1 330
C21 g1 h1 33n
R51 h1 0 82k
E3 q1 0 h1 q1 1e6
W3 m w2 p 10k 0.2
C3 w2 g2 330n
R32 g2 q2 330
C22 g2 h2 15n
R52 h2 0 100k
E4 q2 0 h2 q2 1e6
W4 m w3 p 10k 0.5
C4 w3 g3 150n
R33 g3 q3 330
C23 g3 h3 8.2n
R53 h3 0 100k
E5 q3 0 h3 q3 1e6
W5 m w4 p 10k 0.8
C5 w4 g4 100n
R34 g4 q4 330
C24 g4 h4 3.9n
R54 h4 0 82k
E6 q4 0 h4 q4 1e6
W6 m w5 p 10k 0.0
C6 w5 g5 39n
R35 g5 q5 330
C25 g5 h5 2.2n
R55 h5 0 82k
E7 q5 0 h5 q5 1e6
W7 m w9 p 10k 0.9
C9 w9 g9 47n
R99 g9 0 820`

func answer(sections []*signal.Section, hertz float64) float64 {
	own := make([]signal.Section, len(sections))
	for i, section := range sections {
		own[i] = *section
	}
	return 20 * math.Log10(cmplx.Abs(signal.Answer(cmplx.Rect(1, 2*math.Pi*hertz/rate), own)))
}

func TestFilter(t *testing.T) {
	// decibels at 28 frequencies from 30 Hz to 16 kHz, from the exact calculation
	want := []float64{
		1.011, 1.249, 1.540, 1.939, 2.545, 3.530, 5.211, 8.225, 12.862, 8.476, 2.446, -0.311, -0.805, -0.095,
		1.091, 2.281, 3.118, 3.161, 1.611, -2.665, -9.787, -7.030, -2.358, 0.482, 2.401, 3.769, 4.747, 5.435,
	}
	f := &Filter{network: newNetwork(parse(equalizer))}
	block := make([]float32, 16)
	compare := func(when string) {
		for i, decibels := range want {
			hertz := 30 * math.Pow(16000./30, float64(i)/27)
			if got := answer(f.sections, hertz); !(math.Abs(got-decibels) < 0.05) {
				t.Errorf("%s: %.2f dB at %.0f Hz, and not %.2f", when, got, hertz, decibels)
			}
		}
	}
	f.Process(block, 0.5, 1)
	compare("at once")
	least, most := 1.0, 0.0
	for turn, places := range [][]float32{{0.5, 1}, {0, 0.3}, {1, 0}, {0.5, 1}} {
		for range 600 {
			for i := range block {
				block[i] = 0.1
			}
			f.Process(block, places...)
			for f.busy.Load() {
				time.Sleep(time.Millisecond)
			}
			for _, v := range block {
				if turn > 0 {
					least, most = min(least, float64(v)), max(most, float64(v))
				}
			}
		}
	}
	compare("after three turns")
	if !(least > 0.09 && most < 0.11) {
		t.Errorf("%.3f to %.3f from a steady 0.1 while the knobs turn", least, most)
	}
	if count := testing.AllocsPerRun(10, func() { f.Process(block, 0.5, 1) }); count > 0 {
		t.Errorf("%g allocations", count)
	}
}

func TestFilterCuts(t *testing.T) {
	for _, test := range []struct {
		name, text string
		answer     func(s complex128) complex128
	}{
		{"nothing but resistors", "IN a\nR1 a b 1k\nR2 b 0 1k\nOUT b", func(complex128) complex128 { return 0.5 }},
		{"lows", "IN a\nC1 a b 100n\nR1 b 0 10k\nE1 c 0 b 0 1\nC2 c d 100n\nR2 d 0 10k\nE2 e 0 d 0 1\nC3 e f 100n\nR3 f 0 10k\nOUT f",
			func(s complex128) complex128 { return cmplx.Pow(s*1e-3/(1+s*1e-3), 3) }},
		{"what a large capacitor at the output leaves", "IN a\nR1 a b 1k\nC1 b 0 10n\nE1 c 0 b 0 1\nC2 c d 10u\nR2 d 0 100k\nOUT d",
			func(s complex128) complex128 { return s / (1 + s) / (1 + s*1e-5) }},
		{"highs", "IN a\nL1 a b 10m\nR1 b 0 100\nC1 b 0 1u\nOUT b", func(s complex128) complex128 { return 1 / (1 + s*1e-4 + s*s*1e-8) }},
	} {
		var sections []*signal.Section
		for _, curve := range newNetwork(parse(test.text)).curves(nil) {
			section := &signal.Section{}
			section.Set(curve)
			sections = append(sections, section)
		}
		for _, hertz := range []float64{20, 100, 500, 2000, 8000, 14000} {
			want := 20 * math.Log10(cmplx.Abs(test.answer(complex(0, 2*math.Pi*hertz))))
			if got := answer(sections, hertz); !(math.Abs(got-want) < 0.2) {
				t.Errorf("%s: %.2f dB at %.0f Hz, and not %.2f", test.name, got, hertz, want)
			}
		}
	}
}

func BenchmarkFilter(b *testing.B) {
	f, block := &Filter{network: newNetwork(parse(equalizer))}, make([]float32, 16)
	for b.Loop() {
		f.Process(block, 0.5, 1)
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(16*b.N), "ns/frame")
}
