package effect

import (
	"math"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	setup("shifter", "feedback", map[string]float32{"delay": 150})
	setup("shifter", "second", map[string]float32{"level": 100})
	setup("bend", "position", map[string]float32{"auto": 0, "toe": 12})
	setup("bend", "auto", map[string]float32{"heel": 0, "toe": 12, "glide": 350})
	setup("bend", "mix", map[string]float32{"heel": 12})
	setup("arpeggio", "rate", map[string]float32{"sync": 0})
	setup("harmony", "key", map[string]float32{"dry": 0, "voice1": 15})
	// voices that reach the notes in which the scales differ
	setup("harmony", "scale", map[string]float32{"dry": 0, "key": 4, "voice1": 13, "voice2": 12, "level1": 100, "level2": 100})
	setup("harmony", "level2", map[string]float32{"dry": 40})
	setup("polyphonic-octave", "attack", map[string]float32{"dry": 0})
	setup("detune", "left", map[string]float32{"mix": 100, "right": 0, "late": 0, "later": 0})
	setup("detune", "right", map[string]float32{"mix": 100, "left": 0, "late": 0, "later": 0})
	setup("detune", "late", map[string]float32{"mix": 100})
	setup("detune", "later", map[string]float32{"mix": 100})
	setup("arpeggio", "chord", map[string]float32{"mix": 100, "sync": 0})
	setup("synthesizer", "detune", map[string]float32{"sub-octave": 0, "wave": 3, "sweep": 0})
	setup("twelve", "detune", map[string]float32{"spread": 1})
	setup("arpeggio", "pattern", map[string]float32{"mix": 100, "sync": 0, "rate": 14})
	setup("harmony", "voice1", map[string]float32{"dry": 0, "level2": 0})
	setup("harmony", "voice2", map[string]float32{"dry": 0, "level1": 0})
}

// partialsOf returns the frequencies of the overtones of strings, a little
// sharp the higher they are.
func partialsOf(notes ...float64) (all [][]float64) {
	for _, frequency := range notes {
		var one []float64
		for k := 1.0; k < 40 && frequency*k < 9000; k++ {
			one = append(one, frequency*k*math.Sqrt(1+0.00005*k*k))
		}
		all = append(all, one)
	}
	return all
}

// strum plays strings of which every overtone is known.
func strum(seconds float64, notes ...float64) []float32 {
	samples := make([]float32, int(seconds*Rate))
	for n, one := range partialsOf(notes...) {
		for i, frequency := range one {
			k := float64(i + 1)
			a, fall := 0.5/k*math.Abs(math.Sin(math.Pi*k*0.18)), 0.7+0.25*k
			for j := range samples {
				t := float64(j) / Rate
				samples[j] += float32(a * math.Exp(-fall*t) * math.Sin(2*math.Pi*frequency*t+1.3*k*k+float64(n)) * min(1, t/0.001))
			}
		}
	}
	return samples
}

// judge compares strings that a block moved by a ratio with what they should
// be: how much of the sound is not at any partial, in dB, and for the partials
// that stand alone, how far off they are in cents and how much their level
// wobbles over 20 ms, in dB. The strings fade by about 0.3 dB in that time.
func judge(output []float32, ratio float64, notes ...float64) (stray, cents, wobble float64) {
	const size = 16384
	all := partialsOf(notes...)
	wanted := make([]bool, size/2)
	for _, one := range all {
		for _, frequency := range one {
			for j := int(frequency*ratio/Rate*size) - 4; j <= int(frequency*ratio/Rate*size)+5; j++ {
				if j > 0 && j < size/2 {
					wanted[j] = true
				}
			}
		}
	}
	transform, spectrum, frame := signal.NewTransform(size), make([]float32, size), make([]float32, size)
	var good, bad float64
	for at := Rate / 2; at+size <= len(output); at += size / 2 {
		for i := range frame {
			t := 2 * math.Pi * float64(i) / size
			frame[i] = output[at+i] * float32(0.42-0.5*math.Cos(t)+0.08*math.Cos(2*t))
		}
		transform.Forward(spectrum, frame)
		for k := 1; k < size/2; k++ {
			real := k&^3<<1 | k&3
			if e := float64(spectrum[real]*spectrum[real] + spectrum[real+4]*spectrum[real+4]); wanted[k] {
				good += e
			} else {
				bad += e
			}
		}
	}
	var heard float64
	for first, one := range all {
		for _, frequency := range one[:min(5, len(one))] {
			alone := true
			for b, other := range all {
				for _, h := range other {
					alone = alone && (first == b || math.Abs(h-frequency)*ratio > 40)
				}
			}
			if !alone {
				continue
			}
			c, w := followPartial(output[Rate/3:], frequency*ratio)
			cents += math.Abs(c)
			wobble += w
			heard++
		}
	}
	return 10 * math.Log10(bad/good+1e-12), cents / max(heard, 1), wobble / max(heard, 1)
}

// followPartial listens to one partial: how far it is from where it should be,
// in cents, and how much its level changes from one 20 ms to the next in dB.
func followPartial(output []float32, frequency float64) (cents, wobble float64) {
	var cosines, sines [3]float64
	var before complex128
	var turned, last, sum, count float64
	const pace = 2 * math.Pi * 12 / Rate
	for i := range Rate {
		sine, cosine := math.Sincos(2 * math.Pi * frequency * float64(i) / Rate)
		cosine, sine = float64(output[i])*cosine, -float64(output[i])*sine
		for z := range cosines {
			cosines[z] += pace * (cosine - cosines[z])
			sines[z] += pace * (sine - sines[z])
			cosine, sine = cosines[z], sines[z]
		}
		if i < Rate/5 {
			continue
		}
		now := complex(cosine, sine)
		if before != 0 {
			d := now * complex(real(before), -imag(before))
			turned += math.Atan2(imag(d), real(d))
		}
		before = now
		if i%(Rate/50) == 0 {
			level := 20 * math.Log10(math.Hypot(cosine, sine)+1e-9)
			if last != 0 {
				sum += (level - last) * (level - last)
				count++
			}
			last = level
		}
	}
	return 1200 * math.Log2(1+turned/(2*math.Pi*0.8*frequency)), math.Sqrt(sum / count)
}

func TestShifter(t *testing.T) {
	kind := Find("shifter")
	for _, test := range []struct {
		name                 string
		stray, cents, wobble float64
		notes                []float64
	}{
		{"note", -40, 1, 0.5, []float64{82.4}},
		{"high note", -40, 1, 0.5, []float64{220}},
		{"fifth", -38, 1, 0.5, []float64{82.4, 123.5, 164.8}},
		{"E", -33, 1, 0.5, []float64{82.4, 123.5, 164.8, 207.7, 246.9, 329.6}},
		{"A", -33, 1, 0.5, []float64{110, 164.8, 220, 277.2}},
		{"minor seventh", -29, 6, 0.8, []float64{98, 146.8, 174.6, 233.1, 293.7}},
	} {
		samples := strum(2, test.notes...)
		for _, shift := range []float32{-12, -7, -5, -2, -1, 3, 7, 12, 24} {
			output := playWith(kind, kind.New(), samples, 120, map[string]float32{"shift": shift, "mix": 100, "tone": 16000})
			stray, cents, wobble := judge(output, math.Exp2(float64(shift)/12), test.notes...)
			t.Logf("%-14s %3.0f: %5.1f dB astray, %4.1f cents off, wobbles %.2f dB", test.name, shift, stray, cents, wobble)
			if (stray > test.stray || wobble > test.wobble) && shift <= 12 || cents > test.cents {
				t.Errorf("%s shifted by %.0f: %.1f dB astray, %.1f cents off, wobbles %.2f dB", test.name, shift, stray, cents, wobble)
			}
		}
	}
}

// A note picked must come through at once.
func TestShifterLatency(t *testing.T) {
	kind := Find("shifter")
	samples := append(make([]float32, Rate/10), strum(0.5, 110, 164.8, 220)...)
	when := func(output []float32) float64 {
		most := peak(output[:Rate/5])
		for i, v := range output {
			if math.Abs(float64(v)) > 0.2*most {
				return float64(i) * 1000 / Rate
			}
		}
		return math.Inf(1)
	}
	for _, shift := range []float32{-24, -12, -5, -1, 1, 5, 12, 24} {
		output := playWith(kind, kind.New(), samples, 120, map[string]float32{"shift": shift, "mix": 100, "tone": 16000})
		late := when(output) - when(samples)
		t.Logf("%3.0f semitones: %.1f ms", shift, late)
		if late > 6 {
			t.Errorf("shifted by %.0f a pick is %.1f ms late", shift, late)
		}
	}
}

func TestPolyphonicOctave(t *testing.T) {
	kind := Find("polyphonic-octave")
	for _, notes := range [][]float64{{110}, {82.4, 123.5, 164.8}, {110, 164.8, 220, 277.2}} {
		samples := strum(2, notes...)
		for name, ratio := range map[string]float64{"sub-octave": 0.5, "up": 2, "up2": 4} {
			settings := map[string]float32{"dry": 0, "sub-octave": 0, "up": 0, "up2": 0}
			settings[name] = 50
			stray, cents, wobble := judge(playWith(kind, kind.New(), samples, 120, settings), ratio, notes...)
			t.Logf("%s of %v: %.1f dB astray, %.1f cents off, wobbles %.2f dB", name, notes, stray, cents, wobble)
			if stray > -34 || cents > 1 || wobble > 0.5 {
				t.Errorf("%s of %v: %.1f dB astray, %.1f cents off, wobbles %.2f dB", name, notes, stray, cents, wobble)
			}
		}
	}
}

// The tracker must know each note soon, whatever came before, and stay on it.
func TestTracker(t *testing.T) {
	notes := []float64{41.2, 164.8, 440, 55, 196, 523.3, 82.4, 220, 659.3, 98, 246.9, 880, 110, 293.7, 1046.5, 130.8, 329.6, 146.8, 392}
	var samples []float32
	for _, frequency := range notes {
		samples = append(samples, strum(0.5, frequency)...)
	}
	tracker := newTracker()
	for n, frequency := range notes {
		known := 0
		for i := range Rate / 2 {
			tracker.next(samples[n*Rate/2+i])
			off := math.Abs(1200 * math.Log2(float64(tracker.frequency)/frequency))
			if off < 25 && known == 0 {
				known = i
			}
			if known > 0 && off > 25 || i > Rate/10 && off > 12 {
				t.Fatalf("%.1f Hz: %.0f cents off after %d ms", frequency, off, i*1000/Rate)
			}
		}
		if milliseconds := float64(known) * 1000 / Rate; known == 0 || milliseconds > 12+2200/frequency {
			t.Errorf("%.1f Hz: known after %.0f ms", frequency, milliseconds)
		}
	}
}

// Under a chord the melody is its lowest string, not what the strings have in
// common, an octave or more below.
func TestMelodyOfChords(t *testing.T) {
	for _, notes := range [][]float64{
		{82.4, 123.5, 164.8, 207.7, 246.9, 329.6}, {110, 164.8, 220, 277.2, 329.6}, {110, 164.8, 220, 261.6, 329.6},
		{82.4, 123.5, 164.8}, {98, 146.8, 196, 246.9}, {130.8, 164.8, 196, 261.6, 329.6}, {146.8, 220, 293.7, 370},
	} {
		melody, picks := newMelody(), picks{}
		for i, v := range append(make([]float32, Rate/10), strum(1.5, notes...)...) {
			picks.next(v)
			melody.next(v, picks.onsets)
			if off := 1200 * math.Log2(float64(melody.note)/notes[0]); i > Rate/5 && math.Abs(off) > 40 {
				t.Errorf("%.0f Hz and above: %.0f cents off after %d ms", notes[0], off, i*1000/Rate-100)
				break
			}
		}
	}
}

// A bent string is followed all the way.
func TestMelodyOfBends(t *testing.T) {
	for _, frequency := range []float64{110, 196, 392} {
		melody, picks, phase := newMelody(), picks{}, 0.0
		for i := range Rate {
			at := float64(i) / Rate
			now := frequency * math.Exp2((1-math.Cos(2*math.Pi*2.5*at))/12)
			phase += now / Rate
			var v float64
			for k := 1.0; k < 9; k++ {
				v += 0.1 / k * math.Sin(2*math.Pi*k*phase+k*k)
			}
			picks.next(float32(v))
			melody.next(float32(v), picks.onsets)
			if off := 1200 * math.Log2(float64(melody.note)/now); at > 0.05 && math.Abs(off) > 40 {
				t.Errorf("%.0f Hz: %.0f cents off after %.0f ms", frequency, off, 1000*at)
				break
			}
		}
	}
}

func TestHarmonize(t *testing.T) {
	major, minor, pentatonic := &scaleSteps[0], &scaleSteps[1], &scaleSteps[5]
	for _, test := range []struct {
		note, key int
		scale     *[7]int
		steps     int
		want      float32
	}{
		{60, 0, major, 2, 4}, {62, 0, major, 2, 3}, {71, 0, major, 2, 3}, {60, 0, major, -2, -3},
		{60, 0, major, 7, 12}, {60, 0, major, -7, -12}, {57, 9, minor, 2, 3}, {61, 0, major, 2, 3},
		{60, 0, pentatonic, 2, 4}, {64, 0, major, keyNote, -4}, {52, 7, major, 4, 7},
	} {
		if got := harmonize(test.note, test.key, test.scale, test.steps); got != test.want {
			t.Errorf("note %d in key %d, %d steps: %v semitones, not %v", test.note, test.key, test.steps, got, test.want)
		}
	}
}

// A third above A in C major is a C, and above B a D.
func TestHarmonyPlaysInKey(t *testing.T) {
	kind := Find("harmony")
	for frequency, want := range map[float64]float64{220: 1.1892, 246.94: 1.1892, 261.63: 1.2599} {
		output := playWith(kind, kind.New(), strum(2, frequency), 120, map[string]float32{"dry": 0, "level2": 0})
		if _, cents, wobble := judge(output, want, frequency); cents > 12 || wobble > 0.6 {
			t.Errorf("above %.0f Hz: %.1f cents off, wobbles %.2f dB", frequency, cents, wobble)
		}
	}
}

func TestSynthesizer(t *testing.T) {
	kind := Find("synthesizer")
	hiss := guitar(1, 110)
	for i := range hiss {
		hiss[i] *= 0.002
	}
	if p := peak(play(kind.New(), kind, hiss, nil)); p != 0 {
		t.Errorf("it plays at %.0f dB when nobody does", 20*math.Log10(p))
	}
	for _, frequency := range []float64{82.4, 220, 659.3} {
		output := playWith(kind, kind.New(), strum(2, frequency), 120, map[string]float32{"wave": 3, "sub-octave": 0, "detune": 0})
		if cents, _ := followPartial(output[Rate/3:], frequency); math.Abs(cents) > 6 {
			t.Errorf("at %.1f Hz it is %.1f cents off", frequency, cents)
		}
	}
}

// The doubler plays something else on each side, and both together must not
// cancel.
func TestDetuneSides(t *testing.T) {
	kind := Find("detune")
	left := strum(2, 110, 164.8, 220)
	right, alone := append([]float32(nil), left...), rootMeanSquare(left)
	stereo := kind.New().(Stereo)
	for i := 0; i+64 <= len(left); i += 64 {
		stereo.ProcessStereo(left[i:i+64], right[i:i+64], kind.Defaults(), &Context{})
	}
	var alike [1]float32
	if likeness(alike[:], left, append(make([]float32, 17), right...), 1); alike[0] > 0.95 {
		t.Error("both sides sound alike")
	}
	for i := range left {
		left[i] = 0.5 * (left[i] + right[i])
	}
	if decibels := 20 * math.Log10(rootMeanSquare(left)/alone); decibels < -3 || decibels > 3 {
		t.Errorf("in mono it is %.1f dB louder", decibels)
	}
}

// distorted is a guitar with all the overtones that a drive gives it.
func distorted(seconds float64) (samples []float32) {
	for len(samples) < int(seconds*Rate) {
		for _, root := range []float64{110, 147, 98, 131} {
			samples = append(samples, strum(0.5, root, 1.5*root, 2*root)...)
		}
	}
	for i, v := range samples {
		samples[i] = 0.1 * signal.Tanh(30*v)
	}
	return samples
}

// More players make a distorted guitar neither shrill nor much louder, and three
// doublers in a row do not clip a clean one.
func TestDetuneKeepsTheTone(t *testing.T) {
	kind := Find("detune")
	in := distorted(4)
	left, right := both(kind.New(), kind, in, in, nil)
	if p := max(peak(left), peak(right)); p > 0.89 {
		t.Errorf("it peaks at %.2f", p)
	}
	for side, out := range map[string][]float32{"left": left, "right": right} {
		if d := 20 * math.Log10(rootMeanSquare(out)/rootMeanSquare(in)); d < -1.5 || d > 3 {
			t.Errorf("%s: %+.1f dB louder", side, d)
		}
		for frequency := 125.0; frequency < 6000; frequency *= 2 {
			if d := 20 * math.Log10(rootMeanSquare(around(out, frequency, 1.4))/rootMeanSquare(around(in, frequency, 1.4))); d < -3 || d > 3 {
				t.Errorf("%s: %+.1f dB around %.0f Hz", side, d, frequency)
			}
		}
	}
	left = guitar(3, 110, 164.8, 220)
	for i := range left {
		left[i] *= 0.35 / float32(peak(left))
	}
	right = slices.Clone(left)
	for range 3 {
		left, right = both(kind.New(), kind, left, right, nil)
	}
	if p := max(peak(left), peak(right)); p > 0.89 {
		t.Errorf("three in a row peak at %.2f", p)
	}
}

// What lifts a string that fades must not lift the hiss between the phrases.
func TestPitchLeavesTheHiss(t *testing.T) {
	hiss := dice(3)
	noise := make([]float32, 4*Rate)
	for i := range noise {
		noise[i] = 5e-4 * hiss.next()
	}
	in := slices.Clone(noise)
	for i, v := range strum(1, 110, 164.8, 220) {
		in[i] += v
	}
	for _, name := range []string{"twelve", "harmony", "detune"} {
		out := playWith(Find(name), Find(name).New(), in, 120, nil)
		if d := 20 * math.Log10(rootMeanSquare(out[3*Rate:])/rootMeanSquare(noise[3*Rate:])); d > 6 {
			t.Errorf("%s: the hiss is %.1f dB louder", name, d)
		}
	}
}

// Neither a new note nor a new chord may click.
func TestPicksDoNotClick(t *testing.T) {
	samples := append(strum(0.7, 220), strum(0.7, 247)...)
	for i := range samples[:1000] { // without the click of the pick itself
		samples[i] *= float32(i) / 1000
		samples[Rate*7/10+i] *= float32(i) / 1000
		samples[Rate*7/10-1000+i] *= 1 - float32(i)/1000
	}
	for kind, settings := range map[string]map[string]float32{
		"synthesizer": {"wave": 3, "sub-octave": 0, "sweep": 0, "cutoff": 8000},
		"freeze":      {"dry": 0, "pad": 50, "attack": 80, "release": 100, "tone": 1000},
	} {
		output := playWith(Find(kind), Find(kind).New(), samples, 120, settings)
		if s := step(output, Rate*6/10) + step(output, Rate*7/10) + step(output, Rate*8/10); s/3 > 1.6*step(output, Rate*4/10) {
			t.Errorf("%s: steps of %.4f around a pick, against %.4f", kind, s/3, step(output, Rate*4/10))
		}
	}
}

func TestFreezeHolds(t *testing.T) {
	kind := Find("freeze")
	notes := []float64{110, 164.8, 220, 277.2}
	samples := append(strum(1, notes...), make([]float32, 20*Rate)...)
	output := playWith(kind, kind.New(), samples, 120, map[string]float32{"hold": 1, "motion": 0, "tone": 5000})
	late := output[len(output)-3*Rate:]
	if a, b := rootMeanSquare(output[3*Rate:6*Rate]), rootMeanSquare(late); b < 0.01 || math.Abs(20*math.Log10(a/b)) > 0.2 {
		t.Errorf("held at %.3f, then at %.3f", a, b)
	}
	if stray, cents, wobble := judge(late, 1, notes...); stray > -30 || cents > 3 || wobble > 0.3 {
		t.Errorf("%.1f dB astray, %.1f cents off, wobbles %.2f dB", stray, cents, wobble)
	}
}

// A hand that mutes the strings with a thump leaves the chord standing; the next chord
// takes its place.
func TestFreezeOutlivesTheHand(t *testing.T) {
	kind := Find("freeze")
	chord := []float64{110, 164.8, 220, 277.2}
	samples := append(strum(2, chord...), make([]float32, 6*Rate)...)
	for i := range Rate / 20 {
		at := float64(i) / Rate
		samples[2*Rate-Rate/20+i] *= 1 - float32(i)/(Rate/20)
		samples[2*Rate+i] += float32(0.1 * math.Sin(2*math.Pi*95*at) * math.Exp(-at/0.012))
	}
	samples = append(samples, strum(2, 98, 146.8, 196, 246.9)...)
	output := playWith(kind, kind.New(), samples, 120, map[string]float32{"dry": 0, "motion": 0})
	before := rootMeanSquare(output[Rate*3/2 : 2*Rate])
	for second := 2; second < 8; second++ {
		if decibels := 20 * math.Log10(rootMeanSquare(output[second*Rate:(second+1)*Rate])/before); math.Abs(decibels) > 2.5 {
			t.Errorf("%d s after the hand it is at %.1f dB", second-2, decibels)
		}
	}
	level := func(from int, frequency float64) float64 {
		var cosine, sine float64
		for i, v := range output[from : from+Rate/2] {
			s, c := math.Sincos(2 * math.Pi * frequency * float64(i) / Rate)
			cosine, sine = cosine+float64(v)*c, sine+float64(v)*s
		}
		return math.Hypot(cosine, sine)
	}
	if first, second := level(7*Rate, 110), level(19*Rate/2, 110); second > 0.1*first {
		t.Errorf("the old chord stays under the new one: %.2f of it", second/first)
	}
	if note := level(19*Rate/2, 98); note < 0.3*level(7*Rate, 110) {
		t.Error("the new chord does not take its place")
	}
}

func TestArpeggioKeepsTime(t *testing.T) {
	kind := Find("arpeggio")
	// eighths at 120 are 250 ms: C, E, G and C
	output := playWith(kind, kind.New(), strum(3, 261.63), 120, map[string]float32{"chord": 1, "range": 0, "sync": 8, "mix": 100, "gate": 100})
	for i, semitones := range []float64{0, 4, 7, 12, 0, 4} {
		samples := output[i*Rate/4+Rate/20 : (i+1)*Rate/4-Rate/100]
		period := Rate / (261.63 * math.Exp2(semitones/12))
		if s := selfSimilarity(samples, int(math.Round(period))); s < 0.9 {
			t.Errorf("step %d is like itself %.2f a period of %.0f semitones later", i, s, semitones)
		}
	}
}

// No knob of a kind for pitch may click when it is turned at once from end to
// end: the steps from a frame to the next stay as they are at either end.
func TestPitchKnobsDoNotClick(t *testing.T) {
	in := strum(1, 110, 164.8, 220)
	for _, kind := range Kinds() {
		if kind.Group != "pitch" {
			continue
		}
		for i, parameter := range kind.Parameters {
			run := func(at int) []float32 {
				return play(kind.New(), kind, in, func(frame int, knobs []float32) {
					for name, v := range setups[kind.Name+"."+parameter.Name] {
						knobs[kind.index(name)] = v
					}
					knobs[i] = parameter.Min
					if frame >= at {
						knobs[i] = parameter.Max
					}
				})
			}
			const at = Rate / 2 / 64 * 64
			before, after := step(run(len(in)), at), step(run(0), at)
			if turned := step(run(at), at); turned > 1.5*max(before, after)+0.003 {
				t.Errorf("%s: turning %s makes a step of %.3f, against %.3f and %.3f", kind.Name, parameter.Name, turned, before, after)
			}
		}
	}
}

// Nothing may run at a rate of its own for each size of a block. The knobs turn
// at the same frame in all of these.
func TestPitchInSmallBlocks(t *testing.T) {
	in := strum(1.5, 110, 164.8, 220)
	for _, kind := range Kinds() {
		if kind.Group != "pitch" {
			continue
		}
		run := func(size int) picture {
			block, samples, knobs := kind.New(), append([]float32(nil), in...), kind.Defaults()
			for i := 0; i+size <= len(samples); i += size {
				if i >= Rate/2 { // knobs glide, in the same time
					for j, parameter := range kind.Parameters {
						if len(parameter.Choices) == 0 {
							knobs[j] = parameter.Min + 0.7*(parameter.Max-parameter.Min)
						}
					}
				}
				block.Process(samples[i:i+size], knobs, &Context{Tempo: 120})
			}
			if m := peak(samples); m > 16 {
				t.Errorf("%s in blocks of %d reaches %.1f", kind.Name, size, m)
			}
			return listen(samples)
		}
		want := run(64)
		for _, size := range []int{32, 16} {
			d := apart(want, run(size))
			t.Logf("%-10s blocks of %3d: %.2f dB from 64", kind.Name, size, d)
			if d > 0.1 {
				t.Errorf("%s in blocks of %d is %.1f dB from blocks of 64", kind.Name, size, d)
			}
		}
	}
}
