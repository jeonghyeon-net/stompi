package effect

import (
	"math"
	"math/cmplx"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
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
	in := strummed(2, 1)
	cabinet := Find("speaker-cabinet")
	dry := play(cabinet.New(), cabinet, in, nil)
	for name := range gains {
		kind := Find(name)
		out := play(kind.New(), kind, in, nil)
		alone := 20 * math.Log10(louderHalf(out)/louderHalf(in))
		both := 20 * math.Log10(louderHalf(play(cabinet.New(), cabinet, out, nil))/louderHalf(dry))
		clean, dirty := harmonicsOf(kind, 220, 0.1, driven(name, 0)), harmonicsOf(kind, 220, 0.1, driven(name, 100))
		t.Logf("%-8s %5.1f dB, into the cabinet %5.1f; harmonics %6.1f to %5.1f dB", name, alone, both, clean, dirty)
		if math.Abs(alone-1) > 3.5 || math.Abs(both-2) > 3.5 {
			t.Errorf("%s is %.1f dB louder than the guitar, and %.1f dB into the cabinet", name, alone, both)
		}
		if clean > -22 || dirty < -26 {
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
				least = 50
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

// strummed is a chord struck again and again, as loud as a real guitar and with as much in
// every octave.
func strummed(seconds, every float64) []float32 {
	in := make([]float32, int(seconds*Rate))
	for i, frequency := range []float64{82.4, 110, 123.5, 164.8, 207.7, 246.9, 329.6} {
		for n := range int(every * Rate) {
			time, sum := float64(n)/Rate, 0.0
			for overtone := 1.0; overtone < 40 && overtone*frequency < 9000; overtone++ {
				sum += math.Pow(overtone, -0.8) * math.Exp(-time*(1+overtone/2)) * math.Sin(2*math.Pi*overtone*frequency*time)
			}
			for at := n + i*Rate/200; at < len(in); at += int(every * Rate) {
				in[at] += float32(sum * min(1, time*1000))
			}
		}
	}
	louder := float32(0.055 / louderHalf(in))
	for i := range in {
		in[i] *= louder
	}
	return in
}

// louderHalf is the level of the louder half of a sound, in tenths of a second.
func louderHalf(samples []float32) float64 {
	var levels []float64
	for part := range slices.Chunk(samples, Rate/10) {
		levels = append(levels, rootMeanSquare(part))
	}
	slices.Sort(levels)
	var sum mean
	for _, level := range levels[len(levels)/2:] {
		sum.add(level * level)
	}
	return math.Sqrt(sum.value())
}

// A knob of an amp changes its tone and its feel, and hardly its volume, and drives none into
// the limiter.
func TestAmplifiersStayAsLoud(t *testing.T) {
	in := strummed(2, 0.5)
	hot := turnedUp(in, 9)
	for name := range gains {
		kind := Find(name)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for i, parameter := range kind.Parameters {
				if parameter.Name == "level" {
					continue
				}
				steps := 5
				if len(parameter.Choices) > 0 {
					steps = len(parameter.Choices)
				}
				least, most, highest, hottest := math.Inf(1), math.Inf(-1), 0.0, 0.0
				for step := range steps {
					part := float32(step) / float32(steps-1)
					value := parameter.Min + part*(parameter.Max-parameter.Min)
					if parameter.Log {
						value = parameter.Min * float32(math.Pow(float64(parameter.Max/parameter.Min), float64(part)))
					}
					out := play(kind.New(), kind, in, func(_ int, knobs []float32) { knobs[i] = value })
					loud := 20 * math.Log10(louderHalf(out))
					least, most, highest = min(least, loud), max(most, loud), max(highest, peak(out))
					hottest = max(hottest, peak(play(kind.New(), kind, hot, func(_ int, knobs []float32) { knobs[i] = value })))
				}
				t.Logf("%-16s %4.1f dB, peaks at %5.1f dB, and at %5.1f dB from a hot guitar", parameter.Name, most-least, 20*math.Log10(highest), 20*math.Log10(hottest))
				if most-least > 5 {
					t.Errorf("%s makes it %.1f dB louder", parameter.Name, most-least)
				}
				if highest > 0.89 {
					t.Errorf("%s drives it to a peak of %.2f", parameter.Name, highest)
				}
				if hottest > 1.1 {
					t.Errorf("%s drives it to a peak of %.2f from a hot guitar", parameter.Name, hottest)
				}
			}
		})
	}
}

// An amp keeps the body of a chord, however bright it is.
func TestAmplifiersKeepTheBody(t *testing.T) {
	in := strummed(2, 1)
	body := func(samples []float32) float64 {
		low, filter := slices.Clone(samples), section{}
		filter.aim(signal.LowPass, 280, 0.7071, 0)
		filtered(low, &filter)
		return 20 * math.Log10(rootMeanSquare(low)/rootMeanSquare(samples))
	}
	for name := range gains {
		kind := Find(name)
		if lost := body(in) - body(play(kind.New(), kind, in, nil)); lost > 8 {
			t.Errorf("%s takes %.1f dB of the lows", name, lost)
		}
	}
}

// decline is how far a chord falls from its attack to a while later, in dB.
func decline(samples []float32, start, end float64) float64 {
	level := func(from, length float64) float64 {
		return 20 * math.Log10(rootMeanSquare(samples[int(from*Rate):int((from+length)*Rate)]))
	}
	return level(start, 0.05) - level(end, 0.2)
}

// A chord sings on in the lead amp, however hard it is struck, and longer than in the other
// amps that are no fuzz.
func TestLeadSustains(t *testing.T) {
	for _, by := range []float32{-7, 0, 6} {
		in := turnedUp(strummed(3, 3), by)
		guitar := decline(in, 0.02, 2)
		fall := func(name string) float64 {
			kind := Find(name)
			return decline(play(kind.New(), kind, in, nil), 0.02, 2)
		}
		lead := fall("lead")
		t.Logf("%+v dB: a chord falls by %.1f dB in 2 s, of %.1f dB", by, lead, guitar)
		if lead > guitar-20 {
			t.Errorf("%+v dB: a chord falls by %.1f dB, of %.1f dB", by, lead, guitar)
		}
		for _, name := range []string{"smooth-lead", "hard-rock", "modern", "dry", "crunch"} {
			if other := fall(name); other < lead {
				t.Errorf("%+v dB: %s sustains longer: a chord falls by %.1f dB, and by %.1f dB in the lead amp", by, name, other, lead)
			}
		}
	}
}

// The lows of a full chord are the notes that are played, and not the rumble of their
// differences.
func TestAmplifiersPlayTheLows(t *testing.T) {
	notes := []float64{82.4, 110, 123.5, 164.8}
	in := strummed(3, 3)
	for name := range gains {
		kind := Find(name)
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ringing := play(kind.New(), kind, in, nil)[Rate/2 : 5*Rate/2]
			for i := range ringing { // so that a note stays within 2 Hz
				ringing[i] *= float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(len(ringing))))
			}
			var played, between float64
			for frequency := 60.0; frequency < 180; frequency += 0.5 {
				power := math.Pow(10, at(ringing, frequency)/10)
				if slices.ContainsFunc(notes, func(note float64) bool { return math.Abs(note-frequency) < 2 }) {
					played += power
				} else {
					between += power
				}
			}
			away := 10 * math.Log10(between/played)
			t.Logf("%5.1f dB", away)
			if away > -9 {
				t.Errorf("the lows between the notes are at %.1f dB of the notes", away)
			}
		})
	}
}

// saggers are the amps with a knob for how far the supply gives in.
var saggers = []string{"tweed", "black-panel", "vintage", "flip-top"}

// levels is how loud each hundredth of a second is, in dB.
func levels(samples []float32) []float64 {
	var all []float64
	for part := range slices.Chunk(samples, Rate/100) {
		all = append(all, 20*math.Log10(rootMeanSquare(part)+1e-9))
	}
	return all
}

// turnedUp is a sound turned up by some decibels.
func turnedUp(samples []float32, by float32) []float32 {
	out := slices.Clone(samples)
	for i := range out {
		out[i] *= signal.Gain(by)
	}
	return out
}

// The supply of an amp sags after the attack of a hard chord and comes back while it rings, the
// more the further its knob is up. However loud the guitar is, the chord is never swallowed.
func TestSag(t *testing.T) {
	for _, name := range saggers {
		kind := Find(name)
		normal := kind.Parameters[slices.IndexFunc(kind.Parameters, func(p Parameter) bool { return p.Name == "sag" })].Default
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, by := range []float32{-9, 0, 9} {
				in := turnedUp(strummed(3, 3), by)
				sagged := func(sag float32) []float64 {
					return levels(play(kind.New(), kind, in, with(kind, map[string]float32{"sag": sag})))
				}
				stiff := sagged(0)
				// how far it falls behind a stiff supply, against where both end
				fall := func(sag float32) (deepest, later float64) {
					var behind []float64
					for i, level := range sagged(sag) {
						behind = append(behind, stiff[i]-level)
					}
					rest := average(behind[150:200])
					return slices.Max(behind[3:100]) - rest, average(behind[45:55]) - rest
				}
				shallow, _ := fall(normal / 2)
				usual, back := fall(normal)
				deep, _ := fall(100)
				t.Logf("%-12s %+3v dB: falls by %.1f, %.1f and %.1f dB, and by %.1f dB half a second later", name, by, shallow, usual, deep, back)
				if usual < 2.5 || usual > 5.2 || back > 0.6*usual {
					t.Errorf("%s at %+v dB: falls by %.1f dB, and by %.1f dB half a second later", name, by, usual, back)
				}
				if usual-shallow < 1 || deep-usual < 2 || deep > 10 {
					t.Errorf("%s at %+v dB: falls by %.1f, %.1f and %.1f dB", name, by, shallow, usual, deep)
				}
			}
		})
	}
}

func average(values []float64) float64 {
	var sum mean
	for _, value := range values {
		sum.add(value)
	}
	return sum.value()
}

// A note that is held stays as loud, whatever the supply does: it does not pump by itself. And
// no amp lets a chord fall faster than the string once the attack is over.
func TestAmplifiersHoldSteady(t *testing.T) {
	chord := strummed(3, 3)
	guitar := levels(chord)
	for name := range gains {
		kind := Find(name)
		all := []map[string]float32{nil, driven(name, 100)}
		if slices.Contains(saggers, name) {
			for _, sag := range []float32{0, 50, 100} {
				settings := driven(name, 100)
				settings["sag"] = sag
				all = append(all, map[string]float32{"sag": sag}, settings)
			}
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, settings := range all {
				for _, frequency := range []float64{110, 220, 330} {
					for _, amplitude := range []float64{0.05, 0.14, 0.4} {
						held := levels(play(kind.New(), kind, sine(frequency, amplitude, 8*Rate), with(kind, settings)))
						least, most := math.Inf(1), math.Inf(-1)
						for i := 200; i < len(held); i += 10 {
							now := average(held[i : i+10])
							least, most = min(least, now), max(most, now)
						}
						if span := most - least; span > 0.5 {
							t.Errorf("%v: a tone of %v Hz at %v moves by %.1f dB", settings, frequency, amplitude, span)
						}
					}
				}
				for _, by := range []float32{0, 9} {
					out := levels(play(kind.New(), kind, turnedUp(chord, by), with(kind, settings)))
					for i := 50; i+50 < 200; i++ {
						fall := average(out[i:i+20]) - average(out[i+30:i+50])
						if own := average(guitar[i:i+20]) - average(guitar[i+30:i+50]); fall > own+3 {
							t.Errorf("%v at %+v dB: the chord falls by %.1f dB at %.2f s, and the string by %.1f", settings, by, fall, float64(i)/100, own)
							break
						}
					}
				}
			}
		})
	}
}
