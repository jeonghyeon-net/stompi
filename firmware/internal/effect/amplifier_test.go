package effect

import (
	"math"
	"math/cmplx"
	"testing"
)

// gains are the knobs that drive each built-in amp.
var gains = map[string][]string{
	"clean": {"gain"}, "tweed": {"gain"}, "chime": {"gain"}, "crunch": {"gain", "normal"}, "lead": {"gain"},
	"modern": {"gain"}, "deep": {"gain"}, "solid": {"distortion", "gain"},
	"black-panel": {"gain"}, "bold": {"gain", "normal"}, "doom": {"gain", "normal"},
	"dry": {"gain"}, "fuzzy": {"gain"}, "garage": {"gain"}, "graphic-lead": {"gain"}, "hard-rock": {"gain"}, "jazz": {"gain"},
	"pentode": {"gain"}, "scooped": {"gain"}, "small": {"gain"}, "smooth-lead": {"gain"},
	"vintage": {"gain"},
}

func init() {
	setup("deep", "frequency", map[string]float32{"middle": 100})
}

func driven(name string, value float32) map[string]float32 {
	settings := map[string]float32{}
	for _, knob := range gains[name] {
		settings[knob] = value
	}
	return settings
}

// solve returns the voltage at the wiper of the treble pot, for 1 V in, from
// the currents at the nodes of the circuit: the top of the treble pot, the
// slope resistor, between the treble and the bass pot, between the bass and
// the middle pot, and the wiper of the middle pot.
func (z *stackParts) solve(treble, middle, bass, frequency float64) complex128 {
	complexFrequency := complex(0, 2*math.Pi*frequency)
	var matrix [5][6]complex128
	join := func(from, to int, admittance complex128) { // -1 is ground, -2 the input
		for _, ends := range [2][2]int{{from, to}, {to, from}} {
			if ends[0] < 0 {
				continue
			}
			matrix[ends[0]][ends[0]] += admittance
			switch {
			case ends[1] >= 0:
				matrix[ends[0]][ends[1]] -= admittance
			case ends[1] == -2:
				matrix[ends[0]][5] += admittance
			}
		}
	}
	resistor := func(ohm float64) complex128 { return complex(1/max(ohm, 1e-3), 0) }
	capacitor := func(farad float64) complex128 { return complexFrequency * complex(farad, 0) }
	join(-2, 0, capacitor(z.c1))
	join(-2, 1, resistor(z.r4))
	join(1, 2, capacitor(z.c2))
	join(1, 4, capacitor(z.c3))
	join(0, 2, resistor(z.r1))
	join(2, 3, resistor(bass*z.r2))
	join(3, 4, resistor((1-middle)*z.r3))
	join(4, -1, resistor(middle*z.r3))
	for i := range matrix { // Gauss and Jordan
		for j := range matrix {
			if j != i {
				f := matrix[j][i] / matrix[i][i]
				for k := range matrix[j] {
					matrix[j][k] -= f * matrix[i][k]
				}
			}
		}
	}
	top, bottom := matrix[0][5]/matrix[0][0], matrix[2][5]/matrix[2][2]
	return bottom + complex(treble, 0)*(top-bottom)
}

// The tone stacks answer as their circuits do.
func TestToneStack(t *testing.T) {
	for _, circuit := range []*amplifierCircuit{&cleanAmplifier, &chimeAmplifier, &crunchAmplifier, &leadAmplifier, &modernAmplifier, &solidAmplifier,
		&blackPanelAmplifier, &boldAmplifier, &doomAmplifier, &dryAmplifier, &graphicLeadAmplifier, &hardRockAmplifier,
		&scoopedAmplifier, &smoothLeadAmplifier} {
		for _, pots := range [][3]float32{{0.5, 0.5, 0.5}, {0, 0, 0.1}, {1, 1, 1}, {1, 0.1, 0.03}, {0.2, 0.9, 0.6}} {
			toneStack := toneStack{parts: circuit.stack}
			samples := make([]float32, 4*Rate)
			samples[0] = 1
			toneStack.run(samples, pots)
			for _, frequency := range []float64{40, 100, 250, 600, 1500, 4000, 12000} {
				var got complex128
				for i, v := range samples {
					got += complex(float64(v), 0) * cmplx.Exp(complex(0, -2*math.Pi*frequency*float64(i)/(4*Rate)))
				}
				want := circuit.stack.solve(float64(pots[0]), float64(pots[1]), float64(pots[2]), frequency)
				if d := 20 * math.Log10(cmplx.Abs(got)/cmplx.Abs(want)); math.Abs(d) > 0.2 {
					t.Errorf("%+v at %v: %.2f dB off at %v Hz", *circuit.stack, pots, d, frequency)
				}
			}
		}
	}
}

// harmonicsOf returns how loud the harmonics of a note are against it, in dB.
func harmonicsOf(kind *Kind, frequency, amplitude float64, values map[string]float32) float64 {
	out := settled(kind, frequency, amplitude, values)
	var h float64
	for n := 2.0; n < 20; n++ {
		h += math.Pow(10, at(out, n*frequency)/10)
	}
	return 10*math.Log10(h) - at(out, frequency)
}

// Every amp is a little louder than the guitar, alone and into the cabinet. It is
// clean with its gain down and breaks up with it all the way up.
func TestAmplifiers(t *testing.T) {
	in := recorded(guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6))
	for i, louder := 0, float32(0.05/rootMeanSquare(in)); i < len(in); i++ {
		in[i] *= louder // as a real one is
	}
	cabinet := Find("speaker-cabinet")
	for name := range gains {
		kind := Find(name)
		out := play(kind.New(), kind, in, nil)
		alone := 20 * math.Log10(rootMeanSquare(out)/rootMeanSquare(in))
		both := 20 * math.Log10(rootMeanSquare(play(cabinet.New(), cabinet, out, nil))/rootMeanSquare(in))
		clean, dirty := harmonicsOf(kind, 220, 0.1, driven(name, 0)), harmonicsOf(kind, 220, 0.1, driven(name, 100))
		t.Logf("%-8s %5.1f dB, into the cabinet %5.1f; harmonics %6.1f to %5.1f dB", name, alone, both, clean, dirty)
		if math.Abs(alone-1) > 6 || math.Abs(both-4) > 8 {
			t.Errorf("%s is %.1f dB louder than the guitar, and %.1f dB into the cabinet", name, alone, both)
		}
		if clean > -18 || dirty < -26 {
			t.Errorf("%s: the harmonics go from %.1f to %.1f dB", name, clean, dirty)
		}
	}
}

// No two amps sound alike, not even into the same cabinet.
func TestAmplifiersApart(t *testing.T) {
	cabinet := Find("speaker-cabinet")
	for _, into := range []bool{false, true} {
		all := map[string]picture{}
		for name := range gains {
			kind := Find(name)
			samples := play(kind.New(), kind, testSound, nil)
			if into {
				samples = play(cabinet.New(), cabinet, samples, nil)
			}
			all[name] = listen(samples)
		}
		for first := range all {
			least, closest := math.Inf(1), ""
			for b := range all {
				if d := alike(all[first], all[b]); first != b && d < least {
					least, closest = d, b
				}
			}
			t.Logf("%-8s %.1f dB from %s, into the cabinet: %v", first, least, closest, into)
			if least < map[bool]float64{false: 2.5, true: 2}[into] {
				t.Errorf("%s is only %.1f dB from %s, into the cabinet: %v", first, least, closest, into)
			}
		}
	}
}

func TestAmplifierAliasing(t *testing.T) {
	for name := range gains {
		kind := Find(name)
		for _, settings := range []map[string]float32{nil, driven(name, 100)} {
			out := settled(kind, 5000, 0.25, settings)
			top := max(at(out, 5000), at(out, 10000))
			least := 55.0
			if settings != nil {
				least = 45
			}
			for frequency := 1000.0; frequency < 20000; frequency += 1000 {
				if l := at(out, frequency); math.Mod(frequency, 5000) != 0 && top-l < least {
					t.Errorf("%s %v: an alias at %v Hz is %.1f dB under the note", name, settings, frequency, top-l)
				}
			}
		}
	}
}

// Turning a knob makes no step larger than the sound has by itself.
func TestAmplifierClicks(t *testing.T) {
	names := []string{"speaker-cabinet"}
	settings := map[string]float32{"second": 3, "room": 0} // whose walls swell for a while
	for name := range gains {
		names = append(names, name)
	}
	for _, name := range names {
		kind := Find(name)
		for i, parameter := range kind.Parameters {
			for _, ends := range [][2]float32{{parameter.Min, parameter.Max}, {parameter.Max, parameter.Min}} {
				out := play(kind.New(), kind, sine(220, 0.1, int(1.5*Rate)), func(frame int, knobs []float32) {
					with(kind, settings)(0, knobs)
					knobs[i] = ends[0]
					if frame >= Rate/2 {
						knobs[i] = ends[1]
					}
				})
				rest := max(steps(out[Rate/4:Rate/2]), steps(out[Rate:Rate+Rate/4]))
				for part := float32(0.25); part < 1; part += 0.25 { // where it comes by
					value := parameter.Min + part*(parameter.Max-parameter.Min)
					if parameter.Log {
						value = parameter.Min * float32(math.Pow(float64(parameter.Max/parameter.Min), float64(part)))
					}
					resting := play(kind.New(), kind, sine(220, 0.1, Rate/2), func(_ int, knobs []float32) {
						with(kind, settings)(0, knobs)
						knobs[i] = value
					})
					rest = max(rest, steps(resting[Rate/4:]))
				}
				if during := steps(out[Rate/2 : Rate/2+Rate/5]); during > 1.3*rest+1e-3 {
					t.Errorf("%s: turning %s from %v to %v makes a step of %.4f, against %.4f at rest", name, parameter.Name, ends[0], ends[1], during, rest)
				}
			}
		}
	}
}

// The supply of the tweed amp sags under a loud note, and comes back.
func TestSag(t *testing.T) {
	kind := Find("tweed")
	in := sine(220, 0.02, 2*Rate)
	for i := Rate / 2; i < Rate; i++ {
		in[i] *= 20
	}
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"sag": 100}))
	level := func(from float64) float64 {
		n := int(from * Rate)
		return 20 * math.Log10(rootMeanSquare(out[n:n+Rate/50]))
	}
	if d := level(0.505) - level(0.9); d < 2 {
		t.Errorf("a loud note falls by only %.1f dB", d)
	}
	if d := level(0.4) - level(1.02); d < 3 {
		t.Errorf("after it a quiet one is only %.1f dB down", d)
	}
	if d := level(0.4) - level(1.9); math.Abs(d) > 1.5 {
		t.Errorf("and it stays %.1f dB down", d)
	}
}
