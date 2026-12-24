package effect

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	setup("pulse-reverb", "rate", map[string]float32{"sync": 0})
	setup("pulse-reverb", "shape", map[string]float32{"depth": 100})
	setup("shimmer", "interval", map[string]float32{"shimmer": 60})
}

// tailOf returns both sides of what a reverb alone makes of a sound.
func tailOf(name string, in []float32, set map[string]float32) (left, right []float32) {
	kind := Find(name)
	stereo, knobs := kind.New().(Stereo), kind.Defaults()
	knobs[kind.index("mix")] = 100
	for knob, v := range set {
		knobs[kind.index(knob)] = v
	}
	left, right = append(left, in...), append(right, in...)
	for n := 0; n+Frames <= len(left); n += Frames {
		stereo.ProcessStereo(left[n:n+Frames], right[n:n+Frames], knobs, &Context{Tempo: 120})
	}
	numbers(left, right)
	return left, right
}

// click is one frame, and silence after it.
func click(seconds float64) []float32 {
	samples := make([]float32, int(seconds*Rate))
	samples[0] = 0.5
	return samples
}

func energy(samples []float32, from, to float64) (sum float64) {
	for _, v := range samples[int(from*Rate):int(to*Rate)] {
		sum += float64(v) * float64(v)
	}
	return number(sum)
}

// around returns what a sound has near a frequency.
func around(samples []float32, frequency, quality float64) []float32 {
	var filters [2]signal.StateVariable
	filters[0].Tune(float32(frequency), float32(quality))
	filters[1].Tune(float32(frequency), float32(quality))
	output := make([]float32, len(samples))
	for i, v := range samples {
		_, band, _ := filters[0].Process(v / float32(quality))
		_, output[i], _ = filters[1].Process(band / float32(quality))
	}
	return output
}

// middle is the time around which half of the energy lies, in seconds.
func middle(samples []float32) float64 {
	half, sum := energy(samples, 0, float64(len(samples))/Rate)/2, 0.0
	for i, v := range samples {
		if sum += float64(v) * float64(v); sum > half {
			return float64(i) / Rate
		}
	}
	return 0
}

// reverbTime measures how long a response takes to fall by 60 dB, from the fall
// between -5 and -35 dB of what is left of its energy (Schroeder).
func reverbTime(samples []float32) float64 {
	left := make([]float64, len(samples)+1)
	for i := len(samples) - 1; i >= 0; i-- {
		left[i] = left[i+1] + float64(samples[i])*float64(samples[i])
	}
	at := func(decibels float64) int {
		i := 0
		for i < len(samples) && 10*math.Log10(left[i]/left[0]) > decibels {
			i++
		}
		return i
	}
	return 2 * float64(at(-35)-at(-5)) / Rate
}

func rootMeanSquare(samples []float32) float64 {
	return math.Sqrt(energy(samples, 0, float64(len(samples))/Rate) / float64(len(samples)))
}

// knobsOf returns the knobs of a set that a kind has.
func knobsOf(kind *Kind, set map[string]float32) map[string]float32 {
	has := map[string]float32{}
	for name, v := range set {
		if knobIndex(kind, name) >= 0 {
			has[name] = v
		}
	}
	return has
}

func TestReverbDecay(t *testing.T) {
	plain := map[string]float32{"damping": 0, "modulation": 0, "bass": 1, "low": 30, "high": 16000, "depth": 0,
		"shimmer": 0, "flutter": 0, "walls": 100, "balance": 100, "slap": 0, "again": 0, "tiles": 100, "rise": 0.1, "amount": 0}
	for _, kind := range Kinds() {
		at := knobIndex(kind, "decay")
		if kind.Group != "reverb" || at < 0 || kind.Parameters[at].Unit != "s" || odd[kind.Name+".decay"] != "" || kind.Files != "" {
			continue
		}
		name := kind.Name
		for _, decay := range []float32{0.7, 2, 6} {
			if decay < kind.Parameters[at].Min || decay > kind.Parameters[at].Max {
				continue
			}
			set := knobsOf(kind, plain)
			set["decay"] = decay
			left, _ := tailOf(name, click(3*float64(decay)+1), set)
			if got := reverbTime(left); math.Abs(got/float64(decay)-1) > 0.45 {
				t.Errorf("%s with a decay of %v s falls by 60 dB in %.2f s", name, decay, got)
			}
		}
	}
}

// Every reverb is as loud as the guitar, wide, and no less there in mono.
func TestReverbIsWide(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	for _, kind := range Kinds() {
		if kind.Group != "reverb" || kind.Files != "" {
			continue
		}
		left, right := tailOf(kind.Name, in, knobsOf(kind, map[string]float32{"amount": 0}))
		both := make([]float32, len(left))
		var alike float64
		for i := range left {
			both[i] = 0.5 * (left[i] + right[i])
			alike += float64(left[i]) * float64(right[i])
		}
		leftSum, rightSum, dry := rootMeanSquare(left), rootMeanSquare(right), rootMeanSquare(in)
		alike /= leftSum * rightSum * float64(len(left))
		decibels := func(ratio float64) float64 { return 20 * math.Log10(ratio) }
		t.Logf("%-14s %+5.1f dB, right %+.1f, mono %+.1f, alike %.2f", kind.Name, decibels(leftSum/dry), decibels(rightSum/leftSum), decibels(rootMeanSquare(both)/leftSum), alike)
		if v := decibels(leftSum / dry); math.Abs(v) > 6 { // these strings are brighter than those of a guitar, so a bright one is louder here
			t.Errorf("%s: its left side is %+.1f dB from the guitar", kind.Name, v)
		}
		if v := decibels(rightSum / leftSum); math.Abs(v) > 2.5 {
			t.Errorf("%s leans to one side by %.1f dB", kind.Name, v)
		}
		if math.Abs(alike) > 0.35 {
			t.Errorf("%s: its sides are alike by %.2f", kind.Name, alike)
		}
	}
}

// TestReverbIsDense checks the tail for the faults of a reverb: too few
// echoes, heard as a flutter, and echoes that come back at one period, heard
// as a metallic ring. Those of the shortest periods are its color.
func TestReverbIsDense(t *testing.T) {
	for _, name := range []string{"reverb", "room", "plate", "church", "shimmer", "bloom", "pulse-reverb", "ducked-reverb",
		"slap-room", "choir-reverb", "fuzz-reverb", "melting-reverb", "snowfall"} {
		samples, _ := tailOf(name, click(3), knobsOf(Find(name), map[string]float32{"decay": 3, "slap": 0, "again": 0, "flakes": 0, "depth": 0, "rise": 0.1, "balance": 100, "pre-delay": 0, "low": 30, "high": 12000}))
		// normalized echo density of Abel and Huang: the share of frames
		// further than a deviation from 0 in a window, against a Gaussian's
		const window = Rate / 50
		for from := Rate / 8; from+window <= Rate*6/10; from += window {
			part := samples[from : from+window]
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
		tail := samples[Rate/4 : Rate*85/100]
		n := len(tail) - Rate/10
		all := energy(tail, 0, float64(n)/Rate)
		for lag := Rate / 600; lag < Rate/10; lag++ {
			var count float64
			for i := range n {
				count += float64(tail[i]) * float64(tail[i+lag])
			}
			if count /= all; count > 0.3 {
				t.Errorf("%s repeats itself every %.1f ms (%.2f)", name, float64(lag)*1000/Rate, count)
				break
			}
		}
	}
}

// What makes each reverb a place of its own.
func TestReverbCharacters(t *testing.T) {
	early := func(name string) float64 {
		left, _ := tailOf(name, click(3), map[string]float32{"pre-delay": 0})
		return energy(left, 0, 0.05) / energy(left, 0.05, 3)
	}
	room, plate, hall, church := early("room"), early("plate"), early("reverb"), early("church")
	t.Logf("early against late: room %.3f, plate %.3f, hall %.3f, church %.4f", room, plate, hall, church)
	if room < 3*plate || plate < 3*hall || hall < 2*church {
		t.Errorf("early against late: room %.3f, plate %.3f, hall %.3f, church %.4f", room, plate, hall, church)
	}
	bright := func(name string) float64 {
		left, _ := tailOf(name, click(2), nil)
		return energy(around(left, 5000, 1), 0.2, 2) / energy(around(left, 500, 1), 0.2, 2)
	}
	if p, h, c := bright("plate"), bright("reverb"), bright("church"); p < 3*h || h < 1.15*c {
		t.Errorf("highs in the tail: plate %.4f, hall %.4f, church %.4f", p, h, c)
	}

	left, _ := tailOf("reverse-reverb", click(2), map[string]float32{"time": 1})
	if a, b, c := energy(left, 0.1, 0.4), energy(left, 0.7, 1), energy(left, 1.2, 1.5); b < 10*a || b < 50*c {
		t.Errorf("reverse: %.2g, %.2g and then %.2g", a, b, c)
	}
	left, _ = tailOf("bloom", click(6), map[string]float32{"rise": 2})
	if m := middle(left); m < 1.7 || m > 3 {
		t.Errorf("bloom is in the middle after %.2f s", m)
	}
	left, _ = tailOf("gated-reverb", append(append(make([]float32, Rate/20), guitar(0.2, 196)...), make([]float32, Rate)...), map[string]float32{"hold": 400})
	if a, b := energy(left, 0.3, 0.4), energy(left, 0.55, 0.65); a < 1e4*b || a == 0 {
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
		left, _ := tailOf("shimmer", note, map[string]float32{"interval": float32(way), "modulation": 0, "low": 30})
		at, beside := energy(around(left, 330*ratio, 30), 0.5, 3), energy(around(left, 330*ratio*1.12, 30), 0.5, 3)
		if at < 20*beside {
			t.Errorf("way %d: %.2g at %.0f Hz and %.2g beside it", way, at, 330*ratio, beside)
		}
	}
}

// What climbs is as smooth as the note: it does not beat with the grains.
func TestShimmerIsSmooth(t *testing.T) {
	for _, frequency := range []float64{147, 220, 330} {
		note := make([]float32, 4*Rate)
		for i := range note {
			note[i] = 0.1 * float32(math.Sin(2*math.Pi*frequency*float64(i)/Rate))
		}
		left, _ := tailOf("shimmer", note, map[string]float32{"modulation": 0, "damping": 0})
		octave := around(left, 2*frequency, 8)
		var last, moved float64
		const from, step = 2 * Rate, Rate / 50
		for at := from; at < len(octave); at += step {
			loud := 20 * math.Log10(rootMeanSquare(octave[at:at+step]))
			if at > from {
				moved += math.Abs(loud-last) * step / (2 * Rate)
			}
			last = loud
		}
		t.Logf("%.0f Hz: %.2f dB from one 50th of a second to the next", frequency, moved)
		if moved > 0.5 {
			t.Errorf("the octave above %.0f Hz moves by %.1f dB each 50th of a second", frequency, moved)
		}
	}
}

// The mix goes from the guitar to the reverb and stays as loud on its way.
func TestReverbMix(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	for _, name := range []string{"reverb", "room", "plate", "shimmer"} {
		alone, _ := tailOf(name, in, nil)
		louder := rootMeanSquare(alone) / rootMeanSquare(in)
		for _, mix := range []float32{25, 50, 75} {
			left, _ := tailOf(name, in, map[string]float32{"mix": mix})
			sine, cosine := math.Sincos(float64(mix) * math.Pi / 200)
			if v := 20 * math.Log10(rootMeanSquare(left)/rootMeanSquare(in)/math.Hypot(cosine, sine*louder)); math.Abs(v) > 1 {
				t.Errorf("%s is %+.1f dB from where it should be at a mix of %v", name, v, mix)
			}
		}
	}
}

// However its knobs are, a shimmer dies away.
func TestShimmerFades(t *testing.T) {
	in := append(guitar(2, 82.4, 196), make([]float32, 18*Rate)...)
	for way := range 4 {
		for _, shimmer := range []float32{25, 50, 75, 100} {
			left, _ := tailOf("shimmer", in, map[string]float32{"interval": float32(way), "shimmer": shimmer, "decay": 10, "damping": 0, "low": 30, "high": 16000, "modulation": 0})
			if p := peak(left[len(left)-Rate:]); p > 1e-3 {
				t.Errorf("way %d at %v: %.0f dB after 18 s", way, shimmer, 20*math.Log10(p))
			}
		}
	}
}

// In a spring the highs come later than the lows, and the later the more it
// drips.
func TestSpringDrips(t *testing.T) {
	late := func(drip float32) float64 {
		left, _ := tailOf("spring", click(0.2), map[string]float32{"springs": 0, "drip": drip})
		first := func(frequency float64) int { return loudestFrame(around(left, frequency, 4)[:Rate/20], 0) }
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
	left, _ := tailOf("cloud-reverb", in, map[string]float32{"freeze": 1})
	early, late := rootMeanSquare(left[5*Rate:10*Rate]), rootMeanSquare(left[35*Rate:40*Rate])
	if ratio := late / early; early < 0.005 || ratio < 0.6 || ratio > 1.6 {
		t.Errorf("frozen at %.4f and %.4f half a minute later", early, late)
	}
}

// The tail beats with the tempo: at 120 BPM an eighth is 250 ms.
func TestPulseFollowsTempo(t *testing.T) {
	left, _ := tailOf("pulse-reverb", click(3), map[string]float32{"sync": noteIndex("1/8"), "decay": 10})
	var cosine, sine float64
	for i, v := range left[Rate/2 : 5*Rate/2] {
		w := 2 * math.Pi * 4 * float64(i) / Rate
		cosine += float64(v) * float64(v) * math.Cos(w)
		sine += float64(v) * float64(v) * math.Sin(w)
	}
	if deep := math.Hypot(cosine, sine) / energy(left, 0.5, 2.5); deep < 0.4 {
		t.Errorf("only %.2f of the tail beats at 4 Hz", deep)
	}
}

// The tail jumps aside at each stroke and is back before the next one.
func TestDuckedMakesWay(t *testing.T) {
	in := append(guitar(4, 110, 146.8, 196, 220), make([]float32, Rate)...)
	left, _ := tailOf("ducked-reverb", in, nil)
	for stroke := 1.0; stroke < 4; stroke++ {
		before, during := energy(left, stroke-0.1, stroke), energy(left, stroke+0.03, stroke+0.13)
		if before < 30*during {
			t.Errorf("%.2g before the stroke at %v s and %.2g behind it", before, stroke, during)
		}
	}
}

// The heads of the swarm play where they should.
func TestSwarmHeads(t *testing.T) {
	left, right := tailOf("swarm", click(1), map[string]float32{"time": 400, "smear": 0, "wobble": 0, "feedback": 0, "heads": 0, "high": 12000})
	for i, side := range [][]float32{left, right, left, right} {
		want := (i + 1) * Rate / 10
		if at := loudestFrame(side[:want+Rate/20], want-Rate/20); math.Abs(float64(at-want)) > 8 {
			t.Errorf("head %d plays after %d frames, not %d", i+1, at, want)
		}
	}
}

// No knob clicks, not even when it is thrown from one end to the other: a low
// note stays without highs. Shimmer, low fidelity, fuzz, snow and a driven spring make
// highs of their own.
func TestReverbKnobsDoNotClick(t *testing.T) {
	in := make([]float32, 3*Rate)
	for i := range in {
		in[i] = 0.3 * float32(math.Sin(2*math.Pi*200*float64(i)/Rate)*min(1, float64(i)/5000))
	}
	for _, kind := range Kinds() {
		if kind.Group != "reverb" || kind.Files != "" || slices.Contains([]string{"shimmer", "low-fidelity-reverb", "fuzz-reverb", "snowfall"}, kind.Name) {
			continue
		}
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			for i, parameter := range kind.Parameters {
				if parameter.Name == "drive" {
					continue
				}
				out := play(kind.New(), kind, in, func(frame int, knobs []float32) {
					knobs[i] = parameter.Min
					if frame > Rate && frame < 2*Rate {
						knobs[i] = parameter.Max
					}
				})
				var filters [2]signal.StateVariable
				filters[0].Tune(5000, 0.54)
				filters[1].Tune(5000, 1.31)
				for j, v := range out {
					_, _, high := filters[0].Process(v)
					_, _, out[j] = filters[1].Process(high)
				}
				if p := peak(out[Rate/2:]); p > 0.01 {
					t.Errorf("%s clicks at %.0f dB", parameter.Name, 20*math.Log10(p))
				}
			}
		})
	}
}

// Blocks of any length make the same sound, but for what moves.
func TestReverbBlocks(t *testing.T) {
	in := guitar(1, 110, 196)
	for _, kind := range Kinds() {
		if kind.Group != "reverb" || kind.Files != "" {
			continue
		}
		block, knobs := kind.New(), kind.Defaults()
		out := append([]float32(nil), in...)
		for n, size := 0, 1; n+size <= len(out); n, size = n+size, size*5%MaxFrames+1 {
			block.Process(out[n:n+size], knobs, &Context{Tempo: 120})
		}
		whole := play(kind.New(), kind, in, nil)
		if ratio := rootMeanSquare(out) / rootMeanSquare(whole); ratio < 0.8 || ratio > 1.25 {
			t.Errorf("%s: blocks of odd lengths are %.2f as loud", kind.Name, ratio)
		}
	}
}

// The modulation smears a steady note, more and more with its knob, and at 0 not at all.
func TestReverbsSway(t *testing.T) {
	note := make([]float32, 6*Rate)
	for i := range note {
		note[i] = 0.1 * float32(math.Sin(2*math.Pi*880*float64(i)/Rate))
	}
	for _, kind := range Kinds() {
		if kind.Group != "reverb" || knobIndex(kind, "modulation") < 0 {
			continue
		}
		var smeared []float64
		for _, knob := range []float32{0, 50, 100} {
			set := knobsOf(kind, map[string]float32{"modulation": knob, "shimmer": 0, "fuzz": 0})
			left, _ := tailOf(kind.Name, note, set)
			left = left[3*Rate : 6*Rate]
			pure := rootMeanSquare(around(left, 880, 100)) / rootMeanSquare(left)
			smeared = append(smeared, 100*(1-pure*pure))
		}
		if smeared[0] > 5 || smeared[1] < 40 || smeared[2] < 60 {
			t.Errorf("%s: %.0f %% is out of tune at 0, %.0f %% at 50 and %.0f %% at 100", kind.Name, smeared[0], smeared[1], smeared[2])
		}
	}
}

// With no density a cloud is single puffs with holes between them, with all of it
// one closed fog, and even the puffs answer a stroke soon.
func TestCloudDensity(t *testing.T) {
	chord := make([]float32, 12*Rate)
	for i := range chord {
		for _, frequency := range []float64{220, 330, 440, 880, 1320} {
			chord[i] += 0.03 * float32(math.Sin(2*math.Pi*frequency*float64(i)/Rate))
		}
	}
	flutter := func(density float32) float64 {
		left, _ := tailOf("cloud-reverb", chord, map[string]float32{"density": density})
		const step = Rate / 50
		var levels []float64
		sum, squares := 0.0, 0.0
		for n := 4 * Rate; n+step <= len(left); n += step {
			level := 20 * math.Log10(rootMeanSquare(left[n:n+step])+1e-4)
			levels, sum, squares = append(levels, level), sum+level, squares+level*level
		}
		count := float64(len(levels))
		return math.Sqrt(squares/count - sum*sum/count/count)
	}
	if puffs, fog := flutter(0), flutter(100); puffs < 6 || fog > 2.3 {
		t.Errorf("the loudness moves by %.1f dB with no density and by %.1f dB with all", puffs, fog)
	}
	in := append(guitar(0.3, 196), make([]float32, 2*Rate)...)
	left, _ := tailOf("cloud-reverb", in, map[string]float32{"density": 0})
	if soon := rootMeanSquare(left[:Rate/2]); soon < 0.2*rootMeanSquare(in[:Rate/2]) {
		t.Errorf("a stroke is answered with %.4f in its first half second", soon)
	}
}

// Loud or soft, the flood of the ducked reverb is back before the next stroke.
func TestDuckedFollowsThePlayer(t *testing.T) {
	for _, gain := range []float32{0.35, 1, 2.8} {
		in := guitar(8, 110, 146.8, 196, 220, 146.8, 196, 110, 196)
		for i := range in {
			in[i] *= gain
		}
		ducked, _ := tailOf("ducked-reverb", in, nil)
		flood, _ := tailOf("ducked-reverb", in, map[string]float32{"amount": 0})
		for stroke := 3.0; stroke < 8; stroke++ {
			change := func(from, to float64) float64 {
				return 10 * math.Log10(energy(ducked, from, to)/energy(flood, from, to))
			}
			if down, back := change(stroke+0.03, stroke+0.13), change(stroke-0.1, stroke); down > -10 || back < -3 {
				t.Errorf("%.2g times as loud: %.1f dB at the stroke at %v s, %.1f dB before it", gain, down, stroke, back)
			}
		}
	}
}

// slowStroke is a second of a chord whose pick is heard at once and whose strings take a while to be loud.
func slowStroke(pick, rise float64, gain float32) []float32 {
	out, random := make([]float32, Rate), rand.New(rand.NewPCG(1, 2))
	for i := range out {
		at := float64(i) / Rate
		pick := pick * math.Exp(-at/0.01) * (2*random.Float64() - 1)
		var strings float64
		for _, frequency := range []float64{110, 164.81, 220, 277.18} {
			strings += 0.12 * math.Sin(2*math.Pi*frequency*at)
		}
		level := math.Pow(10, -30/20*(1-min(at/rise, 1))) * math.Exp(-at/1.5)
		out[i] = gain * float32(pick+level*strings)
	}
	return out
}

// Loud or soft, a string that takes 30 ms to be at its loudest opens the wall, which
// stands as high above the guitar each time.
func TestGatedHearsSlowStrokes(t *testing.T) {
	for _, gain := range []float32{0.05, 0.15, 0.5, 1, 2} {
		in := make([]float32, Rate/4)
		for range 3 {
			in = append(in, slowStroke(0.05, 0.03, gain)...)
		}
		left, _ := tailOf("gated-reverb", in, nil)
		for stroke := 1.25; stroke < 3; stroke++ { // the first tells how loud the player is
			wall := 10 * math.Log10(energy(left, stroke+0.1, stroke+0.3)/energy(in, stroke+0.1, stroke+0.3))
			after := 10 * math.Log10(energy(left, stroke+0.6, stroke+0.8)/energy(in, stroke+0.6, stroke+0.8)+1e-12)
			t.Logf("%.3g times as loud: the wall is %+.1f dB from the guitar, then %+.1f dB", gain, wall, after)
			if wall < -4 || wall > 8 || after > -40 {
				t.Errorf("%.3g times as loud: the stroke at %v s opens a wall of %+.1f dB, and %+.1f dB are left later", gain, stroke, wall, after)
			}
		}
	}
}

// Even where a distortion holds the loudness flat, a stroke throws the flood down.
func TestDuckedBehindDistortion(t *testing.T) {
	in := make([]float32, 0, 8*Rate)
	for range 8 {
		in = append(in, slowStroke(0.1, 0.004, 1)...)
	}
	for _, name := range []string{"distortion", "metal", "fuzz"} {
		drive := Find(name)
		driven := play(drive.New(), drive, in, nil)
		ducked, _ := tailOf("ducked-reverb", driven, nil)
		flood, _ := tailOf("ducked-reverb", driven, map[string]float32{"amount": 0})
		for stroke := 2.0; stroke < 8; stroke++ {
			change := func(from, to float64) float64 {
				return 10 * math.Log10(energy(ducked, from, to)/energy(flood, from, to))
			}
			if down, back := change(stroke+0.03, stroke+0.13), change(stroke-0.1, stroke); down > -8 || back < -3 {
				t.Errorf("behind %s: %.1f dB at the stroke at %v s, %.1f dB before it", name, down, stroke, back)
			}
		}
	}
}

// The lows of the hall fade within the 30 s that an effect rings when it is off.
func TestHallEnds(t *testing.T) {
	in := append(guitar(2, 82.4, 110), make([]float32, 30*Rate)...)
	left, _ := tailOf("reverb", in, map[string]float32{"decay": 12, "bass": 4, "low": 30})
	if left := 10 * math.Log10(energy(left, 30, 31)/energy(left, 1, 2)); left > -50 {
		t.Errorf("%.0f dB are left after 29 s", left)
	}
}

// Behind a drive, or behind each other, these do not pile up.
func TestSteadiedReverbs(t *testing.T) {
	in := guitar(8, 110, 146.8, 196, 220)
	drive := Find("overdrive")
	driven := play(drive.New(), drive, in, nil)
	for _, first := range [][]float32{in, driven} {
		out := first
		for _, name := range []string{"low-fidelity-reverb", "choir-reverb"} {
			kind := Find(name)
			out = play(kind.New(), kind, out, nil)
		}
		if more := 20 * math.Log10(rootMeanSquare(out[3*Rate:])/rootMeanSquare(first[3*Rate:])); more > 3 || more < -3 {
			t.Errorf("both are %+.1f dB louder than what goes in", more)
		}
	}
}

// Diffusion and decay of a plate can be thrown while notes ring, without a zipper of highs.
func TestPlateTurnsSmoothly(t *testing.T) {
	in := make([]float32, 5*Rate)
	for i := range in {
		for _, frequency := range []float64{110, 164.81, 220, 277.18, 329.6} {
			in[i] += 0.09 * float32(math.Sin(2*math.Pi*frequency*float64(i)/Rate)*min(1, float64(i)/20000))
		}
	}
	kind := Find("plate")
	for _, name := range []string{"decay", "diffusion", "modulation"} {
		knob := knobIndex(kind, name)
		out := play(kind.New(), kind, in, func(frame int, knobs []float32) {
			knobs[knob] = kind.Parameters[knob].Min
			if frame > 2*Rate && frame/(Rate/2)%2 == 0 {
				knobs[knob] = kind.Parameters[knob].Max
			}
		})
		whole := rootMeanSquare(out[Rate : 2*Rate])
		var highs [4]signal.StateVariable
		for i := range highs {
			highs[i].Tune(5000, []float32{0.51, 0.6, 0.9, 2.56}[i])
		}
		for i, v := range out {
			for j := range highs {
				_, _, v = highs[j].Process(v)
			}
			out[i] = v
		}
		worst := 0.0
		for n := 2 * Rate; n+Rate/1000 <= len(out); n += Rate / 1000 {
			worst = max(worst, rootMeanSquare(out[n:n+Rate/1000]))
		}
		if decibels := 20 * math.Log10(worst/whole); decibels > -45 {
			t.Errorf("%s: a millisecond of highs at %.0f dB", name, decibels)
		}
	}
}

// No reverb that is only a room bends a held note, or a chord in it would be sour.
func TestReverbsStayInTune(t *testing.T) {
	for _, name := range []string{"reverb", "church", "plate", "room", "ducked-reverb", "bloom"} {
		kind := Find(name)
		var worst, sum float64
		notes := []float64{110, 146.8, 196, 246.9, 329.6, 440, 587}
		for _, note := range notes {
			in := make([]float32, 8*Rate)
			for i := range in {
				at := float64(i) / Rate
				for k := 1.0; k < 12; k++ {
					in[i] += 0.1 * float32(math.Sin(2*math.Pi*note*k*at)/math.Pow(k, 1.3)*min(1, at/0.01)*math.Exp(-at/4))
				}
			}
			out, _ := tailOf(name, in, map[string]float32{"mix": kind.Defaults()[knobIndex(kind, "mix")]})
			most := 0.0
			for from := 3 * Rate / 2; from+Rate/5 < len(out); from += Rate / 40 {
				most = max(most, math.Abs(centsFrom(out[from:from+Rate/5], note)))
			}
			worst, sum = max(worst, most), sum+most
		}
		t.Logf("%s: the largest error is %.0f cents, %.0f at the worst note", name, sum/float64(len(notes)), worst)
		if worst > 25 || sum/float64(len(notes)) > 15 {
			t.Errorf("%s bends a held note by %.0f cents, and the worst one by %.0f", name, sum/float64(len(notes)), worst)
		}
	}
}

// centsFrom measures how far a sound is from a note: the period after which it is most
// like itself.
func centsFrom(samples []float32, note float64) float64 {
	least, period := math.Inf(1), 0
	apart := func(lag int) (sum float64) {
		for i := range 4096 {
			d := float64(samples[i] - samples[i+lag])
			sum += d * d
		}
		return sum
	}
	for lag := int(Rate / note / 1.08); lag <= int(Rate/note*1.08)+1; lag++ {
		if d := apart(lag); d < least {
			least, period = d, lag
		}
	}
	before, after := apart(period-1), apart(period+1)
	return 1200 * math.Log2(Rate/note/(float64(period)+(before-after)/2/(before-2*least+after)))
}

// Two high notes at once stay clean in the wall.
func TestGatedKeepsWavesWhole(t *testing.T) {
	for _, notes := range [][]float64{{880, 1108.7}, {440, 554.4}} {
		in, random := make([]float32, 3*Rate), rand.New(rand.NewPCG(1, 2))
		var pick signal.StateVariable
		pick.Tune(8000, 2)
		for i := range in {
			at := float64(i%Rate) / Rate
			_, _, high := pick.Process(float32(0.3 * math.Exp(-at/0.003) * (2*random.Float64() - 1)))
			in[i] = high
			for _, note := range notes {
				in[i] += float32(0.13 * math.Sin(2*math.Pi*note*at) * min(1, at/0.004, (1-at)/0.01) * math.Exp(-at/1.2))
			}
		}
		left, _ := tailOf("gated-reverb", in, nil)
		wall := left[2*Rate+Rate*13/100 : 2*Rate+Rate*38/100]
		whole := toneIn(wall, notes[0]) + toneIn(wall, notes[1])
		for _, product := range []float64{2*notes[0] + notes[1], notes[0] + 2*notes[1], 3 * notes[0], 3 * notes[1]} {
			if decibels := 20 * math.Log10(toneIn(wall, product)/whole); decibels > -28 {
				t.Errorf("%v Hz make %.0f Hz at %.0f dB", notes, product, decibels)
			}
		}
	}
}

// A note that grows without a pick opens the wall too, one that only rings does not.
func TestGatedOpensAtSwells(t *testing.T) {
	for _, rise := range []float64{0.05, 0.2, 0.5, 1} {
		in, random := make([]float32, 6*Rate), rand.New(rand.NewPCG(1, 2))
		for i := range in {
			at := math.Mod(float64(i)/Rate, 3) - 0.5
			in[i] = 1e-4 * float32(2*random.Float64()-1)
			if at < 0 {
				continue
			}
			for _, note := range []float64{110, 164.81, 220, 277.18} {
				in[i] += float32(0.08 * math.Sin(2*math.Pi*note*at) * min(1, at/rise) * math.Exp(-at/1.5) * min(1, (2.5-at)/0.3))
			}
		}
		left, _ := tailOf("gated-reverb", in, nil)
		for _, start := range []float64{0.5, 3.5} {
			wall, later := energy(left, start, start+0.85), energy(left, start+1.2, start+2.4)
			if part := wall / energy(in, start, start+0.85); part < 0.15 || later > 1e-4*wall {
				t.Errorf("a swell of %v s opens a wall of %.1f dB, and %.1f dB are left later", rise, 10*math.Log10(part), 10*math.Log10(later/wall))
			}
		}
	}
}

// Loud or soft, the flakes are of the same glass.
func TestSnowfallStaysClean(t *testing.T) {
	loudest := func(gain float64) float64 {
		in := make([]float32, 6*Rate)
		for i := range in {
			in[i] = float32(gain * math.Sin(2*math.Pi*220*float64(i)/Rate) * min(1, float64(i)/Rate))
		}
		left, _ := tailOf("snowfall", in, nil)
		var filters [2]signal.StateVariable
		filters[0].Tune(3000, 0.54)
		filters[1].Tune(3000, 1.31)
		highs := make([]float32, len(left))
		for i, v := range left {
			_, _, high := filters[0].Process(v)
			_, _, highs[i] = filters[1].Process(high)
		}
		return 20 * math.Log10(rootMeanSquare(highs[2*Rate:])/rootMeanSquare(left[2*Rate:]))
	}
	soft, loud := loudest(0.02), loudest(0.6)
	t.Logf("highs over 3 kHz: %.0f dB soft, %.0f dB loud", soft, loud)
	if loud > soft+2 {
		t.Errorf("highs over 3 kHz at %.0f dB when it is loud, %.0f dB when it is soft", loud, soft)
	}
}
