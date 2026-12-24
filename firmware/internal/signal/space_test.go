package signal

import (
	"math"
	"math/cmplx"
	"testing"
)

func BenchmarkSpace(b *testing.B) {
	for name, design := range designs {
		b.Run(name, func(b *testing.B) {
			FlushDenormals()
			walls := design()
			space := NewSpace(&walls.Walls, walls.Tuning)
			sound := hiss(16)
			var left, right [16]float32
			for b.Loop() {
				copy(left[:], sound)
				copy(right[:], sound)
				space.Process(left[:], right[:])
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/16, "ns/frame")
		})
	}
}

func TestLoopAsPlain(t *testing.T) {
	sound := hiss(8*step + 4*step)
	kernel := loop{poles: [3]float32{0.02, 0.1, 0.5}}
	for c := range kernel.gain {
		kernel.gain[c] = 0.1 * float32(c+1)
		for j := range kernel.more {
			kernel.more[j][c] = 0.1 * float32(j*c-3)
		}
	}
	plain := kernel
	for _, count := range []int{16, 16, 7, 12, 3} {
		var paths, want [8][step]float32
		for c := range paths {
			copy(paths[c][:], sound[step*c:])
		}
		want = paths
		into := [2][step]float32{[step]float32(sound[128:]), [step]float32(sound[144:])}
		sides := [2][]float32{append([]float32(nil), sound[160:][:count]...), append([]float32(nil), sound[176:][:count]...)}
		wanted := [2][]float32{append([]float32(nil), sides[0]...), append([]float32(nil), sides[1]...)}
		kernel.round(&paths, sides, &into)
		plain.plain(&want, wanted, &into, 0)
		for i := range count {
			for c := range paths {
				if !same(paths[c][i], want[c][i]) || !same(sides[c&1][i], wanted[c&1][i]) {
					t.Fatalf("frame %d of %d on path %d is %v, not %v", i, count, c, paths[c][i], want[c][i])
				}
			}
		}
	}
}

// Nothing may grow on any path, or the space howls.
func TestSpaceLoses(t *testing.T) {
	for name, design := range designs {
		walls := design()
		for _, decay := range []float32{0.001, 0.05, 0.2, 0.5, 1, 2, 10, 100} {
			for _, part := range []float32{0, 0.5, 1, 3} {
				tuning := walls.Tuning
				tuning.Decay *= decay
				for j := range tuning.Losses {
					if tuning.Losses[j].Part > 0 {
						tuning.Losses[j].Part *= part
					}
				}
				s := NewSpace(&walls.Walls, tuning)
				for i := range s.lines {
					for f := 20.0; f < Rate/2; f *= 1.1 {
						gain := complex(float64(s.loop.gain[i]), 0)
						for j, pole := range s.loop.poles {
							g := float64(pole / (1 - pole))
							gain *= 1 + complex(float64(s.loop.more[j][i]), 0)/complex(1, math.Tan(math.Pi*f/Rate)/g)
						}
						if cmplx.Abs(gain) >= 1 {
							t.Fatalf("%s with its decay times %g and losses times %g grows at %.0f Hz on path %d: %g", name, decay, part, f, i, cmplx.Abs(gain))
						}
					}
				}
			}
		}
	}
}

var designs = map[string]func() *Design{
	"Hall": Hall, "VastHall": VastHall, "OldHall": OldHall, "ChoirHall": ChoirHall,
	"Church": Church, "Room": Room, "Court": Court,
}

// falls returns the seconds in which each octave from 125 Hz up falls by 60 dB,
// from its fall between -5 and -25 dB.
func falls(sounds ...[]float32) (seconds [7]float64) {
	for octave := range seconds {
		middle := 125 * float32(math.Pow(2, float64(octave)))
		var power []float64
		for _, sound := range sounds {
			band := append([]float32(nil), sound...)
			var sections [4]Section
			for i, quality := range []float32{0.54, 1.31} {
				sections[2*i].Set(HighPass.At(middle/math.Sqrt2, quality, 0))
				sections[2*i+1].Set(LowPass.At(min(middle*math.Sqrt2, 0.45*Rate), quality, 0))
			}
			for range 2 {
				for i := range sections {
					sections[i].state = [2]float32{}
				}
				Filter(band, &sections[0], &sections[1], &sections[2], &sections[3])
			}
			if power == nil {
				power = make([]float64, len(band))
			}
			for i, v := range band {
				power[i] += float64(v * v)
			}
		}
		for i := len(power) - 2; i >= 0; i-- {
			power[i] += power[i+1]
		}
		first, last := 0, 0
		for i, v := range power {
			if v > power[0]*math.Pow(10, -0.5) {
				first = i
			}
			if v > power[0]*math.Pow(10, -2.5) {
				last = i
			}
		}
		seconds[octave] = float64(last-first) / Rate * 3
	}
	return seconds
}

// course returns the decibels of each 25 ms below the loudest.
func course(sounds ...[]float32) []float64 {
	const step = Rate / 40
	powers := make([]float64, len(sounds[0])/step)
	most := 0.0
	for i := range powers {
		for _, sound := range sounds {
			for _, v := range sound[i*step:][:step] {
				powers[i] += float64(v * v)
			}
		}
		most = max(most, powers[i])
	}
	for i := range powers {
		powers[i] = 10 * math.Log10(powers[i]/most+1e-12)
	}
	return powers
}

func TestSpaceAsOriginal(t *testing.T) {
	for _, original := range originals {
		name := original.name
		design := designs[name]()
		design.Size = original.size
		design.Decay *= original.decay
		sounds := [2][]float32{make([]float32, 14*Rate), make([]float32, 14*Rate)}
		sounds[0][0], sounds[1][0] = 1, 1
		NewSpace(&design.Walls, design.Tuning).Process(sounds[0], sounds[1])
		near := 0.12
		if original.size < 1 || name == "Room" { // the smaller originals keep more of their highs
			near = 0.21
		}
		for i, got := range falls(sounds[0], sounds[1]) {
			if want := original.falls[i]; want > 0 && math.Abs(got/want-1) > near {
				t.Errorf("%s: %d Hz fall in %.2f s, not %.2f", name, 125<<i, got, want)
			}
		}
		if original.steps == nil {
			continue
		}
		steps := course(sounds[0], sounds[1])[1:][:len(original.steps)]
		louder := 0.0
		for i, want := range original.steps {
			louder += (steps[i] - want) / float64(len(steps))
		}
		for i, want := range original.steps {
			if off := steps[i] - louder - want; math.Abs(off) > 3 && name != "ChoirHall" && name != "Court" || math.Abs(off) > 5 {
				t.Errorf("%s: 25 ms number %d are off by %.1f dB", name, i+2, off)
			}
		}
		power, both := [2]float64{}, 0.0
		for i, v := range sounds[0][Rate/40:] {
			w := sounds[1][Rate/40:][i]
			power[0], power[1], both = power[0]+float64(v*v), power[1]+float64(w*w), both+float64(v*w)
		}
		want := map[string]float64{"Church": 0.7, "Court": 0.6}[name]
		if got := both / math.Sqrt(power[0]*power[1]); math.Abs(got-want) > 0.1 {
			t.Errorf("%s: the sides are alike by %.2f, not %.2f", name, got, want)
		}
	}
}

func TestSpaceBlocks(t *testing.T) {
	design := Court()
	var want [2][]float32
	for _, block := range []int{16, 32, 48, 256} {
		space := NewSpace(&design.Walls, design.Tuning)
		left := hiss(Rate / 2)
		left = left[:len(left)/256*256]
		right := append([]float32(nil), left...)
		for at := 0; at < len(left); at += block {
			end := min(at+block, len(left))
			space.Process(left[at:end], right[at:end])
		}
		if want[0] == nil {
			want = [2][]float32{left, right}
		}
		for i := range left {
			if left[i] != want[0][i] || right[i] != want[1][i] {
				t.Fatalf("blocks of %d differ at %d", block, i)
			}
		}
	}
}

// A jump of any knob is no click: above a low tone nothing is heard but the
// tone's own fall.
func TestSpaceTurns(t *testing.T) {
	for name, design := range designs {
		walls := design()
		for what, turn := range map[string]func(*Tuning){
			"longer": func(to *Tuning) { to.Decay *= 3 }, "shorter": func(to *Tuning) { to.Decay *= 0.3 },
			"smaller": func(to *Tuning) { to.Size = 0.5 }, "later": func(to *Tuning) { to.Wait = 0.12 },
			"darker": func(to *Tuning) { to.Losses[2].Part *= 3 }, "farther": func(to *Tuning) { to.Near = 0 },
			"clearer": func(to *Tuning) { to.Smear = 0 }, "moving": func(to *Tuning) { to.Sway = 0.004 },
		} {
			space := NewSpace(&walls.Walls, walls.Tuning)
			left, right := make([]float32, 3*Rate), make([]float32, 3*Rate)
			for i := range left {
				left[i] = 0.3 * float32(math.Sin(2*math.Pi*110*float64(i)/Rate)) * min(float32(i)/4800, 1)
				right[i] = left[i]
			}
			to := walls.Tuning
			turn(&to)
			space.Process(left[:2*Rate], right[:2*Rate])
			space.Turn(to)
			space.Process(left[2*Rate:], right[2*Rate:])
			tone := 0.0
			for _, v := range left[Rate : 2*Rate] {
				tone += float64(v*v) / Rate
			}
			var highs [4]Section
			for i := range highs {
				highs[i].Set(HighPass.At(2500, []float32{0.51, 0.6, 0.9, 2.56}[i], 0))
			}
			Filter(left, &highs[0], &highs[1], &highs[2], &highs[3])
			for at := 2 * Rate; at < len(left); at += 240 {
				click := 0.0
				for _, v := range left[at:][:240] {
					click += float64(v*v) / 240
				}
				if click > tone*1e-6 {
					t.Errorf("%s %s clicks: %.0f dB", name, what, 10*math.Log10(click/tone))
					break
				}
			}
		}
	}
}

func TestSpaceFallsSilent(t *testing.T) {
	design := Room()
	space := NewSpace(&design.Walls, design.Tuning)
	left, right := hiss(8*Rate), make([]float32, 8*Rate)
	clear(left[Rate:])
	left[Rate/2] = float32(math.NaN())
	space.Process(left, right)
	for i, v := range left[6*Rate:] {
		if !(v < 1e-6 && v > -1e-6) {
			t.Fatalf("still %g after %d frames", v, i)
		}
	}
	if n := testing.AllocsPerRun(100, func() { space.Process(left[:64], right[:64]) }); n > 0 {
		t.Error("allocates")
	}
}

// The numbers of the originals: seconds in which the octaves from 125 Hz to
// 8 kHz fall by 60 dB, and decibels of each 25 ms from the second on.
var originals = []struct {
	name        string
	size, decay float32
	falls       [7]float64
	steps       []float64
}{
	{"Hall", 1, 1, [7]float64{2.89, 2.82, 2.64, 2.48, 2.40, 2.07, 1.72}, []float64{-14, -12, -5, -3, -1, -2, 0, -1, -1, 0, 0, 0, -1, -1, -1}},
	{"VastHall", 1, 1, [7]float64{6.20, 6.11, 5.66, 4.84, 3.81, 2.79, 2.09}, []float64{-15, -10, -6, -4, -2, -1, -2, -1, -1, -1, -1, -1, 0, -1, -2}},
	{"OldHall", 1, 1, [7]float64{2.90, 2.90, 2.60, 2.31, 2.05, 1.73, 1.45}, nil},
	{"ChoirHall", 1, 1, [7]float64{5.50, 9.35, 10.70, 10.28, 6.23, 4.72, 2.50}, []float64{-11, -9, -6, -6, -5, -4, -3, -2, -1, -2, -2, -2, -2, -2, 0}},
	{"Church", 1, 1, [7]float64{4.41, 4.94, 4.71, 4.32, 3.39, 2.17, 0.95}, []float64{-9, -9, -11, -11, -13, -14, -14, -15, -16, -17, -18, -19, -19, -20, -20}},
	{"Room", 1, 1, [7]float64{0.56, 0.72, 0.69, 0.68, 0.82, 0.79, 0.61}, []float64{-2, -5, -7, -9, -11, -13, -16, -17, -19, -21, -23, -25, -28, -29, -31}},
	{"Court", 1, 1, [7]float64{3.06, 2.75, 3.31, 2.97, 3.06, 2.76, 1.64}, []float64{0, -3, -3, -4, -5, -6, -5, -6, -7, -8, -9, -8, -9, -10, -9}},
	{"Hall", 0.7, 0.77, [7]float64{2.07, 2.12, 2.08, 1.88, 1.76, 1.58, 1.28}, []float64{-14, -8, -3, 0, 0, 0, -1, 0, 0, -1, -1, -2, -2, -2, -4}},
	{"Hall", 0.45, 0.45, [7]float64{1.30, 1.29, 1.25, 1.21, 1.13, 1.07, 0.98}, []float64{-5, -2, 0, 0, -1, -2, -3, -5, -6, -7, -7, -8, -9, -10, -11}},
}
