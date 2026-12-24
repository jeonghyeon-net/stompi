package signal

import (
	"math"
	"slices"
	"testing"
)

var programs = map[string]func() *Program{
	"Gated": GatedProgram, "Reversed": ReversedProgram, "Returning": ReturningProgram, "Blooming": BloomingProgram,
}

// playMachine plays a sound through a machine by blocks.
func playMachine(m *Machine, in []float32, block int, turn func(at int)) (left, right []float32) {
	left, right = make([]float32, len(in)), make([]float32, len(in))
	for at := 0; at < len(in); at += block {
		if turn != nil {
			turn(at)
		}
		end := min(at+block, len(in))
		m.Process(left[at:end], right[at:end], in[at:end])
	}
	return left, right
}

// The kernel does what the operations say, one frame after the other.
func TestMachineByTheBit(t *testing.T) {
	half := func(v int) int { return (v - v>>63) >> 1 }
	short := func(v int) int { return min(max(v, math.MinInt16), math.MaxInt16) }
	for name, program := range programs {
		p := program()
		m := NewMachine(p)
		m.Turn(Turns{Stretch: 1, Decay: 1000})
		in := hiss(Rate)
		for i := range in {
			in[i] *= 4 // so that sums are cut
		}
		lines := make([][]int, len(p.Operations)+1)
		for i := range lines {
			lines[i] = make([]int, Rate)
		}
		heard := 0
		for n := 0; n < len(in)/(2*run); n++ {
			now, before := m.now, m.keep
			var left, right [2 * run]float32
			m.Process(left[:], right[:], in[2*run*n:][:2*run])
			keep := int((before + 0.05*(Exp2(-10*p.Around/1000)-before)) * math.MaxInt16)
			for i := range run {
				at, sum := run*n+i, 0
				lines[0][at] = int(m.memory[(now+i+m.starts[0])&(room-1)])
				for _, o := range p.Operations {
					read := 0
					if at >= o.Delay {
						read = lines[o.Line][max(at-o.Delay, 0)]
					}
					switch o.Do {
					case Load:
						sum = half(read)
					case Add:
						sum = short(sum + half(read))
					case Smear:
						stored := max(-short(sum+half(read)), math.MinInt16)
						if stored > math.MaxInt16 {
							stored = math.MinInt16
						}
						lines[o.Line][at] = stored
						sum = short(read + half(stored))
					case Store:
						lines[o.Line][at] = sum
					case Keep:
						sum = (sum*keep*2)>>16 - sum>>63
					}
				}
				for _, line := range []int{p.Left, p.Right} {
					if got, want := int(m.memory[(now+i+m.starts[line])&(room-1)]), lines[line][at]; got != want {
						t.Fatalf("%s gives %d, not %d, at %d", name, got, want, at)
					} else if got != 0 {
						heard++
					}
				}
			}
		}
		if heard == 0 {
			t.Errorf("%s is silent", name)
		}
	}
}

// steps returns how loud each 25 ms of what a machine makes of a click are, in dB
// against the loudest, from so many frames after it on.
func steps(m *Machine, from, count int) []float64 {
	in := make([]float32, from+(count+1)*Rate/40)
	in[0] = 0.99
	left, right := playMachine(m, in, 16, nil)
	levels, most := make([]float64, count), 0.0
	for i := range levels {
		for k := range Rate / 40 {
			l, r := left[from+i*Rate/40+k], right[from+i*Rate/40+k]
			levels[i] += float64(l*l + r*r)
		}
		most = max(most, levels[i])
	}
	for i := range levels {
		levels[i] = 10 * math.Log10(levels[i]/most+1e-12)
	}
	return levels
}

// The steps wanted are those of recordings of such devices, but for the last ones, where
// ours may only be quieter.
func TestMachineOpens(t *testing.T) {
	for _, test := range []struct {
		name string
		from int
		want []float64
		near float64
	}{
		{"Gated", 120, []float64{-1, -1, 0, 0, -1, 0, 0, 0, 0, -1, 0, -1, 0, 0, -1, 0, -1, -1, 0, 0, -1, 0, -5, -24}, 1.5},
		{"Reversed", 2280, []float64{-31, -26, -24, -24, -21, -19, -18, -16, -14, -13, -12, -9, -7, -6, -5, -6, 0, -34}, 3},
		{"Returning", 1800, []float64{-33, -33, -30, -26, -21, -14, -15, -13, -10, -10, -10, -5, 0, -25}, 5.5},
	} {
		m := NewMachine(programs[test.name]())
		got := steps(m, test.from, len(test.want))
		for i, want := range test.want {
			if d := got[i] - want; d > test.near || -d > test.near && i < len(test.want)-2 {
				t.Errorf("%s: 25 ms number %d are at %.1f dB, not %.0f", test.name, i, got[i], want)
			}
		}
	}
	// a click is too short to be even in a loop of allpasses, so this looks at more at a time
	got := steps(NewMachine(BloomingProgram()), 0, 24)
	var early, middle float64
	for i := range 4 {
		early += math.Pow(10, got[i]/10)
		middle += math.Pow(10, got[i+14]/10)
	}
	if rise := 10 * math.Log10(middle/early); rise < 20 {
		t.Errorf("Blooming opens by %.0f dB only", rise)
	}
}

func TestMachineDecays(t *testing.T) {
	for _, name := range []string{"Returning", "Blooming"} {
		for _, decay := range []float32{5, 8} {
			m, in := NewMachine(programs[name]()), make([]float32, 8*Rate)
			m.Turn(Turns{Stretch: 1, Decay: decay})
			playMachine(m, make([]float32, Rate), 16, nil)
			copy(in, hiss(Rate/2))
			left, right := playMachine(m, in, 16, nil)
			power := func(from, to float32) (sum float64) {
				for i := int(from * Rate); i < int(to*Rate); i++ {
					sum += float64(left[i]*left[i] + right[i]*right[i])
				}
				return sum
			}
			// two times around, and two more some seconds later
			later := 0.72 * float32(int(decay/2.4))
			got := 60 * float64(later) / (10 * math.Log10(power(2.5, 3.22)/power(2.5+later, 3.22+later)))
			if ratio := got / float64(decay); ratio < 0.8 || ratio > 1.2 {
				t.Errorf("%s dies in %.1f s, not %g", name, got, decay)
			}
		}
	}
}

func TestMachineBlocks(t *testing.T) {
	in := hiss(Rate / 2)
	for name, program := range programs {
		left, right := playMachine(NewMachine(program()), in, 16, nil)
		for _, block := range []int{1, 7, 32, 200} {
			otherLeft, otherRight := playMachine(NewMachine(program()), in, block, nil)
			if !slices.Equal(left, otherLeft) || !slices.Equal(right, otherRight) {
				t.Errorf("%s in blocks of %d differs", name, block)
			}
		}
	}
}

func TestMachineTurns(t *testing.T) {
	in := make([]float32, 2*Rate)
	for i := range in {
		in[i] = 0.2 * float32(math.Sin(2*math.Pi*110*float64(i)/Rate))
	}
	// what a click has and a low note has not, for a note as loud as this one gets
	sharpest := func(sound []float32) (most float32) {
		loudest := float32(0)
		for i := range sound[:len(sound)-3] {
			d := sound[i] - 3*sound[i+1] + 3*sound[i+2] - sound[i+3]
			most, loudest = max(most, d, -d), max(loudest, sound[i], -sound[i])
		}
		return most / loudest
	}
	for name, program := range programs {
		still, _ := playMachine(NewMachine(program()), in, 16, nil)
		machine := NewMachine(program())
		turned, _ := playMachine(machine, in, 16, func(at int) {
			if at >= Rate && at%4800 == 0 {
				part := float32(at-Rate) / Rate
				machine.Turn(Turns{0.5 - 0.4*part, 1 + part, 1 - part})
			}
		})
		if a, b := sharpest(still[Rate:]), sharpest(turned[Rate:]); b > 2*a {
			t.Errorf("%s clicks: %.5f, and %.5f when still", name, b, a)
		}
	}
}

func TestMachineFallsSilent(t *testing.T) {
	names := []string{"Gated", "Reversed", "Returning", "Blooming", "Blooming"}
	for i, turns := range []Turns{{Stretch: 1, Decay: 8}, {Stretch: 1, Decay: 8}, {Stretch: 1, Decay: 8}, {Stretch: 0.25, Decay: 24}, {Stretch: 1, Decay: 24}} {
		name := names[i]
		machine, in := NewMachine(programs[name]()), make([]float32, 40*Rate)
		machine.Turn(turns)
		copy(in, hiss(Rate))
		in[Rate/2] = float32(math.NaN())
		left, right := playMachine(machine, in, 64, nil)
		for i := 39 * Rate; i < len(in); i++ {
			if !(left[i]*left[i]+right[i]*right[i] < 1e-7) {
				t.Errorf("%s still sounds after 38 s with %+v", name, turns)
				break
			}
		}
		if n := testing.AllocsPerRun(100, func() { machine.Process(left[:16], right[:16], in[:16]) }); n > 0 {
			t.Errorf("%s allocates", name)
		}
	}
}

func BenchmarkMachine(b *testing.B) {
	for name, program := range programs {
		b.Run(name, func(b *testing.B) {
			FlushDenormals()
			machine, sound := NewMachine(program()), hiss(32)
			var left, right [32]float32
			for b.Loop() {
				machine.Process(left[:], right[:], sound)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/32, "ns/frame")
		})
	}
}
