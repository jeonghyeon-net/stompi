package effect

import (
	"math"
	"testing"
)

// filters are the kinds of this group.
var filters = []string{"wah", "auto-wah", "ladder", "sequencer", "talk-box", "radio", "comb", "sitar", "acoustic", "wave-synthesizer"}

func init() {
	setup("wah", "rate", map[string]float32{"mode": 1})
	setup("wah", "sync", map[string]float32{"mode": 1})
	setup("wah", "pedal", map[string]float32{"mode": 2})
	setup("sequencer", "rate", map[string]float32{"sync": 0})
	for _, kind := range []string{"ladder", "talk-box"} {
		setup(kind, "rate", map[string]float32{"oscillator": 100})
		setup(kind, "sync", map[string]float32{"oscillator": 100})
	}
}

// Every filter is about as loud as the guitar, as it comes.
func TestFilterLoudness(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	for _, name := range filters {
		if db := 20 * math.Log10(rootMeanSquare(run(t, name, in, 120, nil))/rootMeanSquare(in)); math.Abs(db) > 3 {
			t.Errorf("%s changes the level by %.1f dB", name, db)
		}
	}
}

// Turning a knob from end to end or a switch every 100 ms is little rougher
// than the roughest of the places it stops at.
func TestFilterKnobs(t *testing.T) {
	in := sine(220, 0.3, Rate)
	for _, name := range filters {
		k := Find(name)
		for i, param := range k.Params {
			steps := []float32{param.Min, param.Max}
			for c := range param.Choices {
				if c > 0 && c < len(param.Choices)-1 && param.Name != "sync" {
					steps = append(steps, float32(c))
				}
			}
			held := 0.004
			for _, v := range steps {
				held = max(held, roughness(run(t, name, in, 120, map[string]float32{param.Name: v})[Rate/5:]))
			}
			out := play(k.New(), k, in, func(n int, p []float32) { p[i] = steps[n/(Rate/10)%len(steps)] })
			if r := roughness(out[Rate/5:]); r > max(2.5*held, 0.02) {
				t.Errorf("%s: turning the %s is %.1f times as rough as holding it (%.4f)", name, param.Name, r/held, r)
			}
		}
	}
}

// Both sides alike in, both alike out as in mono; and a silent side stays
// silent, for those that do not make stereo.
func TestFilterSides(t *testing.T) {
	in := guitar(1, 110)
	for _, name := range filters {
		k := Find(name)
		b, c := k.New(), Context{Tempo: 120}
		_, stereo := b.(*widened)
		mono := run(t, name, in, 120, nil)
		for _, silent := range []bool{false, true} {
			b := k.New().(Stereo)
			for n := 0; n+Frames <= len(in); n += Frames {
				l, r := make([]float32, Frames), make([]float32, Frames)
				copy(l, in[n:])
				if !silent {
					copy(r, l)
				}
				b.ProcessStereo(l, r, k.Defaults(), &c)
				for i := range l {
					if !silent && math.Abs(float64(0.5*(l[i]+r[i])-mono[n+i])) > 1e-5 {
						t.Fatalf("%s: both sides give %v and %v, mono %v", name, l[i], r[i], mono[n+i])
					}
					if silent && !stereo && r[i] != 0 {
						t.Fatalf("%s: %v leaks to the silent side", name, r[i])
					}
				}
			}
		}
		p, x := k.Defaults(), make([]float32, Frames)
		if n := testing.AllocsPerRun(100, func() { copy(x, in); b.Process(x, p, &c) }); n != 0 {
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
		"talk-box": {"drive": 40, "size": 170}, "acoustic": {"enhance": 100, "body": 0},
	} {
		out := settled(Find(name), 3000, 0.25, values)
		worst, where := -200.0, 0
		for hz := 500; hz < 16000; hz += 500 {
			if hz%3000 != 0 {
				if l := at(out, float64(hz)); l > worst {
					worst, where = l, hz
				}
			}
		}
		if d := at(out, 3000) - worst; d < 50 {
			t.Errorf("%s: an alias at %d Hz is %.1f dB under the note", name, where, d)
		}
	}
}

// peakAt returns the loudest of some frequencies.
func peakAt(hz, db []float64) float64 {
	best := 0
	for i := range db {
		if db[i] > db[best] {
			best = i
		}
	}
	return hz[best]
}

// The ladder falls by 24 dB an octave, peaks at its cutoff, and does not
// sing by itself at its most resonance.
func TestLadder(t *testing.T) {
	still := map[string]float32{"cutoff": 1000, "resonance": 0, "envelope": 0, "oscillator": 0, "drive": 0}
	db := response(t, "ladder", still, []float64{4000, 8000})
	if d := db[0] - db[1]; d < 21 || d > 27 {
		t.Errorf("it falls by %.1f dB from 4 to 8 kHz", d)
	}
	still["resonance"] = 100
	hz := spread(600)
	if f := peakAt(hz, response(t, "ladder", still, hz)); f < 950 || f > 1050 {
		t.Errorf("it peaks at %.0f Hz", f)
	}
	out := run(t, "ladder", append(guitar(1, 110), make([]float32, Rate)...), 120, still)
	if p := peak(out[len(out)-Rate/4:]); p > 1e-5 {
		t.Errorf("it still makes %.1f dB", 20*math.Log10(p))
	}
}

func TestTalkboxVowels(t *testing.T) {
	hz := spread(600)
	for v, formants := range vowels {
		db := response(t, "talk-box", map[string]float32{"from": float32(v), "morph": 0, "envelope": 0, "focus": 15}, hz)
		for _, f := range formants {
			var near, sides float64 = -200, -200
			for i := range hz {
				if r := hz[i] / float64(f); r > 0.96 && r < 1.04 {
					near = max(near, db[i])
				} else if r > 1.13 && r < 1.17 || r > 0.85 && r < 0.88 {
					sides = max(sides, db[i])
				}
			}
			if near < sides {
				t.Errorf("vowel %d has no formant at %.0f Hz", v, f)
			}
		}
	}
}

// The strings of the resonators resonator at their notes, for as long as they say.
func TestRing(t *testing.T) {
	for _, note := range []float64{82.41, 220, 659.26} {
		for _, damping := range []float32{3000, 6000, 16000} {
			r := newResonator()
			r.tune(float32(math.Log2(note)))
			out := make([]float32, 2*Rate)
			for i := range out {
				if i%Frames == 0 {
					r.aim(1, damping)
				}
				in := float32(0)
				if i < 40 {
					in = 1
				}
				out[i] = r.next(in, 1)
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
	k := Find("sequencer")
	s := k.New().(*sequencer)
	runBlock(t, k, s, make([]float32, Rate), 120, map[string]float32{"sync": note("1/8"), "steps": 16})
	from := s.step
	runBlock(t, k, s, make([]float32, 2*Rate), 120, map[string]float32{"sync": note("1/8"), "steps": 16})
	if n := (s.step - from + 16) % 16; n != 8 {
		t.Errorf("%d steps in two seconds, want 8", n)
	}
}
