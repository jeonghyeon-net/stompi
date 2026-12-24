package circuit

import (
	"math"
	"math/cmplx"
	"strings"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// exactly holds what an exact calculation of each design, knobs in the middle, gives every 2 ms for the input of
// chord: the same netlist at 64 times the rate, by a program that shares nothing with this package.
var exactly = map[string][]float64{
	"overdrive":   {-0.28327, 0.425017, -0.32336, -0.450122, 0.338377, -0.335015, 0.385489, 0.194031, -0.389819, 0.0411881, 0.115636, -0.0665537, 0.361848, 0.171608, -0.32795, 0.202554, -0.248454, -0.117688, 0.473262, -0.289028, 0.192094},
	"fuzz":        {0.237059, 0.162308, -0.115666, -0.136324, -0.0912787, -0.060931, 0.240288, 0.159221, -0.145526, -0.0974877, -0.0653856, -0.0292435, 0.191512, 0.128804, 0.0849996, -0.159961, -0.10724, -0.0718213, 0.235891, 0.155899, -0.158552},
	"tweed":       {0.760964, 13.5102, -18.1906, -16.0224, 0.545315, -11.8792, 17.847, 9.11575, -14.5792, -6.37221, -9.90625, 5.86137, 17.9665, 9.28875, -3.93181, -13.5487, -10.58, -7.83496, 18.8631, 1.82046, -0.394895},
	"black-panel": {-4.95909, -12.4356, 16.8225, 22.6769, -17.1623, -11.4863, -21.081, -3.48372, 24.294, 21.3759, 17.8229, -23.2094, -23.2889, -4.64433, 22.7475, 21.1659, -3.55834, -7.47453, -23.551, 0.871792, 23.4129},
}

func chord(seconds float64) float64 {
	wave := func(hertz, turn float64) float64 { return math.Sin(2*math.Pi*hertz*seconds + turn) }
	return .1 * min(1, seconds/.002) * (wave(82.4, 0) + .5*wave(207.7, 1) + .3*wave(1318, 0))
}

func middle(name string) []float32 {
	text, err := designs.ReadFile(name + ".net")
	if err != nil {
		panic(err)
	}
	knobs := make([]float32, len(parse(string(text)).knobs))
	for i := range knobs {
		knobs[i] = .5
	}
	return knobs
}

// apart is how far values are from what they should be, in dB of it.
func apart(got, want []float64) float64 {
	wrong, all := 0.0, 0.0
	for i, v := range want {
		wrong += (got[i] - v) * (got[i] - v)
		all += v * v
	}
	return 10 * math.Log10(wrong/all)
}

// TestExactly wants -60 dB. Written, the tubes come to -91 and -94, the overdrive to -74, which are the errors of 4 steps
// a frame, and the fuzz to -87: it had -93 while its transistors settled as finely where they are blocked as where they
// conduct, for a quarter more time. The hiss of a guitar is far above both.
func TestExactly(t *testing.T) {
	const times = 4
	for name, want := range exactly {
		text, _ := designs.ReadFile(name + ".net")
		for form, written := range map[string]*written{"written": code[name], "slow": nil} {
			c := build(newNetwork(parse(string(text))), written, times, middle(name))
			var got []float64
			for i := 0; len(got) < len(want); i++ {
				sample := []float32{float32(chord(float64(i) / (times * rate)))}
				c.Process(sample)
				if i > 0 && i%(times*96) == 0 {
					got = append(got, float64(sample[0]))
				}
			}
			if far := apart(got, want); !(far < -60) || c.Late > 0 {
				t.Errorf("%s, %s: %.0f dB from the exact calculation, %d steps late", name, form, far, c.Late)
			} else {
				t.Logf("%s, %s: %.0f dB", name, form, far)
			}
		}
	}
}

func TestTurn(t *testing.T) {
	for name := range code {
		c := New(name, 4, middle(name))
		knobs := middle(name)
		for i := range knobs {
			knobs[i] = .8
		}
		there := New(name, 4, knobs)
		block := make([]float32, 128)
		play := func(c *Circuit, from int) []float64 {
			var out []float64
			for start := from; start < from+rate; start += len(block) {
				for i := range block {
					block[i] = float32(chord(float64(start+i) / (4 * rate)))
				}
				c.Process(block)
				for _, v := range block {
					out = append(out, float64(v))
				}
			}
			return out
		}
		c.Turn(knobs)
		if count := testing.AllocsPerRun(1, func() { c.Process(block[:16]) }); count > 0 {
			t.Errorf("%s: %g allocations", name, count)
		}
		c.Settle()
		// what is left of the way decays with the circuit's largest capacitors
		for range 12 {
			play(c, 0)
			play(there, 0)
		}
		if far := apart(play(c, 0), play(there, 0)); !(far < -60) {
			t.Errorf("%s: %.0f dB from one that began there", name, far)
		}
	}
}

// TestLeaps wants a high note to fold back little where diodes clip it: 71 dB below it, and 51 without steps in pieces.
// A low pass stands in for the treble that every pedal takes off behind its diodes.
func TestLeaps(t *testing.T) {
	c := New("overdrive", 4, []float32{.65})
	var quad signal.Quad
	sound, block, quadrupled := make([]float64, 0, rate/5), make([]float32, 32), make([]float32, 4*32)
	for low := float32(0); len(sound) < cap(sound); {
		for i := range block {
			block[i] = .5 * float32(math.Sin(2*math.Pi*5000/rate*float64(len(sound)+i)))
		}
		quad.Up(quadrupled, block)
		c.Process(quadrupled)
		for i, v := range quadrupled {
			low += .025 * (v - low)
			quadrupled[i] = low
		}
		quad.Down(block, quadrupled)
		for _, v := range block {
			sound = append(sound, float64(v))
		}
	}
	level := func(hertz float64) float64 {
		var sum complex128
		for i, v := range sound[len(sound)/2:] {
			sum += complex(v, 0) * cmplx.Rect(1, 2*math.Pi*hertz/rate*float64(i))
		}
		return 20 * math.Log10(cmplx.Abs(sum))
	}
	for hertz := 1000.; hertz < 20000; hertz += 1000 {
		if under := level(5000) - level(hertz); math.Mod(hertz, 5000) != 0 && !(under > 65) {
			t.Errorf("%.0f Hz is %.0f dB below a note of 5000 Hz, and no part of it", hertz, under)
		}
	}
}

func TestNotANumber(t *testing.T) {
	for name := range code {
		c := New(name, 4, middle(name))
		block := []float32{.1, float32(math.NaN()), .1}
		c.Process(block)
		clear(block)
		c.Process(block)
		for _, v := range block {
			if !(size(precise(v)) < 1e-4) {
				t.Errorf("%s: %g after a value that is no number", name, v)
			}
		}
	}
}

func BenchmarkProcess(b *testing.B) {
	for name := range code {
		b.Run(name, func(b *testing.B) {
			const times = 4
			c := New(name, times, middle(name))
			input, block := make([]float32, times*rate/2), make([]float32, times*rate/2)
			for i := range input {
				input[i] = float32(chord(float64(i) / (times * rate)))
			}
			for b.Loop() {
				copy(block, input)
				c.Process(block)
			}
			b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N)/float64(len(block)/times), "ns/frame")
		})
	}
}

// TestMove turns the resistor of a gain a hundredfold up and down, five times a second, as a photocell may.
func TestMove(t *testing.T) {
	want := []float64{
		-0.238315, 0.323895, -0.158481, 0.0114957, 0.228105, -0.317651, 0.286783, -0.283564, -0.0302383, -0.179132, -0.409277,
		0.278828, -0.369127, 0.201125, -0.269117, -0.407832, 0.333337, -0.374826, 0.289033, -0.224417, 0.225691,
	}
	text, _ := designs.ReadFile("overdrive.net")
	moving := strings.Replace(string(text), "gain 51k", "gain 51k moves", 1)
	c := build(newNetwork(parse(moving)), nil, 4, middle("overdrive"))
	var got []float64
	for i := 0; len(got) < len(want); i++ {
		seconds := float64(i) / (4 * rate)
		c.Move(0, float32(1/(5e3*math.Pow(100, .5-.5*math.Cos(2*math.Pi*5*seconds)))))
		sample := []float32{float32(chord(seconds))}
		c.Process(sample)
		if i > 0 && i%960 == 0 {
			got = append(got, float64(sample[0]))
		}
	}
	if far := apart(got, want); !(far < -60) {
		t.Errorf("%.0f dB from the exact calculation", far)
	} else {
		t.Logf("%.0f dB", far)
	}
}

func TestSources(t *testing.T) {
	// 2 mA through 1k, half of that three times, plus three times half the guitar
	n := newNetwork(parse(`
		IN guitar
		I1 0 top 2m
		R1 top 0 1k
		R2 guitar half 1k
		R3 half 0 1k
		E1 out top half 0 3
		R4 out 0 10k
		OUT out`))
	e := newExact(n, 4*rate, nil)
	if top := e.output; !(math.Abs(top-2/1.1) < 1e-6) { // R4 takes its part through E1
		t.Errorf("%g V at rest", top)
	}
	if out := e.step(1); !(math.Abs(out-1.5/1.1) < 1e-6) {
		t.Errorf("%g V for a volt", out)
	}
}

// TestKnee drives two pentodes hard into a loudspeaker, whose coils take each plate below its cathode while the other
// tube conducts. Every step has to end soon, also there.
func TestKnee(t *testing.T) {
	c := newNetwork(parse(`
		IN in
		V1 supply 0 360
		V2 low 0 -20
		E1 grid1 low in 0 40
		E2 grid2 low in 0 -40
		R1 grid1 stopper1 1.5k
		R2 grid2 stopper2 1.5k
		P1 plate1 supply stopper1 0 13.218 1.3336 1345.6 2839 32.589 17.632 1.5k .1
		P2 plate2 supply stopper2 0 13.218 1.3336 1345.6 2839 32.589 17.632 1.5k .1
		L1 plate1 supply 17.225
		L2 supply plate2 17.225
		L3 loudspeaker 0 .069
		K1 L1 L2 .9998
		K2 L1 L3 .9998
		K3 L2 L3 .9998
		R3 loudspeaker coil 6.5
		L4 coil cone .8m
		R4 coil cone 22
		L5 cone 0 9.9m
		R5 cone 0 81
		C1 cone 0 209u
		OUT loudspeaker`))
	e, most, least := newExact(c, 4*rate, nil), 0, 0.0
	for i := range 4 * rate / 10 {
		e.step(chord(float64(i)/(4*rate)) * 20)
		most, least = max(most, e.turns), min(least, e.volts[5])
	}
	if most > 30 || least > -10 {
		t.Errorf("%d turns, and a plate at %.0f V", most, least)
	}
}
