package effect

import (
	"math"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// filters are the kinds of this group.
var filters = []string{"wah", "auto-wah", "ladder", "sequencer", "talk-box", "radio", "comb", "sitar", "acoustic", "wave-synthesizer"}

func init() {
	setup("wah", "rate", map[string]float32{"mode": 1})
	setup("wah", "sync", map[string]float32{"mode": 1})
	setup("wah", "pedal", map[string]float32{"mode": 2})
	setup("sequencer", "rate", map[string]float32{"sync": 0})
	setup("sitar", "bridge", map[string]float32{"buzz": 100})
	for _, knob := range []string{"note", "scale"} {
		setup("sitar", knob, map[string]float32{"strings": 100, "scale": 0, "buzz": 0})
	}
	for _, knob := range []string{"note", "shape", "damping"} {
		setup("comb", knob, map[string]float32{"mix": 100})
	}
	setup("comb", "chord", map[string]float32{"mix": 100, "note": 4})
	for _, kind := range []string{"ladder", "talk-box"} {
		setup(kind, "rate", map[string]float32{"oscillator": 100})
		setup(kind, "sync", map[string]float32{"oscillator": 100})
	}
}

// Every filter is about as loud as the guitar, as it comes. These strings are
// brighter than real ones, which those that lift the middle make louder.
func TestFilterLoudness(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	quieter := float32(0.04 / rootMeanSquare(in)) // as loud as a real one
	for i := range in {
		in[i] *= quieter
	}
	for _, name := range filters {
		if decibels := 20 * math.Log10(rootMeanSquare(run(t, name, in, 120, nil))/rootMeanSquare(in)); math.Abs(decibels) > 5 {
			t.Errorf("%s changes the level by %.1f dB", name, decibels)
		}
	}
}

// Turning a knob from end to end or a switch every 100 ms is little rougher
// than the roughest of the places it stops at.
func TestFilterKnobs(t *testing.T) {
	in := sine(220, 0.3, Rate)
	for _, name := range filters {
		kind := Find(name)
		for i, parameter := range kind.Parameters {
			steps := []float32{parameter.Min, parameter.Max}
			for c := range parameter.Choices {
				if c > 0 && c < len(parameter.Choices)-1 && parameter.Name != "sync" {
					steps = append(steps, float32(c))
				}
			}
			held := 0.004
			for _, v := range steps {
				held = max(held, roughness(run(t, name, in, 120, map[string]float32{parameter.Name: v})[Rate/5:]))
			}
			out := play(kind.New(), kind, in, func(frame int, knobs []float32) { knobs[i] = steps[frame/(Rate/10)%len(steps)] })
			// the harp plucks once more when it finds the note, a quarter of a second in at most
			if r := roughness(out[Rate*3/10:]); r > max(2.5*held, 0.02) {
				t.Errorf("%s: turning the %s is %.1f times as rough as holding it (%.4f)", name, parameter.Name, r/held, r)
			}
		}
	}
}

// Both sides alike in, both alike out as in mono; and a silent side stays
// silent, for those that do not make stereo.
func TestFilterSides(t *testing.T) {
	in := guitar(1, 110)
	for _, name := range filters {
		kind := Find(name)
		block, context := kind.New(), Context{Tempo: 120}
		_, stereo := block.(*widened)
		mono := run(t, name, in, 120, nil)
		for _, silent := range []bool{false, true} {
			both := kind.New().(Stereo)
			for n := 0; n+Frames <= len(in); n += Frames {
				left, right := make([]float32, Frames), make([]float32, Frames)
				copy(left, in[n:])
				if !silent {
					copy(right, left)
				}
				both.ProcessStereo(left, right, kind.Defaults(), &context)
				for i := range left {
					if !silent && math.Abs(float64(0.5*(left[i]+right[i])-mono[n+i])) > 1e-5 {
						t.Fatalf("%s: both sides give %v and %v, mono %v", name, left[i], right[i], mono[n+i])
					}
					if silent && !stereo && right[i] != 0 {
						t.Fatalf("%s: %v leaks to the silent side", name, right[i])
					}
				}
			}
		}
		knobs, samples := kind.Defaults(), make([]float32, Frames)
		if n := testing.AllocsPerRun(100, func() { copy(samples, in); block.Process(samples, knobs, &context) }); n != 0 {
			t.Errorf("%s allocates %v times a block", name, n)
		}
	}
}

// Driven hard and wide open, a high note keeps what folds back far below it.
func TestFilterAliasing(t *testing.T) {
	for name, values := range map[string]map[string]float32{
		"ladder":   {"drive": 36, "cutoff": 8000, "envelope": 0, "oscillator": 0},
		"auto-wah": {"drive": 36, "frequency": 1000, "range": 4},
		"radio":    {"grit": 40, "high": 9000, "fading": 0},
		"talk-box": {"drive": 46, "size": 170}, "acoustic": {"enhance": 100, "body": 0},
	} {
		out := settled(Find(name), 3000, 0.25, values)
		worst, where := -200.0, 0
		for frequency := 500; frequency < 16000; frequency += 500 {
			if frequency%3000 != 0 {
				if l := at(out, float64(frequency)); l > worst {
					worst, where = l, frequency
				}
			}
		}
		if d := at(out, 3000) - worst; d < 50 {
			t.Errorf("%s: an alias at %d Hz is %.1f dB under the note", name, where, d)
		}
	}
}

// peakAt returns the loudest of some frequencies.
func peakAt(frequency, decibels []float64) float64 {
	best := 0
	for i := range decibels {
		if decibels[i] > decibels[best] {
			best = i
		}
	}
	return frequency[best]
}

// A stroke moves the filters all the way and back, also while the last still rings, and
// alike however hard the guitar is played.
func TestFiltersMoveWithEveryStroke(t *testing.T) {
	const strokes, each = 5, Rate / 2
	in := make([]float32, strokes*each)
	for n := range strokes { // none is stopped before the next
		for i, v := range guitar(2, 110*math.Exp2(float64(n)/4)) {
			if n*each+i < len(in) {
				in[n*each+i] += v
			}
		}
	}
	usual := 20 * math.Log10(0.04/rootMeanSquare(in))
	for _, test := range []struct {
		name string
		far  float64 // of the way, or octaves
		back float64 // how much of that it has come back after 0.4 s
		at   func(Block) float64
	}{
		{"talk-box", 0.9, 0.5, func(block Block) float64 { return float64(block.(*talkBox).swing) }},
		{"ladder", 0.9, 0.5, func(block Block) float64 { return float64(block.(*ladderFilter).swing) }},
		{"wah", 1.5, 0.35, func(block Block) float64 { return math.Log2(float64(block.(*wah).frequency)) }},
		{"auto-wah", 1.5, 0.5, func(block Block) float64 { return math.Log2(float64(block.(*autoWah).frequency)) }},
		{"wave-synthesizer", 1.5, 0.5, func(block Block) float64 { return math.Log2(float64(block.(*waveSynthesizer).frequency)) }},
	} {
		for _, decibels := range []float64{usual - 9, usual, usual + 9} {
			kind := Find(test.name)
			block, context, samples, at := kind.New(), Context{Tempo: 120}, make([]float32, Frames), []float64{}
			for i := 0; i+Frames <= len(in); i += Frames {
				for j := range samples {
					samples[j] = float32(math.Pow(10, decibels/20)) * in[i+j]
				}
				block.Process(samples, kind.Defaults(), &context)
				at = append(at, test.at(block))
			}
			for n := 1; n < strokes; n++ {
				now := at[n*each/Frames : (n+1)*each/Frames]
				least, most := slices.Min(now[:Rate/10/Frames]), slices.Max(now[:Rate/10/Frames])
				if most-least < test.far {
					t.Errorf("%s: stroke %d at %.0f dB moves it by %.2f, not %v", test.name, n, decibels, most-least, test.far)
				}
				if later := now[Rate*2/5/Frames]; most-later < test.back*(most-least) {
					t.Errorf("%s: 0.4 s after stroke %d at %.0f dB it is still %.2f from its rest, of %.2f", test.name, n, decibels, later-least, most-least)
				}
			}
		}
	}
}

// The other way round, the envelope filter rests where a guitar is still heard, however hard
// it is played.
func TestAutoWahSoundsAtRest(t *testing.T) {
	const strokes, each, piece = 6, Rate, Rate / 10
	in := make([]float32, 0, strokes*each)
	for n := range strokes {
		in = append(in, guitar(1, 110*math.Exp2(float64(n)/4))[:each]...)
	}
	usual := 0.04 / rootMeanSquare(in)
	for kind, name := range filterTypes[:2] {
		for _, decibels := range []float64{-9, 0, 9} {
			played := make([]float32, len(in))
			for i, v := range in {
				played[i] = v * float32(usual*math.Pow(10, decibels/20))
			}
			out := run(t, "auto-wah", played, 120, map[string]float32{"direction": 1, "type": float32(kind)})
			var levels []float64
			for i := 0; i+piece <= len(in); i += piece {
				levels = append(levels, 20*math.Log10(rootMeanSquare(out[i:i+piece])/rootMeanSquare(played[i:i+piece])))
			}
			slices.Sort(levels)
			if middle, low := levels[len(levels)/2], levels[len(levels)/20]; middle < -8 || low < -20 {
				t.Errorf("%s at %+.0f dB: %.1f dB in the middle, and a twentieth under %.1f dB", name, decibels, middle, low)
			}
		}
	}
}

// The drive changes the color of a filter, not how loud it is.
func TestDriveKeepsTheLevel(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	quieter := float32(0.04 / rootMeanSquare(in))
	for i := range in {
		in[i] *= quieter
	}
	for _, name := range []string{"auto-wah", "talk-box", "ladder"} {
		usual := rootMeanSquare(run(t, name, in, 120, nil))
		for drive := range 5 {
			most := Find(name).Parameters[slices.IndexFunc(Find(name).Parameters, func(p Parameter) bool { return p.Name == "drive" })].Max
			value := most * float32(drive) / 4
			if decibels := 20 * math.Log10(rootMeanSquare(run(t, name, in, 120, map[string]float32{"drive": value}))/usual); math.Abs(decibels) > 3.5 {
				t.Errorf("%s with a drive of %.0f dB is %+.1f dB louder", name, value, decibels)
			}
		}
	}
}

// Every note that is picked is heard at once, also high up the neck, wherever the
// oscillator of the ladder is.
func TestLadderLosesNoPick(t *testing.T) {
	const picks, each = 8, Rate * 3 / 5
	for _, frequency := range []float64{164.8, 329.6, 440, 587.3, 659.3} {
		one, in := guitar(0.6, frequency), make([]float32, 0, picks*each)
		for range picks {
			in = append(in, one[:each]...)
		}
		out := run(t, "ladder", in, 120, nil)
		for n := range picks {
			from, to := n*each+Rate/50, n*each+Rate*35/100
			if decibels := 20 * math.Log10(rootMeanSquare(out[from:to])/rootMeanSquare(in[from:to])); decibels < -6 {
				t.Errorf("%.0f Hz, pick %d is %.1f dB quieter", frequency, n, -decibels)
			}
		}
	}
}

// Whatever is played, a stroke sounds the third of the scale of the sitar, and only that.
func TestSitarScales(t *testing.T) {
	in := append(make([]float32, Rate/5), guitar(1, 130.8)...)
	thirds := func(scale float32) float64 {
		out := run(t, "sitar", in, 120, map[string]float32{"scale": scale, "note": 4})[Rate/2:]
		return at(out, 415.3) - at(out, 392)
	}
	if major, minor := thirds(0), thirds(1); major < 10 || minor > -10 {
		t.Errorf("the major third is %.1f dB above the minor one in major, %.1f in minor", major, minor)
	}
}

// The ladder falls by 24 dB an octave, peaks at its cutoff, and does not
// sing by itself at its most resonance.
func TestLadder(t *testing.T) {
	still := map[string]float32{"cutoff": 1000, "resonance": 0, "envelope": 0, "oscillator": 0, "drive": 0}
	decibels := response(t, "ladder", still, []float64{4000, 8000})
	if d := decibels[0] - decibels[1]; d < 21 || d > 27 {
		t.Errorf("it falls by %.1f dB from 4 to 8 kHz", d)
	}
	still["resonance"] = 100
	frequency := spread(600)
	if f := peakAt(frequency, response(t, "ladder", still, frequency)); f < 950 || f > 1050 {
		t.Errorf("it peaks at %.0f Hz", f)
	}
	out := run(t, "ladder", append(guitar(1, 110), make([]float32, Rate)...), 120, still)
	if p := peak(out[len(out)-Rate/4:]); p > 1e-5 {
		t.Errorf("it still makes %.1f dB", 20*math.Log10(p))
	}
}

func TestTalkBoxVowels(t *testing.T) {
	frequency := spread(600)
	for vowel, formants := range vowels {
		decibels := response(t, "talk-box", map[string]float32{"from": float32(vowel), "morph": 0, "envelope": 0, "focus": 15}, frequency)
		for _, formant := range formants {
			var near, sides float64 = -200, -200
			for i := range frequency {
				if r := frequency[i] / float64(formant); r > 0.96 && r < 1.04 {
					near = max(near, decibels[i])
				} else if r > 1.13 && r < 1.17 || r > 0.85 && r < 0.88 {
					sides = max(sides, decibels[i])
				}
			}
			if near < sides {
				t.Errorf("vowel %d has no formant at %.0f Hz", vowel, formant)
			}
		}
	}
}

// The strings of the resonators resonator at their notes, for as long as they say.
func TestRing(t *testing.T) {
	for _, note := range []float64{82.41, 220, 659.26} {
		for _, damping := range []float32{3000, 6000, 16000} {
			resonator := newResonator()
			resonator.tune(float32(math.Log2(note)))
			out := make([]float32, 2*Rate)
			for i := range out {
				if i%Frames == 0 {
					resonator.aim(1, damping)
				}
				in := float32(0)
				if i < 40 {
					in = 1
				}
				out[i] = resonator.next(in, 1)
			}
			best, most := 0.0, -200.0
			for cents := -30.0; cents <= 30; cents++ {
				if l := at(out[Rate/10:Rate/10+Rate/2], note*math.Exp2(cents/1200)); l > most {
					best, most = cents, l
				}
			}
			if math.Abs(best) > 6 {
				t.Errorf("%.0f Hz damped at %.0f Hz is %.0f cents off", note, damping, best)
			}
			early, late := at(out[Rate/4:Rate/2], note), at(out[Rate*3/4:Rate], note)
			if d := early - late; damping > 5000 && note < 300 && (d < 25 || d > 40) {
				t.Errorf("%.0f Hz falls by %.1f dB in half a second, want 30", note, d)
			}
		}
	}
}

// At 120 beats a minute an eighth lasts a quarter of a second.
func TestSequencerTime(t *testing.T) {
	kind := Find("sequencer")
	sequencer := kind.New().(*sequencer)
	runBlock(t, kind, sequencer, make([]float32, Rate), 120, map[string]float32{"sync": note("1/8"), "steps": 16})
	from := sequencer.step
	runBlock(t, kind, sequencer, make([]float32, 2*Rate), 120, map[string]float32{"sync": note("1/8"), "steps": 16})
	if n := (sequencer.step - from + 16) % 16; n != 8 {
		t.Errorf("%d steps in two seconds, want 8", n)
	}
}

// The strings that ring along do so with every note, whatever the key.
func TestStringsRingInEveryKey(t *testing.T) {
	for _, name := range []string{"comb", "sitar"} {
		for half := range 12 {
			note := guitar(1, 110*math.Exp2(float64(half)/12))
			out := run(t, name, append(note, make([]float32, Rate/2)...), 120, nil)
			if decibels := 20 * math.Log10(rootMeanSquare(out[len(out)-Rate/4:])/rootMeanSquare(note)); decibels < -32 {
				t.Errorf("%s: %d half steps above A only %.1f dB rings on", name, half, decibels)
			}
		}
	}
}

// strumming plays chords one string after another, as a pick does, each for a second.
func strumming(apart float64, chords ...[]float64) []float32 {
	out := make([]float32, len(chords)*Rate)
	for n, chord := range chords {
		for k, frequency := range chord {
			for i, v := range strum(1-float64(k)*apart, frequency) {
				at := n*Rate + int(float64(k)*apart*Rate) + i
				if at < len(out) {
					out[at] += v
				}
			}
		}
	}
	return out
}

var openChords = [][]float64{
	{82.4, 123.5, 164.8, 207.7, 246.9, 329.6}, {110, 164.8, 220, 277.2, 329.6}, {146.8, 220, 293.7, 370},
	{98, 123.5, 146.8, 196, 246.9, 392}, {130.8, 164.8, 196, 261.6, 329.6}, {110, 164.8, 220, 261.6, 329.6}, {82.4, 123.5, 164.8, 196, 246.9, 329.6},
}

// The harp plucks all four strings of one chord with every stroke, also where the note
// it stands on is only known for sure once the strum is over.
func TestHarpSoundsAllStrings(t *testing.T) {
	for chord := 2; chord < len(harps); chord++ {
		for _, apart := range []float64{0.004, 0.012, 0.025} {
			in, kind, comb := strumming(apart, openChords...), Find("comb"), newComb()
			runBlock(t, kind, wide(comb), make([]float32, Rate/4), 120, nil)
			for n := range openChords {
				out := runBlock(t, kind, wide(comb), in[n*Rate:(n+1)*Rate], 120, map[string]float32{"mix": 100, "chord": float32(chord)})
				var levels []float64
				for _, one := range comb.pipes[comb.at].strings {
					levels = append(levels, at(out[Rate*3/10:Rate/2], float64(one.frequency)))
				}
				if slices.Min(levels) < slices.Max(levels)-20 {
					t.Errorf("chord %d, open chord %d with %v s between its strings: the strings of the harp are at %.0f dB", chord, n, apart, levels)
				}
			}
		}
	}
}

// ticks counts the milliseconds whose highs stand out of those around them.
func ticks(samples []float32) (count int) {
	high, peaks := signal.StateVariable{}, []float64{}
	high.Tune(9000, 0.7071)
	for i := 0; i+Rate/1000 <= len(samples); i += Rate / 1000 {
		most := float32(0)
		for _, v := range samples[i : i+Rate/1000] {
			_, _, v = high.Process(v)
			most = max(most, v, -v)
		}
		peaks = append(peaks, 20*math.Log10(float64(most)+1e-9))
	}
	for i := 12; i+13 <= len(peaks); i++ {
		around := append(slices.Clone(peaks[i-12:i-2]), peaks[i+3:i+13]...)
		slices.Sort(around)
		if peaks[i] > -42 && peaks[i] > around[10]+14 {
			count++
		}
	}
	return count
}

// The new highs of the acoustic are smooth, however rough the guitar comes to it.
func TestAcousticDoesNotCrackle(t *testing.T) {
	in := strumming(0.012, openChords...)
	quieter := float32(0.05 / rootMeanSquare(in))
	for i := range in {
		in[i] *= quieter
	}
	for _, before := range []string{"", "resonator-guitar", "auto-wah", "parametric-equalizer"} {
		played := in
		if before != "" {
			played = run(t, before, in, 120, nil)
		}
		for name, set := range map[string]map[string]float32{"as it comes": nil, "enhance": {"enhance": 100}, "top": {"top": 15}} {
			if count := ticks(run(t, "acoustic", played, 120, set)); count > 1 {
				t.Errorf("%s after %q: %d ticks", name, before, count)
			}
		}
	}
}
