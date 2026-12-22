package effect

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	setup("shifter", "fine", map[string]float32{"mix": 100})
	setup("bend", "position", map[string]float32{"auto": 0})
	setup("arpeggio", "rate", map[string]float32{"sync": 0})
	setup("harmony", "key", map[string]float32{"dry": 0, "voice1": 15})
	// voices that reach the notes in which the scales differ
	setup("harmony", "scale", map[string]float32{"dry": 0, "voice1": 14, "voice2": 11, "level1": 100, "level2": 100})
	setup("detune", "left", map[string]float32{"mix": 100, "right": 0, "late": 0, "later": 0})
	setup("detune", "right", map[string]float32{"mix": 100, "left": 0, "late": 0, "later": 0})
	setup("arpeggio", "chord", map[string]float32{"mix": 100, "sync": 0})
	setup("synthesizer", "detune", map[string]float32{"sub-octave": 0, "wave": 3, "sweep": 0})
	setup("twelve", "detune", map[string]float32{"unison": 50, "octave": 0, "spread": 1})
	setup("arpeggio", "pattern", map[string]float32{"mix": 100, "sync": 0, "rate": 14})
	setup("harmony", "voice1", map[string]float32{"dry": 0, "level2": 0})
	setup("harmony", "voice2", map[string]float32{"dry": 0, "level1": 0})
}

// partialsOf returns the frequencies of the overtones of strings, a little
// sharp the higher they are.
func partialsOf(notes ...float64) (all [][]float64) {
	for _, hz := range notes {
		var one []float64
		for k := 1.0; k < 40 && hz*k < 9000; k++ {
			one = append(one, hz*k*math.Sqrt(1+0.00005*k*k))
		}
		all = append(all, one)
	}
	return all
}

// strum plays strings of which every overtone is known.
func strum(seconds float64, notes ...float64) []float32 {
	x := make([]float32, int(seconds*Rate))
	for n, one := range partialsOf(notes...) {
		for i, hz := range one {
			k := float64(i + 1)
			a, fall := 0.5/k*math.Abs(math.Sin(math.Pi*k*0.18)), 0.7+0.25*k
			for j := range x {
				t := float64(j) / Rate
				x[j] += float32(a * math.Exp(-fall*t) * math.Sin(2*math.Pi*hz*t+1.3*k*k+float64(n)) * min(1, t/0.001))
			}
		}
	}
	return x
}

// judge compares strings that a block moved by a ratio with what they should
// be: how much of the sound is not at any partial, in dB, and for the partials
// that stand alone, how far off they are in cents and how much their level
// wobbles over 20 ms, in dB. The strings fade by about 0.3 dB in that time.
func judge(y []float32, ratio float64, notes ...float64) (stray, cents, wobble float64) {
	const n = 16384
	all := partialsOf(notes...)
	wanted := make([]bool, n/2)
	for _, one := range all {
		for _, hz := range one {
			for j := int(hz*ratio/Rate*n) - 4; j <= int(hz*ratio/Rate*n)+5; j++ {
				if j > 0 && j < n/2 {
					wanted[j] = true
				}
			}
		}
	}
	fft, spectrum, frame := signal.NewTransform(n), make([]float32, n), make([]float32, n)
	var good, bad float64
	for at := Rate / 2; at+n <= len(y); at += n / 2 {
		for i := range frame {
			t := 2 * math.Pi * float64(i) / n
			frame[i] = y[at+i] * float32(0.42-0.5*math.Cos(t)+0.08*math.Cos(2*t))
		}
		fft.Forward(spectrum, frame)
		for k := 1; k < n/2; k++ {
			re := k&^3<<1 | k&3
			if e := float64(spectrum[re]*spectrum[re] + spectrum[re+4]*spectrum[re+4]); wanted[k] {
				good += e
			} else {
				bad += e
			}
		}
	}
	var count float64
	for a, one := range all {
		for _, hz := range one[:min(5, len(one))] {
			alone := true
			for b, other := range all {
				for _, h := range other {
					alone = alone && (a == b || math.Abs(h-hz)*ratio > 40)
				}
			}
			if !alone {
				continue
			}
			c, w := followPartial(y[Rate/3:], hz*ratio)
			cents += math.Abs(c)
			wobble += w
			count++
		}
	}
	return 10 * math.Log10(bad/good+1e-12), cents / max(count, 1), wobble / max(count, 1)
}

// followPartial listens to one partial: how far it is from hz in cents, and how much
// its level changes from one 20 ms to the next in dB.
func followPartial(y []float32, hz float64) (cents, wobble float64) {
	var re, im [3]float64
	var before complex128
	var turned, last, sum, count float64
	const a = 2 * math.Pi * 12 / Rate
	for i := range Rate {
		s, c := math.Sincos(2 * math.Pi * hz * float64(i) / Rate)
		c, s = float64(y[i])*c, -float64(y[i])*s
		for z := range re {
			re[z] += a * (c - re[z])
			im[z] += a * (s - im[z])
			c, s = re[z], im[z]
		}
		if i < Rate/5 {
			continue
		}
		now := complex(c, s)
		if before != 0 {
			d := now * complex(real(before), -imag(before))
			turned += math.Atan2(imag(d), real(d))
		}
		before = now
		if i%(Rate/50) == 0 {
			level := 20 * math.Log10(math.Hypot(c, s)+1e-9)
			if last != 0 {
				sum += (level - last) * (level - last)
				count++
			}
			last = level
		}
	}
	return 1200 * math.Log2(1+turned/(2*math.Pi*0.8*hz)), math.Sqrt(sum / count)
}

func TestShifter(t *testing.T) {
	k := Find("shifter")
	for _, c := range []struct {
		name                 string
		stray, cents, wobble float64
		notes                []float64
	}{
		{"note", -40, 1, 0.5, []float64{82.4}},
		{"high note", -30, 1, 0.5, []float64{220}},
		{"fifth", -35, 1, 1, []float64{82.4, 123.5, 164.8}},
		{"E", -25, 6, 1, []float64{82.4, 123.5, 164.8, 207.7, 246.9, 329.6}},
		{"A", -25, 8, 1, []float64{110, 164.8, 220, 277.2}},
		{"minor seventh", -12, 15, 4.5, []float64{98, 146.8, 174.6, 233.1, 293.7}},
	} {
		x := strum(2, c.notes...)
		for _, shift := range []float32{-12, -7, -5, -2, -1, 3, 7, 12, 24} {
			y := playWith(k, k.New(), x, 120, map[string]float32{"shift": shift, "mix": 100, "tone": 16000})
			stray, cents, wobble := judge(y, math.Exp2(float64(shift)/12), c.notes...)
			t.Logf("%-14s %3.0f: %5.1f dB astray, %4.1f cents off, wobbles %.2f dB", c.name, shift, stray, cents, wobble)
			if stray > c.stray && shift <= 12 || cents > c.cents || wobble > c.wobble {
				t.Errorf("%s shifted by %.0f: %.1f dB astray, %.1f cents off, wobbles %.2f dB", c.name, shift, stray, cents, wobble)
			}
		}
	}
}

// A note picked must come through at once.
func TestShifterLatency(t *testing.T) {
	k := Find("shifter")
	x := append(make([]float32, Rate/10), strum(0.5, 110, 164.8, 220)...)
	when := func(y []float32) float64 {
		most := peak(y[:Rate/5])
		for i, v := range y {
			if math.Abs(float64(v)) > 0.2*most {
				return float64(i) * 1000 / Rate
			}
		}
		return math.Inf(1)
	}
	for _, shift := range []float32{-24, -12, -5, -1, 1, 5, 12, 24} {
		y := playWith(k, k.New(), x, 120, map[string]float32{"shift": shift, "mix": 100, "tone": 16000})
		late := when(y) - when(x)
		t.Logf("%3.0f semitones: %.1f ms", shift, late)
		if late > 6 {
			t.Errorf("shifted by %.0f a pick is %.1f ms late", shift, late)
		}
	}
}

func TestPolyoctave(t *testing.T) {
	k := Find("polyphonic-octave")
	for _, notes := range [][]float64{{110}, {82.4, 123.5, 164.8}, {110, 164.8, 220, 277.2}} {
		x := strum(2, notes...)
		for name, ratio := range map[string]float64{"sub-octave": 0.5, "up": 2, "up2": 4} {
			p := map[string]float32{"dry": 0, "sub-octave": 0, "up": 0, "up2": 0}
			p[name] = 50
			stray, cents, wobble := judge(playWith(k, k.New(), x, 120, p), ratio, notes...)
			t.Logf("%s of %v: %.1f dB astray, %.1f cents off, wobbles %.2f dB", name, notes, stray, cents, wobble)
			if stray > -12 || cents > 5 || wobble > 1 {
				t.Errorf("%s of %v: %.1f dB astray, %.1f cents off, wobbles %.2f dB", name, notes, stray, cents, wobble)
			}
		}
	}
}

// The tracker must know each note soon, whatever came before, and stay on it.
func TestTracker(t *testing.T) {
	notes := []float64{41.2, 164.8, 440, 55, 196, 523.3, 82.4, 220, 659.3, 98, 246.9, 880, 110, 293.7, 1046.5, 130.8, 329.6, 146.8, 392}
	var x []float32
	for _, hz := range notes {
		x = append(x, strum(0.5, hz)...)
	}
	tr := newTracker()
	for n, hz := range notes {
		known := 0
		for i := range Rate / 2 {
			tr.next(x[n*Rate/2+i])
			off := math.Abs(1200 * math.Log2(float64(tr.hz)/hz))
			if off < 25 && known == 0 {
				known = i
			}
			if known > 0 && off > 25 || i > Rate/10 && off > 12 {
				t.Fatalf("%.1f Hz: %.0f cents off after %d ms", hz, off, i*1000/Rate)
			}
		}
		if ms := float64(known) * 1000 / Rate; known == 0 || ms > 12+2200/hz {
			t.Errorf("%.1f Hz: known after %.0f ms", hz, ms)
		}
	}
}

func TestHarmonize(t *testing.T) {
	major, minor, pentatonic := &scaleSteps[0], &scaleSteps[1], &scaleSteps[5]
	for _, c := range []struct {
		note, key int
		scale     *[7]int
		steps     int
		want      float32
	}{
		{60, 0, major, 2, 4}, {62, 0, major, 2, 3}, {71, 0, major, 2, 3}, {60, 0, major, -2, -3},
		{60, 0, major, 7, 12}, {60, 0, major, -7, -12}, {57, 9, minor, 2, 3}, {61, 0, major, 2, 3},
		{60, 0, pentatonic, 2, 4}, {64, 0, major, keyNote, -4}, {52, 7, major, 4, 7},
	} {
		if got := harmonize(c.note, c.key, c.scale, c.steps); got != c.want {
			t.Errorf("note %d in key %d, %d steps: %v semitones, not %v", c.note, c.key, c.steps, got, c.want)
		}
	}
}

// A third above A in C major is a C, and above B a D.
func TestHarmonyPlaysInKey(t *testing.T) {
	k := Find("harmony")
	for hz, want := range map[float64]float64{220: 1.1892, 246.94: 1.1892, 261.63: 1.2599} {
		y := playWith(k, k.New(), strum(2, hz), 120, map[string]float32{"dry": 0, "level2": 0})
		if _, cents, wobble := judge(y, want, hz); cents > 12 || wobble > 0.6 {
			t.Errorf("above %.0f Hz: %.1f cents off, wobbles %.2f dB", hz, cents, wobble)
		}
	}
}

func TestSynth(t *testing.T) {
	k := Find("synthesizer")
	hiss := guitar(1, 110)
	for i := range hiss {
		hiss[i] *= 0.002
	}
	if p := peak(play(k.New(), k, hiss, nil)); p != 0 {
		t.Errorf("it plays at %.0f dB when nobody does", 20*math.Log10(p))
	}
	for _, hz := range []float64{82.4, 220, 659.3} {
		y := playWith(k, k.New(), strum(2, hz), 120, map[string]float32{"wave": 3, "sub-octave": 0, "detune": 0})
		if cents, _ := followPartial(y[Rate/3:], hz); math.Abs(cents) > 6 {
			t.Errorf("at %.1f Hz it is %.1f cents off", hz, cents)
		}
	}
}

// The doubler plays something else on each side, and both together must not
// cancel.
func TestDetuneSides(t *testing.T) {
	k := Find("detune")
	l := strum(2, 110, 164.8, 220)
	r, alone := append([]float32(nil), l...), rootMeanSquare(l)
	b := k.New().(Stereo)
	for i := 0; i+64 <= len(l); i += 64 {
		b.ProcessStereo(l[i:i+64], r[i:i+64], k.Defaults(), &Context{})
	}
	var alike [1]float32
	if likeness(alike[:], l, append(make([]float32, 17), r...), 1); alike[0] > 0.95 {
		t.Error("both sides sound alike")
	}
	for i := range l {
		l[i] = 0.5 * (l[i] + r[i])
	}
	if db := 20 * math.Log10(rootMeanSquare(l)/alone); db < -3 || db > 3 {
		t.Errorf("in mono it is %.1f dB louder", db)
	}
}

// Neither a new note nor a new chord may click.
func TestPicksDoNotClick(t *testing.T) {
	x := append(strum(0.7, 220), strum(0.7, 247)...)
	for i := range x[:1000] { // without the click of the pick itself
		x[i] *= float32(i) / 1000
		x[Rate*7/10+i] *= float32(i) / 1000
		x[Rate*7/10-1000+i] *= 1 - float32(i)/1000
	}
	for kind, p := range map[string]map[string]float32{
		"synthesizer": {"wave": 3, "sub-octave": 0, "sweep": 0, "cutoff": 8000},
		"freeze":      {"dry": 0, "pad": 50, "attack": 50, "release": 20, "tone": 1000},
	} {
		y := playWith(Find(kind), Find(kind).New(), x, 120, p)
		if s := step(y, Rate*6/10) + step(y, Rate*7/10) + step(y, Rate*8/10); s/3 > 1.6*step(y, Rate*4/10) {
			t.Errorf("%s: steps of %.4f around a pick, against %.4f", kind, s/3, step(y, Rate*4/10))
		}
	}
}

func TestFreezeHolds(t *testing.T) {
	k := Find("freeze")
	notes := []float64{110, 164.8, 220, 277.2}
	x := append(strum(1, notes...), make([]float32, 20*Rate)...)
	y := playWith(k, k.New(), x, 120, map[string]float32{"hold": 1, "motion": 0, "tone": 5000})
	late := y[len(y)-3*Rate:]
	if a, b := rootMeanSquare(y[3*Rate:6*Rate]), rootMeanSquare(late); b < 0.01 || math.Abs(20*math.Log10(a/b)) > 0.2 {
		t.Errorf("held at %.3f, then at %.3f", a, b)
	}
	if stray, cents, wobble := judge(late, 1, notes...); stray > -30 || cents > 3 || wobble > 0.3 {
		t.Errorf("%.1f dB astray, %.1f cents off, wobbles %.2f dB", stray, cents, wobble)
	}
}

func TestArpeggioKeepsTime(t *testing.T) {
	k := Find("arpeggio")
	// eighths at 120 are 250 ms: C, E, G and C
	y := playWith(k, k.New(), strum(3, 261.63), 120, map[string]float32{"sync": 8, "mix": 100, "gate": 100})
	for i, semitones := range []float64{0, 4, 7, 12, 0, 4} {
		x := y[i*Rate/4+Rate/20 : (i+1)*Rate/4-Rate/100]
		period := Rate / (261.63 * math.Exp2(semitones/12))
		if s := selfSimilarity(x, int(math.Round(period))); s < 0.9 {
			t.Errorf("step %d is like itself %.2f a period of %.0f semitones later", i, s, semitones)
		}
	}
}

// No knob of a kind for pitch may click when it is turned at once from end to
// end: the steps from a frame to the next stay as they are at either end.
func TestPitchKnobsDoNotClick(t *testing.T) {
	in := strum(1, 110, 164.8, 220)
	for _, k := range Kinds() {
		if k.Group != "pitch" {
			continue
		}
		for i, param := range k.Params {
			run := func(at int) []float32 {
				return play(k.New(), k, in, func(n int, p []float32) {
					for name, v := range setups[k.Name+"."+param.Name] {
						p[k.index(name)] = v
					}
					p[i] = param.Min
					if n >= at {
						p[i] = param.Max
					}
				})
			}
			const at = Rate / 2 / 64 * 64
			before, after := step(run(len(in)), at), step(run(0), at)
			if turned := step(run(at), at); turned > 1.5*max(before, after)+0.003 {
				t.Errorf("%s: turning %s makes a step of %.3f, against %.3f and %.3f", k.Name, param.Name, turned, before, after)
			}
		}
	}
}

// Nothing may run at a rate of its own for each size of a block. The knobs turn
// at the same frame in all of these.
func TestPitchInSmallBlocks(t *testing.T) {
	in := strum(1.5, 110, 164.8, 220)
	for _, k := range Kinds() {
		if k.Group != "pitch" {
			continue
		}
		run := func(size int) picture {
			b, x, p := k.New(), append([]float32(nil), in...), k.Defaults()
			for i := 0; i+size <= len(x); i += size {
				if i >= Rate/2 { // knobs glide, in the same time
					for j, param := range k.Params {
						if len(param.Choices) == 0 {
							p[j] = param.Min + 0.7*(param.Max-param.Min)
						}
					}
				}
				b.Process(x[i:i+size], p, &Context{Tempo: 120})
			}
			if m := peak(x); m > 16 {
				t.Errorf("%s in blocks of %d reaches %.1f", k.Name, size, m)
			}
			return listen(x)
		}
		want := run(64)
		for _, size := range []int{32, 16} {
			d := apart(want, run(size))
			t.Logf("%-10s blocks of %3d: %.2f dB from 64", k.Name, size, d)
			if d > 0.1 {
				t.Errorf("%s in blocks of %d is %.1f dB from blocks of 64", k.Name, size, d)
			}
		}
	}
}
