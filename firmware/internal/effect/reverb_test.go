package effect

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() { setup("pulse-reverb", "rate", map[string]float32{"sync": 0}) }

// tailOf returns both sides of what a reverb alone makes of a sound.
func tailOf(name string, in []float32, set map[string]float32) (l, r []float32) {
	k := Find(name)
	b, p := k.New().(Stereo), k.Defaults()
	p[k.index("mix")] = 100
	for knob, v := range set {
		p[k.index(knob)] = v
	}
	l, r = append(l, in...), append(r, in...)
	for n := 0; n+Frames <= len(l); n += Frames {
		b.ProcessStereo(l[n:n+Frames], r[n:n+Frames], p, &Context{Tempo: 120})
	}
	return l, r
}

// click is one frame, and silence after it.
func click(seconds float64) []float32 {
	x := make([]float32, int(seconds*Rate))
	x[0] = 0.5
	return x
}

func energy(x []float32, from, to float64) (e float64) {
	for _, v := range x[int(from*Rate):int(to*Rate)] {
		e += float64(v) * float64(v)
	}
	return e
}

// around returns what a sound has near a frequency.
func around(x []float32, hz, q float64) []float32 {
	var f [2]signal.StateVariable
	f[0].Tune(float32(hz), float32(q))
	f[1].Tune(float32(hz), float32(q))
	y := make([]float32, len(x))
	for i, v := range x {
		_, band, _ := f[0].Process(v / float32(q))
		_, y[i], _ = f[1].Process(band / float32(q))
	}
	return y
}

// middle is the time around which half of the energy lies, in seconds.
func middle(x []float32) float64 {
	half, sum := energy(x, 0, float64(len(x))/Rate)/2, 0.0
	for i, v := range x {
		if sum += float64(v) * float64(v); sum > half {
			return float64(i) / Rate
		}
	}
	return 0
}

// rt60 measures how long a response takes to fall by 60 dB, from the fall
// between -5 and -35 dB of what is left of its energy (Schroeder).
func rt60(x []float32) float64 {
	left := make([]float64, len(x)+1)
	for i := len(x) - 1; i >= 0; i-- {
		left[i] = left[i+1] + float64(x[i])*float64(x[i])
	}
	at := func(db float64) int {
		i := 0
		for i < len(x) && 10*math.Log10(left[i]/left[0]) > db {
			i++
		}
		return i
	}
	return 2 * float64(at(-35)-at(-5)) / Rate
}

func rootMeanSquare(x []float32) float64 {
	return math.Sqrt(energy(x, 0, float64(len(x))/Rate) / float64(len(x)))
}

// knobsOf returns the knobs of a set that a kind has.
func knobsOf(k *Kind, set map[string]float32) map[string]float32 {
	has := map[string]float32{}
	for name, v := range set {
		if knobIndex(k, name) >= 0 {
			has[name] = v
		}
	}
	return has
}

func TestReverbDecay(t *testing.T) {
	plain := map[string]float32{"damping": 0, "modulation": 0, "bass": 1, "low": 30, "high": 16000, "depth": 0,
		"shimmer": 0, "flutter": 0, "walls": 100, "balance": 100, "rise": 0.1, "amount": 0}
	for _, name := range []string{"reverb", "room", "plate", "church", "ducked-reverb", "pulse-reverb", "bloom", "shimmer", "spring"} {
		for _, decay := range []float32{0.7, 2, 6} {
			set := knobsOf(Find(name), plain)
			set["decay"] = decay
			l, _ := tailOf(name, click(3*float64(decay)+1), set)
			if got := rt60(l); math.Abs(got/float64(decay)-1) > 0.45 {
				t.Errorf("%s with a decay of %v s falls by 60 dB in %.2f s", name, decay, got)
			}
		}
	}
}

// Every reverb is as loud as the guitar, wide, and no less there in mono.
func TestReverbIsWide(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	for _, k := range Kinds() {
		if k.Group != "reverb" || k.Files != "" {
			continue
		}
		l, r := tailOf(k.Name, in, knobsOf(k, map[string]float32{"amount": 0}))
		both := make([]float32, len(l))
		var alike float64
		for i := range l {
			both[i] = 0.5 * (l[i] + r[i])
			alike += float64(l[i]) * float64(r[i])
		}
		left, right, dry := rootMeanSquare(l), rootMeanSquare(r), rootMeanSquare(in)
		alike /= left * right * float64(len(l))
		db := func(ratio float64) float64 { return 20 * math.Log10(ratio) }
		t.Logf("%-14s %+5.1f dB, right %+.1f, mono %+.1f, alike %.2f", k.Name, db(left/dry), db(right/left), db(rootMeanSquare(both)/left), alike)
		if v := db(left / dry); v < 0 || v > 10 {
			t.Errorf("%s: its left side is %+.1f dB from the guitar", k.Name, v)
		}
		if v := db(right / left); math.Abs(v) > 2.5 {
			t.Errorf("%s leans to one side by %.1f dB", k.Name, v)
		}
		if math.Abs(alike) > 0.35 {
			t.Errorf("%s: its sides are alike by %.2f", k.Name, alike)
		}
	}
}

// TestReverbIsDense checks the tail for the faults of a reverb: too few
// echoes, heard as a flutter, and echoes that come back at one period, heard
// as a metallic ring.
func TestReverbIsDense(t *testing.T) {
	for _, name := range []string{"reverb", "room", "plate", "shimmer", "bloom", "pulse-reverb", "ducked-reverb"} {
		x, _ := tailOf(name, click(3), knobsOf(Find(name), map[string]float32{"decay": 3, "depth": 0, "rise": 0.1, "balance": 100, "pre-delay": 0}))
		// normalized echo density of Abel and Huang: the share of frames
		// further than a deviation from 0 in a window, against a Gaussian's
		const window = Rate / 50
		for from := Rate / 4; from+window <= Rate*6/10; from += window {
			part := x[from : from+window]
			deviation, outside := rootMeanSquare(part), 0
			for _, v := range part {
				if math.Abs(float64(v)) > deviation {
					outside++
				}
			}
			if d := float64(outside) / window / 0.3173; d < 0.75 {
				t.Errorf("%s at %d ms has an echo density of %.2f", name, from*1000/Rate, d)
			}
		}
		// periodic peaks: the tail against itself a period later
		tail := x[Rate/4 : Rate*85/100]
		n := len(tail) - Rate/10
		all := energy(tail, 0, float64(n)/Rate)
		for lag := Rate / 1000; lag < Rate/10; lag++ {
			var c float64
			for i := range n {
				c += float64(tail[i]) * float64(tail[i+lag])
			}
			if c /= all; c > 0.3 {
				t.Errorf("%s repeats itself every %.1f ms (%.2f)", name, float64(lag)*1000/Rate, c)
				break
			}
		}
	}
}

// What makes each reverb a place of its own.
func TestReverbCharacters(t *testing.T) {
	early := func(name string) float64 {
		l, _ := tailOf(name, click(3), map[string]float32{"pre-delay": 0})
		return energy(l, 0, 0.05) / energy(l, 0.05, 3)
	}
	room, plate, hall, church := early("room"), early("plate"), early("reverb"), early("church")
	t.Logf("early against late: room %.3f, plate %.3f, hall %.3f, church %.4f", room, plate, hall, church)
	if room < 10*plate || plate < 3*hall || hall < 2*church {
		t.Errorf("early against late: room %.3f, plate %.3f, hall %.3f, church %.4f", room, plate, hall, church)
	}
	bright := func(name string) float64 {
		l, _ := tailOf(name, click(2), nil)
		return energy(around(l, 5000, 1), 0.2, 2) / energy(around(l, 500, 1), 0.2, 2)
	}
	if p, h, c := bright("plate"), bright("reverb"), bright("church"); p < 3*h || h < 1.15*c {
		t.Errorf("highs in the tail: plate %.4f, hall %.4f, church %.4f", p, h, c)
	}

	l, _ := tailOf("reverse-reverb", click(2), map[string]float32{"time": 1})
	if a, b, c := energy(l, 0.1, 0.4), energy(l, 0.7, 1), energy(l, 1.2, 1.5); b < 10*a || b < 50*c {
		t.Errorf("reverse: %.2g, %.2g and then %.2g", a, b, c)
	}
	l, _ = tailOf("bloom", click(6), map[string]float32{"rise": 2})
	if m := middle(l); m < 1.7 || m > 3 {
		t.Errorf("bloom is in the middle after %.2f s", m)
	}
	l, _ = tailOf("gated-reverb", append(guitar(0.2, 196), make([]float32, Rate)...), map[string]float32{"hold": 400})
	if a, b := energy(l, 0.25, 0.35), energy(l, 0.5, 0.6); a < 1e4*b || a == 0 {
		t.Errorf("gated: %.2g before the gate closes and %.2g after", a, b)
	}
}

// A note through the shimmer comes back an octave higher.
func TestShimmerPitch(t *testing.T) {
	note := make([]float32, 3*Rate)
	for i := range Rate {
		note[i] = 0.3 * float32(math.Sin(2*math.Pi*330*float64(i)/Rate)*math.Sin(math.Pi*float64(i)/Rate))
	}
	for way, ratio := range []float64{2, 1.5, 0.5} {
		l, _ := tailOf("shimmer", note, map[string]float32{"interval": float32(way), "modulation": 0, "low": 30})
		at, beside := energy(around(l, 330*ratio, 30), 0.5, 3), energy(around(l, 330*ratio*1.12, 30), 0.5, 3)
		if at < 20*beside {
			t.Errorf("way %d: %.2g at %.0f Hz and %.2g beside it", way, at, 330*ratio, beside)
		}
	}
}

// However its knobs are, a shimmer dies away.
func TestShimmerFades(t *testing.T) {
	in := append(guitar(2, 82.4, 196), make([]float32, 18*Rate)...)
	for way := range 4 {
		for _, shimmer := range []float32{25, 50, 75, 100} {
			l, _ := tailOf("shimmer", in, map[string]float32{"interval": float32(way), "shimmer": shimmer, "decay": 10, "damping": 0, "low": 30, "high": 16000, "modulation": 0})
			if p := peak(l[len(l)-Rate:]); p > 1e-3 {
				t.Errorf("way %d at %v: %.0f dB after 18 s", way, shimmer, 20*math.Log10(p))
			}
		}
	}
}

// In a spring the highs come later than the lows, and the later the more it
// drips.
func TestSpringDrips(t *testing.T) {
	late := func(drip float32) float64 {
		l, _ := tailOf("spring", click(0.2), map[string]float32{"springs": 0, "drip": drip})
		first := func(hz float64) int { return loudestFrame(around(l, hz, 4)[:Rate/20], 0) }
		return 1000 * float64(first(3000)-first(800)) / Rate
	}
	if dry, wet := late(0), late(100); math.Abs(dry) > 3 || wet < 9 {
		t.Errorf("3 kHz comes %.1f ms after 800 Hz with no drip and %.1f ms with all", dry, wet)
	}
}

// Frozen, a cloud stays for ever, and it waits for a sound to hold.
func TestCloudFreezes(t *testing.T) {
	in := append(make([]float32, Rate), guitar(2, 196)...)
	in = append(in, make([]float32, 40*Rate)...)
	l, _ := tailOf("cloud-reverb", in, map[string]float32{"freeze": 1})
	early, late := rootMeanSquare(l[5*Rate:10*Rate]), rootMeanSquare(l[35*Rate:40*Rate])
	if ratio := late / early; early < 0.005 || ratio < 0.6 || ratio > 1.6 {
		t.Errorf("frozen at %.4f and %.4f half a minute later", early, late)
	}
}

// The tail beats with the tempo: at 120 BPM an eighth is 250 ms.
func TestPulseFollowsTempo(t *testing.T) {
	l, _ := tailOf("pulse-reverb", click(3), map[string]float32{"sync": noteIndex("1/8"), "decay": 10})
	var c, s float64
	for i, v := range l[Rate/2 : 5*Rate/2] {
		w := 2 * math.Pi * 4 * float64(i) / Rate
		c += float64(v) * float64(v) * math.Cos(w)
		s += float64(v) * float64(v) * math.Sin(w)
	}
	if deep := math.Hypot(c, s) / energy(l, 0.5, 2.5); deep < 0.4 {
		t.Errorf("only %.2f of the tail beats at 4 Hz", deep)
	}
}

// The tail stays down while notes sound and comes up after them.
func TestDuckedMakesWay(t *testing.T) {
	in := append(guitar(2, 110, 146.8, 196, 220), make([]float32, 2*Rate)...)
	l, _ := tailOf("ducked-reverb", in, map[string]float32{"amount": 30})
	if during, after := energy(l, 1, 2), energy(l, 2.3, 3.3); after < 10*during {
		t.Errorf("%.2g while playing, %.2g after", during, after)
	}
}

// The heads of the swarm play where they should.
func TestSwarmHeads(t *testing.T) {
	l, r := tailOf("swarm", click(1), map[string]float32{"time": 400, "smear": 0, "wobble": 0, "feedback": 0, "high": 16000})
	for i, side := range [][]float32{l, r, l, r} {
		want := (i + 1) * Rate / 10
		if at := loudestFrame(side[:want+Rate/20], want-Rate/20); math.Abs(float64(at-want)) > 8 {
			t.Errorf("head %d plays after %d frames, not %d", i+1, at, want)
		}
	}
}

// No knob clicks, not even when it is thrown from one end to the other: a low
// note stays without highs. Shimmer and lofi make highs of their own.
func TestReverbKnobsDoNotClick(t *testing.T) {
	in := make([]float32, 3*Rate)
	for i := range in {
		in[i] = 0.3 * float32(math.Sin(2*math.Pi*200*float64(i)/Rate)*min(1, float64(i)/5000))
	}
	for _, k := range Kinds() {
		if k.Group != "reverb" || k.Files != "" || k.Name == "shimmer" || k.Name == "low-fidelity-reverb" {
			continue
		}
		t.Run(k.Name, func(t *testing.T) {
			t.Parallel()
			for i, param := range k.Params {
				out := play(k.New(), k, in, func(n int, p []float32) {
					p[i] = param.Min
					if n > Rate && n < 2*Rate {
						p[i] = param.Max
					}
				})
				var f [2]signal.StateVariable
				f[0].Tune(5000, 0.54)
				f[1].Tune(5000, 1.31)
				for j, v := range out {
					_, _, high := f[0].Process(v)
					_, _, out[j] = f[1].Process(high)
				}
				if p := peak(out[Rate/2:]); p > 0.01 {
					t.Errorf("%s clicks at %.0f dB", param.Name, 20*math.Log10(p))
				}
			}
		})
	}
}

// Blocks of any length make the same sound, but for what moves.
func TestReverbBlocks(t *testing.T) {
	in := guitar(1, 110, 196)
	for _, k := range Kinds() {
		if k.Group != "reverb" || k.Files != "" {
			continue
		}
		b, p := k.New(), k.Defaults()
		out := append([]float32(nil), in...)
		for n, size := 0, 1; n+size <= len(out); n, size = n+size, size*5%MaxFrames+1 {
			b.Process(out[n:n+size], p, &Context{Tempo: 120})
		}
		whole := play(k.New(), k, in, nil)
		if ratio := rootMeanSquare(out) / rootMeanSquare(whole); ratio < 0.8 || ratio > 1.25 {
			t.Errorf("%s: blocks of odd lengths are %.2f as loud", k.Name, ratio)
		}
	}
}
