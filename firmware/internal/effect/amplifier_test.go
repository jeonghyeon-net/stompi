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
}

func driven(name string, v float32) map[string]float32 {
	p := map[string]float32{}
	for _, knob := range gains[name] {
		p[knob] = v
	}
	return p
}

// solve returns the voltage at the wiper of the treble pot, for 1 V in, from
// the currents at the nodes of the circuit: the top of the treble pot, the
// slope resistor, between the treble and the bass pot, between the bass and
// the mid pot, and the wiper of the mid pot.
func (z *stackParts) solve(t, m, l, hz float64) complex128 {
	s := complex(0, 2*math.Pi*hz)
	var a [5][6]complex128
	join := func(i, j int, y complex128) { // -1 is ground, -2 the input
		for _, e := range [2][2]int{{i, j}, {j, i}} {
			if e[0] < 0 {
				continue
			}
			a[e[0]][e[0]] += y
			switch {
			case e[1] >= 0:
				a[e[0]][e[1]] -= y
			case e[1] == -2:
				a[e[0]][5] += y
			}
		}
	}
	r := func(ohm float64) complex128 { return complex(1/max(ohm, 1e-3), 0) }
	c := func(farad float64) complex128 { return s * complex(farad, 0) }
	join(-2, 0, c(z.c1))
	join(-2, 1, r(z.r4))
	join(1, 2, c(z.c2))
	join(1, 4, c(z.c3))
	join(0, 2, r(z.r1))
	join(2, 3, r(l*z.r2))
	join(3, 4, r((1-m)*z.r3))
	join(4, -1, r(m*z.r3))
	for i := range a { // Gauss and Jordan
		for j := range a {
			if j != i {
				f := a[j][i] / a[i][i]
				for k := range a[j] {
					a[j][k] -= f * a[i][k]
				}
			}
		}
	}
	top, bottom := a[0][5]/a[0][0], a[2][5]/a[2][2]
	return bottom + complex(t, 0)*(top-bottom)
}

// The tone stacks answer as their circuits do.
func TestToneStack(t *testing.T) {
	for _, c := range []*ampCircuit{&cleanAmp, &chimeAmp, &crunchAmp, &leadAmp, &modernAmp, &solidAmp} {
		for _, pots := range [][3]float32{{0.5, 0.5, 0.5}, {0, 0, 0.1}, {1, 1, 1}, {1, 0.1, 0.03}, {0.2, 0.9, 0.6}} {
			s := toneStack{parts: c.stack}
			x := make([]float32, 4*Rate)
			x[0] = 1
			s.run(x, pots)
			for _, hz := range []float64{40, 100, 250, 600, 1500, 4000, 12000} {
				var got complex128
				for i, v := range x {
					got += complex(float64(v), 0) * cmplx.Exp(complex(0, -2*math.Pi*hz*float64(i)/(4*Rate)))
				}
				want := c.stack.solve(float64(pots[0]), float64(pots[1]), float64(pots[2]), hz)
				if d := 20 * math.Log10(cmplx.Abs(got)/cmplx.Abs(want)); math.Abs(d) > 0.2 {
					t.Errorf("%+v at %v: %.2f dB off at %v Hz", *c.stack, pots, d, hz)
				}
			}
		}
	}
}

// harmonicsOf returns how loud the harmonics of a note are against it, in dB.
func harmonicsOf(k *Kind, hz, amplitude float64, values map[string]float32) float64 {
	out := settled(k, hz, amplitude, values)
	var h float64
	for n := 2.0; n < 20; n++ {
		h += math.Pow(10, at(out, n*hz)/10)
	}
	return 10*math.Log10(h) - at(out, hz)
}

// Every amp is about as loud as the guitar, alone and into the cabinet. It is
// clean with its gain down and breaks up with it all the way up.
func TestAmps(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	cabinet := Find("speaker-cabinet")
	for name := range gains {
		k := Find(name)
		out := play(k.New(), k, in, nil)
		alone := 20 * math.Log10(rootMeanSquare(out)/rootMeanSquare(in))
		both := 20 * math.Log10(rootMeanSquare(play(cabinet.New(), cabinet, out, nil))/rootMeanSquare(in))
		clean, dirty := harmonicsOf(k, 220, 0.1, driven(name, 0)), harmonicsOf(k, 220, 0.1, driven(name, 100))
		t.Logf("%-8s %5.1f dB, into the cabinet %5.1f; harmonics %6.1f to %5.1f dB", name, alone, both, clean, dirty)
		if math.Abs(alone) > 2 || math.Abs(both) > 3 {
			t.Errorf("%s is %.1f dB louder than the guitar, and %.1f dB into the cabinet", name, alone, both)
		}
		if clean > -28 || dirty < -20 {
			t.Errorf("%s: the harmonics go from %.1f to %.1f dB", name, clean, dirty)
		}
	}
}

// No two amps sound alike, not even into the same cabinet.
func TestAmpsApart(t *testing.T) {
	cabinet := Find("speaker-cabinet")
	for _, into := range []bool{false, true} {
		all := map[string]picture{}
		for name := range gains {
			k := Find(name)
			x := play(k.New(), k, testSound, nil)
			if into {
				x = play(cabinet.New(), cabinet, x, nil)
			}
			all[name] = listen(x)
		}
		for a := range all {
			least, closest := math.Inf(1), ""
			for b := range all {
				if d := alike(all[a], all[b]); a != b && d < least {
					least, closest = d, b
				}
			}
			t.Logf("%-8s %.1f dB from %s, into the cabinet: %v", a, least, closest, into)
			if least < 3 {
				t.Errorf("%s is only %.1f dB from %s, into the cabinet: %v", a, least, closest, into)
			}
		}
	}
}

func TestAmpAliasing(t *testing.T) {
	for name := range gains {
		k := Find(name)
		for _, v := range []map[string]float32{nil, driven(name, 100)} {
			out := settled(k, 5000, 0.25, v)
			top := max(at(out, 5000), at(out, 10000))
			for hz := 1000.0; hz < 20000; hz += 1000 {
				if l := at(out, hz); math.Mod(hz, 5000) != 0 && top-l < 60 {
					t.Errorf("%s %v: an alias at %v Hz is %.1f dB under the note", name, v, hz, top-l)
				}
			}
		}
	}
}

// Turning a knob makes no step larger than the sound has by itself.
func TestAmpClicks(t *testing.T) {
	names := []string{"speaker-cabinet"}
	for name := range gains {
		names = append(names, name)
	}
	for _, name := range names {
		k := Find(name)
		for i, param := range k.Params {
			for _, ends := range [][2]float32{{param.Min, param.Max}, {param.Max, param.Min}} {
				out := play(k.New(), k, sine(220, 0.1, int(1.5*Rate)), func(n int, p []float32) {
					p[i] = ends[0]
					if n >= Rate/2 {
						p[i] = ends[1]
					}
				})
				before, after := steps(out[Rate/4:Rate/2]), steps(out[Rate:Rate+Rate/4])
				if during := steps(out[Rate/2 : Rate/2+Rate/5]); during > 1.3*max(before, after)+1e-3 {
					t.Errorf("%s: turning %s from %v to %v makes a step of %.4f, against %.4f and %.4f", name, param.Name, ends[0], ends[1], during, before, after)
				}
			}
		}
	}
}

// The supply of the tweed amp sags under a loud note, and comes back.
func TestSag(t *testing.T) {
	k := Find("tweed")
	in := sine(220, 0.02, 2*Rate)
	for i := Rate / 2; i < Rate; i++ {
		in[i] *= 20
	}
	out := play(k.New(), k, in, with(k, map[string]float32{"sag": 100}))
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
	if d := level(0.4) - level(1.9); math.Abs(d) > 0.5 {
		t.Errorf("and it stays %.1f dB down", d)
	}
}
