package effect

import (
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
)

// Knobs of the modulation that need others: a tone or a cut of the wet sound needs a
// mix, a rate a depth.
func init() {
	wet := map[string]float32{"mix": 100}
	for name, knobs := range map[string][]string{
		"chorus": {"tone", "cut", "feedback"}, "dimension": {"mode", "tone", "cut", "spread"}, "ensemble": {"depth", "tone"},
		"ring": {"fine", "wave", "rate", "sync", "depth", "tone", "spread"},
	} {
		for _, knob := range knobs {
			setup(name, knob, wet)
		}
	}
	deep := map[string]float32{"depth": 100}
	for name, knobs := range map[string][]string{
		"tremolo": {"rate", "mode"}, "harmonic": {"rate"}, "vibrato": {"sync", "mix"}, "barber": {"rate"},
	} {
		for _, knob := range knobs {
			setup(name, knob, deep)
		}
	}
	setup("barber", "width", map[string]float32{"depth": 100, "resonance": 100})
	setup("warble", "rate", map[string]float32{"wow": 100})
	setup("warble", "sync", map[string]float32{"wow": 100})
	setup("ring", "rate", map[string]float32{"mix": 100, "depth": 50})
	setup("ring", "sync", map[string]float32{"mix": 100, "depth": 50})
	setup("vibe", "center", deep)
	setup("rotary", "slow", map[string]float32{"speed": 0})
	setup("frequency", "feedback", map[string]float32{"shift": 100})
	setup("frequency", "mix", map[string]float32{"shift": 100})
	setup("slicer", "rate", map[string]float32{"sync": 0})
}

// A player with one cable hears the left side only: there, too, each kind must differ
// from the guitar and from every other as it comes.
func TestModulationInOneOutput(t *testing.T) {
	type own struct {
		name string
		picture
	}
	all := []own{{"nothing", listen(testSound)}}
	for _, kind := range Kinds() {
		if kind.Group == "modulation" {
			left, _ := sidesOf(t, kind.Name, testSound, testSound, Frames, nil)
			all = append(all, own{kind.Name, listen(left)})
		}
	}
	for first := range all {
		least, closest := math.Inf(1), ""
		for second := range all {
			if d := alike(all[first].picture, all[second].picture); first != second && d < least {
				least, closest = d, all[second].name
			}
		}
		t.Logf("%-14s %5.1f dB from %s", all[first].name, least, closest)
		if least < 2.5 {
			t.Errorf("%s sounds like %s: %.1f dB apart", all[first].name, closest, least)
		}
	}
}

// What pulses must differ by more than its speed: at one rate, and wherever in its turn
// the other one starts, each is still another sound in one output. These bands do not
// hear the pitch, which sets a vibrato apart: TestModulationBends measures it.
func TestModulationAtOneRate(t *testing.T) {
	const rate, turns = 4, 8
	names := []string{"tremolo", "tube-tremolo", "harmonic", "panner", "slicer", "vibe"}
	var all [][turns]picture
	for _, name := range names {
		var pictures [turns]picture
		for turn := range pictures {
			before := turn * Rate / rate / turns
			in := append(make([]float32, before), testSound...)
			left, _ := sidesOf(t, name, in, in, Frames, map[string]float32{"rate": rate, "sync": 0})
			pictures[turn] = listen(left[before:])
		}
		all = append(all, pictures)
	}
	for first, name := range names {
		for second := range first {
			least := math.Inf(1)
			for _, other := range all[second] {
				least = min(least, alike(all[first][0], other))
			}
			t.Logf("%s against %s: %.1f dB", name, names[second], least)
			if least < 3 {
				t.Errorf("%s is %s at another speed: %.1f dB apart", name, names[second], least)
			}
		}
	}
}

// The tubes growl at any level one plays at, in one output as it comes, where a tremolo
// that only turns the level leaves a sine a sine.
func TestTubeTremoloGrowls(t *testing.T) {
	for _, level := range []float64{0.1, 0.3} {
		growl := func(name string) float64 {
			in := sine(220, level, 4*Rate)
			left, _ := sidesOf(t, name, in, in, Frames, nil)
			var harmonics, all float64
			for _, now := range listen(left[Rate:]) {
				for band, decibels := range now {
					power := math.Pow(10, decibels/10) - 1e-7
					all += power
					if band >= 6 { // from the third harmonic on
						harmonics += power
					}
				}
			}
			return 10 * math.Log10(harmonics/all)
		}
		tubes, clean := growl("tube-tremolo"), growl("tremolo")
		t.Logf("at %.1f harmonics of %.1f dB, against %.1f dB", level, tubes, clean)
		if tubes < -18 || clean > -35 {
			t.Errorf("at %.1f its harmonics are at %.1f dB, those of the plain tremolo at %.1f dB", level, tubes, clean)
		}
	}
}

// The crowd plays with the hand, wherever it is in its turn: the first tenth of the energy
// of a pick comes at once, and little is left soon after the end of a short note.
func TestWideChorusPlaysWithTheHand(t *testing.T) {
	const turns = 16
	energy := func(samples []float32) float64 {
		return rootMeanSquare(samples) * rootMeanSquare(samples) * float64(len(samples))
	}
	note := sine(330, 0.3, Rate/8)
	for mode := range 4 {
		before, behind, whole := 0.0, math.Inf(-1), 0.0
		for turn := range turns {
			at := Rate + turn*Rate*2/turns
			click, short := make([]float32, at+Rate/2), make([]float32, at+Rate/2)
			click[at] = 0.5
			copy(short[at:], note)
			knobs := map[string]float32{"mode": float32(mode)}
			left, _ := sidesOf(t, "dimension", click, click, Frames, knobs)
			if part := energy(left[at:at+3*Rate/1000]) / energy(left[at:]); part < 0.1 {
				t.Errorf("mode %d: only %.0f %% of a pick are there after 3 ms", mode+1, 100*part)
			}
			before += energy(left[at:at+Rate/50]) / turns
			whole += energy(left[at:]) / turns
			left, _ = sidesOf(t, "dimension", short, short, Frames, knobs)
			end := at + len(note)
			behind = max(behind, 10*math.Log10(energy(left[end+Rate*6/100:])/energy(left[at:end])))
		}
		t.Logf("mode %d: %.0f %% within 20 ms, and %.1f dB from 60 ms after a note on", mode+1, 100*before/whole, behind)
		if before/whole < 0.7 || behind > -25 {
			t.Errorf("mode %d: %.0f %% within 20 ms, and %.1f dB from 60 ms after a note on", mode+1, 100*before/whole, behind)
		}
	}
}

// sidesOf plays a sound through a new block and returns its two sides.
func sidesOf(t *testing.T, name string, left, right []float32, size int, set map[string]float32) ([]float32, []float32) {
	kind := Find(name)
	stereo, knobs := kind.New().(Stereo), kind.Defaults()
	for n, v := range set {
		knobs[knob(t, kind, n)] = v
	}
	left, right = append([]float32(nil), left...), append([]float32(nil), right...)
	for at := 0; at < len(left); at += size {
		to := min(at+size, len(left))
		stereo.ProcessStereo(left[at:to], right[at:to], knobs, &Context{Tempo: 120})
	}
	numbers(left, right)
	return left, right
}

// toneIn returns the level of a frequency.
func toneIn(samples []float32, frequency float64) float64 {
	var real, imaginary float64
	for i, v := range samples {
		s, c := math.Sincos(2 * math.Pi * frequency * float64(i) / Rate)
		real += float64(v) * c
		imaginary += float64(v) * s
	}
	return number(2 * math.Hypot(real, imaginary) / float64(len(samples)))
}

// The modulation widens a mono sound, but keeps the sides of a stereo one
// apart. A tremolo, a vibrato, a worn tape and a slicer are the same on both sides until
// they are told not to be.
func TestModulationStereo(t *testing.T) {
	same := []string{"tremolo", "vibrato", "warble", "slicer"}
	in, none := guitar(2, 110, 196), make([]float32, 2*Rate)
	for name := range swept {
		left, right := sidesOf(t, name, in, in, Frames, nil)
		differences := make([]float32, len(left))
		for i := range differences {
			differences[i] = left[i] - right[i]
		}
		if wide := rootMeanSquare(differences) / rootMeanSquare(left); !slices.Contains(same, name) && wide < 0.1 {
			t.Errorf("%s: the sides differ by %.3f only", name, wide)
		}
		if _, right = sidesOf(t, name, in, none, Frames, nil); peak(right) > 1e-6 {
			t.Errorf("%s: the left leaks into the right", name)
		}
	}
}

// Any number of frames makes about the same sound.
func TestModulationSizes(t *testing.T) {
	in := guitar(0.5, 110)
	for _, name := range mine[6:] {
		want, _ := sidesOf(t, name, in, in, Frames, nil)
		for _, size := range []int{1, 7, 100, 256} {
			got, _ := sidesOf(t, name, in, in, size, nil)
			if a, b := rootMeanSquare(got), rootMeanSquare(want); peak(got) > 4 || a > 1.5*b || a < b/1.5 {
				t.Errorf("%s: %d frames at a time make %.3f, 64 make %.3f", name, size, a, b)
			}
		}
	}
}

func TestModulationSwitches(t *testing.T) {
	for name, parameter := range map[string]string{"flanger": "polarity", "vibe": "mode", "rotary": "speed", "ring": "wave",
		"dimension": "mode", "jet": "polarity", "barber": "direction", "panner": "shape", "slicer": "pattern", "frequency": "direction"} {
		kind := Find(name)
		index, n := knob(t, kind, parameter), 0
		out := play(kind.New(), kind, sine(220, 0.5, Rate), func(at int, knobs []float32) {
			if at/(Rate/20) != n {
				n++
				knobs[index] = float32(n % len(kind.Parameters[index].Choices))
			}
		})
		held := 0.002
		for c := range kind.Parameters[index].Choices {
			held = max(held, 1.5*roughness(run(t, name, sine(220, 0.5, Rate), 120, map[string]float32{parameter: float32(c)})[Rate/4:]))
		}
		if r := roughness(out[Rate/4:]); r > held {
			t.Errorf("%s: switching the %s makes a roughness of %.4f", name, parameter, r)
		}
	}
}

func TestFrequencyShift(t *testing.T) {
	for way, want := range []float64{540, 340} {
		samples := run(t, "frequency", sine(440, 0.3, 2*Rate), 120, map[string]float32{"shift": 100, "direction": float32(way), "feedback": 0, "mix": 100})[Rate:]
		if a, rest := toneIn(samples, want), max(toneIn(samples, 440), toneIn(samples, 880-want)); a < 0.28 || rest > 0.005 {
			t.Errorf("at %v Hz %.3f, elsewhere %.4f", want, a, rest)
		}
	}
}

func TestRingBands(t *testing.T) {
	samples := run(t, "ring", sine(300, 0.3, 2*Rate), 120, map[string]float32{"carrier": 1000, "depth": 0, "spread": 0, "tone": 16000, "mix": 100})[Rate:]
	if up, down, rest := toneIn(samples, 1300), toneIn(samples, 700), max(toneIn(samples, 300), toneIn(samples, 1000)); up < 0.2 || down < 0.2 || rest > 0.002 {
		t.Errorf("up %.3f, down %.3f, elsewhere %.4f", up, down, rest)
	}
}

// Where the two tapes meet they cancel but for the lows, and one of them is never late.
func TestJetZero(t *testing.T) {
	kind, jet := Find("jet"), newJet()
	knobs := kind.Defaults()
	for name, value := range map[string]float32{"depth": 100, "offset": 0, "tone": 16000, "mix": 100, "spread": 0} {
		knobs[knob(t, kind, name)] = value
	}
	in, least := sine(4400, 0.5, 8*Rate), 1.0
	for at := 0; at+span <= len(in); at += span {
		left := in[at : at+span]
		jet.ProcessStereo(left, slices.Clone(left), knobs, &Context{Tempo: 120})
		if at < Rate {
			continue
		}
		least = min(least, peak(left))
		if late := min(jet.sides[0].at[0].now, jet.sides[0].at[1].now); late > 2.01 {
			t.Fatalf("both tapes are %.1f frames late", late)
		}
	}
	if least > 0.07 {
		t.Errorf("they leave %.3f", least)
	}
}

// However little and however quickly the tapes sway, most of the guitar stays.
func TestJetKeepsTheGuitar(t *testing.T) {
	loud := rootMeanSquare(testSound)
	for _, set := range []map[string]float32{{"depth": 0}, {"depth": 0, "offset": 0}, {"depth": 10}, {"depth": 25}, {"rate": 5}, {"rate": 5, "depth": 100, "offset": 0}} {
		left, _ := sidesOf(t, "jet", testSound, testSound, Frames, set)
		if level := 20 * math.Log10(rootMeanSquare(left)/loud); level < -3 {
			t.Errorf("at %v it is %.1f dB louder than the guitar", set, level)
		}
	}
}

func TestRotaryInertia(t *testing.T) {
	kind, rotary := Find("rotary"), newRotary()
	in := make([]float32, Rate/2)
	horn, drum := &rotary.rotors[0].frequency, &rotary.rotors[1].frequency
	runBlock(t, kind, wide(rotary), in, 120, map[string]float32{"speed": 1})
	if *horn < 4 || *horn > 6 || *drum < 1 || *drum > 3 {
		t.Errorf("after half a second the horn turns at %.1f Hz and the drum at %.1f", *horn, *drum)
	}
	for range 40 {
		runBlock(t, kind, wide(rotary), in, 120, map[string]float32{"speed": 2})
	}
	if *horn > 0.01 || *drum > 0.02 {
		t.Errorf("the brake leaves them at %.3f and %.3f Hz", *horn, *drum)
	}
}

func TestSlicerPattern(t *testing.T) {
	samples := run(t, "slicer", steady(4), 120, map[string]float32{"pattern": 1, "spread": 0, "sync": note("1/16")})[Rate:]
	if got := period(samples); math.Abs(got-0.25) > 0.001 {
		t.Errorf("eighths at 120 BPM every %.4f s", got)
	}
}

// Whoever turns a knob on and on hears something new at each step: in one output, the
// sound never comes back to one that it had two or more steps before. A rate never
// comes back to where it was in its turn, so that it is left out.
func TestModulationKnobsOnlyGoOn(t *testing.T) {
	for _, kind := range Kinds() {
		if kind.Group != "modulation" {
			continue
		}
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			for _, p := range kind.Parameters {
				if p.Unit == "Hz" && p.Name != "tone" && p.Name != "cut" || len(p.Choices) > 0 || p.Name == "ramp" {
					continue
				}
				var steps [11]picture
				for i := range steps {
					value := p.Min + (p.Max-p.Min)*float32(i)/10
					if p.Log {
						value = p.Min * float32(math.Pow(float64(p.Max/p.Min), float64(i)/10))
					}
					knobs := maps.Clone(setups[kind.Name+"."+p.Name])
					if knobs == nil {
						knobs = map[string]float32{}
					}
					knobs[p.Name] = value
					left, _ := sidesOf(t, kind.Name, testSound, testSound, Frames, knobs)
					steps[i] = listen(left)
				}
				var gone [len(steps)]float64
				for first := range steps {
					var most float64
					for i := first + 1; i < len(steps); i++ {
						now := apart(steps[first], steps[i])
						if first == 0 {
							gone[i] = now
						}
						if now < 0.6*most {
							t.Errorf("%s: at step %d it is only %.1f dB from step %d, after %.1f dB", p.Name, i, now, first, most)
						}
						most = max(most, now)
					}
				}
				if gone[3] < 0.5 {
					t.Errorf("%s: three steps move the sound by only %.1f dB", p.Name, gone[3])
				}
				t.Logf("%-12s from the start %.1f dB", p.Name, gone[1:])
			}
		})
	}
}

// measured are the knobs that TestModulationBends, TestJetNotches and TestHum look after.
var measured = map[string]bool{"chorus rate": true, "chorus depth": true, "ensemble rate": true, "ensemble fast": true,
	"ensemble shimmer": true, "vibrato depth": true, "jet mix": true,
	"hum mains": true, "hum harmonics": true, "hum depth": true, "hum width": true}

// bentBy is how far the first voice of a kind goes from its pitch, in cents, which is
// how fast its delay changes. All other knobs are at their defaults.
func bentBy(t *testing.T, name, parameter string, value float32) float64 {
	kind := Find(name)
	stereo, knobs := kind.New().(*widened).Stereo, kind.Defaults()
	knobs[knob(t, kind, parameter)] = value
	delay := map[string]func() float32{
		"chorus":   func() float32 { return stereo.(*chorus).sides[0].at[0].now },
		"ensemble": func() float32 { return stereo.(*ensemble).sides[0].at[0].now },
		"vibrato":  func() float32 { return stereo.(*vibrato).sides[0].at.now },
	}[name]
	// the slowest take 20 s for a turn
	var most, last float64
	var left, right [span]float32
	for at := 0; at < 25*Rate; at += span {
		stereo.ProcessStereo(left[:], right[:], knobs, &Context{Tempo: 120})
		now := float64(delay())
		if at > Rate {
			most = max(most, math.Abs(1200*math.Log2(1-(now-last)/span)))
		}
		last = now
	}
	return most
}

// An ear hears some 5 cents: each half of the way of these knobs bends the pitch by
// more than that, and the whole by far more.
func TestModulationBends(t *testing.T) {
	for at := range measured {
		name, parameter, _ := strings.Cut(at, " ")
		if !slices.Contains([]string{"chorus", "ensemble", "vibrato"}, name) || at == "vibrato wait" {
			continue // another test measures it
		}
		p := Find(name).Parameters[knob(t, Find(name), parameter)]
		middle := (p.Min + p.Max) / 2
		if p.Log {
			middle = float32(math.Sqrt(float64(p.Min * p.Max)))
		}
		low, average, high := bentBy(t, name, parameter, p.Min), bentBy(t, name, parameter, middle), bentBy(t, name, parameter, p.Max)
		t.Logf("%-16s %5.1f, %5.1f and %5.1f cents", at, low, average, high)
		if average-low < 6 || high-average < 12 || high-low < 25 {
			t.Errorf("%s bends the pitch by %.1f, %.1f and %.1f cents only", at, low, average, high)
		}
		if p.Unit != "%" {
			continue
		}
		var bends [11]float64
		for i := range bends {
			bends[i] = bentBy(t, name, parameter, float32(10*i))
			if i > 0 && bends[i] < bends[i-1]+1 {
				t.Errorf("%s bends the pitch by %.1f cents at %d %%, and by %.1f at %d %%", at, bends[i], 10*i, bends[i-1], 10*i-10)
			}
		}
		t.Logf("%-16s %.1f cents", at, bends)
	}
}

// The mix of the two tapes makes the notches of the comb deeper all the way.
func TestJetNotches(t *testing.T) {
	var deep [3]float64
	for i, mix := range []float32{0, 50, 100} {
		// 1.75 ms apart: notches every 571 Hz
		decibels := response(t, "jet", map[string]float32{"depth": 0, "offset": 100, "spread": 0, "tone": 16000, "mix": mix}, []float64{1429, 1714, 2000, 2286, 2571, 2857})
		deep[i] = slices.Max(decibels) - slices.Min(decibels)
	}
	t.Logf("%.1f, %.1f and %.1f dB deep", deep[0], deep[1], deep[2])
	if deep[0] > 1 || deep[1] < 8 || deep[2] < deep[1]+8 {
		t.Errorf("the notches are %.1f, %.1f and %.1f dB deep", deep[0], deep[1], deep[2])
	}
}
