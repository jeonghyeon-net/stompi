package effect

import (
	"math"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// The knobs that shape a cut need one to shape.
func init() {
	musical["automatic"] = true // of times
	setup("compressor", "release", map[string]float32{"threshold": -50})
	setup("transistor-compressor", "attack", map[string]float32{"input": 30, "release": 60, "ratio": 2, "grit": 0})
	setup("transistor-compressor", "ratio", map[string]float32{"input": 15, "grit": 100})
	setup("optical-compressor", "mix", map[string]float32{"reduction": 100})
	measured["optical-compressor warmth"] = true // TestOpticalWarmth
	setup("optical-compressor", "emphasis", map[string]float32{"reduction": 85})
	setup("optical-compressor", "mode", map[string]float32{"reduction": 85})
	setup("sustainer", "attack", map[string]float32{"sustain": 100, "release": 60})
	setup("sustainer", "release", map[string]float32{"sustain": 100})
	setup("noise-gate", "hysteresis", map[string]float32{"threshold": -28, "release": 10})
	setup("noise-gate", "attack", map[string]float32{"threshold": -28, "hysteresis": 0, "hold": 0})
	setup("noise-gate", "hold", map[string]float32{"threshold": -20, "hysteresis": 0, "release": 10})
	setup("noise-gate", "release", map[string]float32{"threshold": -20, "hysteresis": 0, "hold": 0})
	setup("noise-gate", "range", map[string]float32{"threshold": -20})
	setup("parametric-equalizer", "frequency1", map[string]float32{"gain1": 15})
	setup("parametric-equalizer", "frequency2", map[string]float32{"gain2": 15})
	setup("parametric-equalizer", "quality2", map[string]float32{"gain2": 15})
	setup("parametric-equalizer", "frequency3", map[string]float32{"gain3": 15})
	setup("parametric-equalizer", "quality3", map[string]float32{"gain3": 15, "frequency3": 700})
	setup("parametric-equalizer", "frequency4", map[string]float32{"gain4": 15})
	setup("multi-band-compressor", "high", map[string]float32{"gain2": -6, "gain3": 18})
	for _, knob := range []string{"low", "threshold1", "release"} {
		setup("multi-band-compressor", knob, map[string]float32{"gain1": 18, "gain3": -6, "threshold1": -50, "threshold2": -50, "ratio": 20})
	}
	setup("multi-band-compressor", "attack", map[string]float32{"ratio": 20})
	setup("tilt", "pivot", map[string]float32{"tilt": 10})
	setup("limiter", "drive", map[string]float32{"ceiling": -10})
	setup("limiter", "lows", map[string]float32{"release": 0.5})
	measured["limiter lows"] = true // TestLimiterLows
	setup("limiter", "release", map[string]float32{"drive": 18})
	setup("transient", "length", map[string]float32{"attack": -100})
	setup("exciter", "frequency", map[string]float32{"highs": 100})
	setup("exciter", "bass", map[string]float32{"lows": 100})
	setup("acoustic", "body", map[string]float32{"scoop": 0, "top": 0, "enhance": 0})
	setup("acoustic", "size", map[string]float32{"body": 100})
	setup("acoustic", "mix", map[string]float32{"scoop": 80})
	for _, knob := range []string{"rate", "shape", "orbit"} {
		setup("panner", knob, map[string]float32{"depth": 100, "orbit": 60})
	}
	hum := map[string]float32{"harmonics": notches, "width": 50}
	setup("hum", "mains", hum)
	setup("hum", "harmonics", hum)
	setup("hum", "depth", hum)
	setup("hum", "width", hum)
	// a guitar without hum should come out as it went in, and TestHum adds some
	neutral["hum"], neutral["stereo"] = true, true
	// a gate at rest lets every note through
	neutral["noise-gate"] = true
	neutral["optical-compressor"] = true // TestLevellers hears it
}

// feel is what a player feels of a kind: how its gain moves after a pick and after a chord, and
// how a long note fades.
type feel struct {
	gains [2][8]float64 // dB against their mean, from step to step
	fades [4]float64    // dB against the note after a tenth of a second
}

// feelOf plays strings that are struck after 0.3 s, one after another, each with harmonics
// that die the sooner the higher they are. The long note dies as slowly as that of a guitar.
func feelOf(kind *Kind) (feel feel) {
	strike := func(amplitude, seconds float64, dies func(harmonic float64) float64, strings ...float64) []float32 {
		in := make([]float32, int((0.3+seconds)*Rate))
		for i, frequency := range strings {
			for n := range in {
				if now := float64(n)/Rate - 0.3 - 0.012*float64(i); now > 0 {
					for h := 1.0; h <= 12; h++ {
						in[n] += float32(math.Sin(2*math.Pi*frequency*h*now) * math.Exp(-now*dies(h)) / h * min(now/0.002, 1))
					}
				}
			}
		}
		scale := float32(amplitude / peak(in))
		for i := range in {
			in[i] *= scale
		}
		return in
	}
	late := 0
	if kind.Name == "limiter" {
		late = ahead
	}
	power := func(samples []float32, from, to float64) float64 {
		level := rootMeanSquare(samples[int((0.3+from)*Rate):int((0.3+to)*Rate)])
		return 20 * math.Log10(max(level, 1e-3)) // nothing is felt below -60 dB
	}
	steps := [9]float64{0, 0.01, 0.02, 0.04, 0.08, 0.16, 0.32, 0.64, 1.28}
	soon := func(harmonic float64) float64 { return 1 + 0.4*harmonic }
	for i, in := range [][]float32{strike(0.24, 1.5, soon, 110), strike(0.4, 1.5, soon, 82.41, 123.47, 164.81, 207.65, 246.94, 329.63)} {
		out, middle := play(kind.New(), kind, in, nil)[late:], 0.0
		for j := range feel.gains[i] {
			feel.gains[i][j] = power(out, steps[j], steps[j+1]) - power(in, steps[j], steps[j+1])
			middle += feel.gains[i][j] / 8
		}
		for j := range feel.gains[i] {
			feel.gains[i][j] -= middle
		}
	}
	out := play(kind.New(), kind, strike(0.12, 4.2, func(harmonic float64) float64 { return 0.8 * math.Sqrt(harmonic) }, 110), nil)
	for i, seconds := range [4]float64{0.5, 1, 2, 4} {
		feel.fades[i] = power(out, seconds, seconds+0.05) - power(out, 0.1, 0.15)
	}
	return feel
}

// from is how far apart two kinds are to the fingers, in dB: the mean over the steps after the
// pick or the chord, whichever tells more. The largest step alone would tell a kind from itself.
func (t feel) from(other feel) (apart float64) {
	for i := range t.gains {
		var power float64
		for j, gain := range t.gains[i] {
			power += (gain - other.gains[i][j]) * (gain - other.gains[i][j]) / 8
		}
		apart = max(apart, math.Sqrt(power))
	}
	return apart
}

// Every two kinds of dynamics are plainly two to the fingers, as they come. A measure of bands
// hardly tells one that lets a pick out from one that holds it down, so it does not judge them.
func TestDynamicsTouch(t *testing.T) {
	// these leave a note that is played alone, and differ in what they do to rests and to harsh notes
	quiet := []string{"noise-gate", "expander", "tamer"}
	kinds := slices.DeleteFunc(Kinds(), func(kind *Kind) bool { return kind.Group != "dynamics" })
	feels := make([]feel, len(kinds))
	for i, kind := range kinds {
		feels[i] = feelOf(kind)
		if *table {
			t.Logf("%-22s pick %5.1f, chord %5.1f, long note %5.1f", kind.Name, feels[i].gains[0], feels[i].gains[1], feels[i].fades)
		}
		for j := range i {
			d := feels[i].from(feels[j])
			if *table {
				t.Logf("%.1f dB between %s and %s", d, kind.Name, kinds[j].Name)
			}
			if slices.Contains(quiet, kind.Name) && slices.Contains(quiet, kinds[j].Name) {
				continue
			}
			if d < 2 {
				t.Errorf("%s feels like %s: %.1f dB apart", kind.Name, kinds[j].Name, d)
			}
		}
	}
}

// The leveller is plainly there, as it comes and with much emphasis on the highs, though the
// bands do not see how it moves.
func TestOpticalTouch(t *testing.T) {
	untouched := feelOf(&Kind{Name: "nothing", New: func() Block { return nothing{} }})
	for _, emphasis := range []float32{0, 100} {
		kind := *Find("optical-compressor")
		kind.Parameters = slices.Clone(kind.Parameters)
		kind.Parameters[kind.index("emphasis")].Default = emphasis
		feel := feelOf(&kind)
		t.Logf("emphasis %v: pick %5.1f, chord %5.1f, long note %5.1f against %5.1f", emphasis, feel.gains[0], feel.gains[1], feel.fades, untouched.fades)
		if d := feel.from(untouched); d < 2 {
			t.Errorf("with an emphasis of %v it is only %.1f dB from the guitar", emphasis, d)
		}
	}
}

// toldByTouch is whether TestDynamicsTouch tells two kinds apart.
func toldByTouch(first, second string) bool {
	a, b := Find(first), Find(second)
	return a != nil && b != nil && a.Group == "dynamics" && b.Group == "dynamics"
}

// levellers are the kinds that change how loud the sound is over time.
var levellers = []string{"compressor", "optical-compressor", "transistor-compressor", "multi-band-compressor", "limiter", "sustainer", "transient", "upward-compressor", "swell"}

// The levellers are heard, and no two sound alike, however loud they are.
func TestLevellers(t *testing.T) {
	names, sounds := []string{"nothing"}, []sound{hear(append(slices.Clone(testSound), testSound...))}
	for _, name := range levellers {
		names, sounds = append(names, name), append(sounds, through(Find(name), Find(name).Defaults()))
	}
	for i := range sounds {
		for j := range i {
			d := sounds[i].alike(sounds[j])
			if *table {
				t.Logf("%.1f dB between %s and %s", d, names[i], names[j])
			}
			if d < 2.5 && !toldByTouch(names[i], names[j]) {
				t.Errorf("%s sounds like %s: %.1f dB apart", names[i], names[j], d)
			}
		}
	}
}

// both plays a sound for either side through a block that makes stereo.
func both(block Block, kind *Kind, left, right []float32, values map[string]float32) ([]float32, []float32) {
	left, right = append([]float32(nil), left...), append([]float32(nil), right...)
	knobs, context := kind.Defaults(), Context{Tempo: 120}
	for name, v := range values {
		knobs[kind.index(name)] = v
	}
	for n := 0; n+Frames <= len(left); n += Frames {
		block.(Stereo).ProcessStereo(left[n:n+Frames], right[n:n+Frames], knobs, &context)
	}
	numbers(left, right)
	return left, right
}

// The shared test hears the sum of both sides, in which what these do cancels
// by design: here each side is heard, and the sum too.
func TestStereoKnobsAreHeard(t *testing.T) {
	late := append(make([]float32, Rate/3), testSound...)[:len(testSound)]
	for _, name := range []string{"widener", "stereo"} {
		kind := Find(name)
		other := testSound
		if name == "stereo" {
			other = late
		}
		hear := func(left, right []float32) (all [3]picture) {
			middle := make([]float32, len(left))
			for i := range left {
				middle[i] = (left[i] + right[i]) / 2
			}
			return [3]picture{listen(left), listen(right), listen(middle)}
		}
		apart := func(first, second [3]picture) (most float64) {
			for i := range first {
				most = max(most, apart(first[i], second[i]))
			}
			return most
		}
		if d := apart(hear(testSound, other), hear(both(kind.New(), kind, testSound, other, nil))); !neutral[name] && d < 2 {
			t.Errorf("%s sounds like nothing: %.1f dB", name, d)
		}
		for _, parameter := range kind.Parameters {
			at := func(value float32) [3]picture {
				return hear(both(kind.New(), kind, testSound, other, map[string]float32{parameter.Name: value}))
			}
			values := []float32{parameter.Min, (parameter.Min + parameter.Max) / 2, parameter.Max}
			if parameter.Log {
				values[1] = float32(math.Sqrt(float64(parameter.Min) * float64(parameter.Max)))
			}
			least := 1.0
			if parameter.Choices != nil {
				values, least = nil, 1.5
				for c := range parameter.Choices {
					values = append(values, float32(c))
				}
			}
			for i, value := range values {
				for _, earlier := range values[:i] {
					difference := apart(at(value), at(earlier))
					if *table {
						t.Logf("%s %s: %.1f dB between %v and %v", name, parameter.Name, difference, earlier, value)
					}
					if difference < least || parameter.Choices == nil && earlier == parameter.Min && value == parameter.Max && difference < 3 {
						t.Errorf("%s %s: only %.1f dB between %v and %v", name, parameter.Name, difference, earlier, value)
					}
				}
			}
		}
	}
}

// Added up to mono, the widener gives back the sound that came in.
func TestWidenerMono(t *testing.T) {
	kind := Find("widener")
	left, right := both(kind.New(), kind, testSound, testSound, nil)
	gain := (left[Rate] + right[Rate]) / 2 / testSound[Rate]
	var side float64
	for i := range left {
		if i > Rate/2 && math.Abs(float64((left[i]+right[i])/2-gain*testSound[i])) > 1e-4 {
			t.Fatalf("frame %d: the sum is %v, not %v", i, (left[i]+right[i])/2, gain*testSound[i])
		}
		side += math.Abs(float64(left[i] - right[i]))
	}
	if side == 0 || gain < 0.6 {
		t.Errorf("sides differ by %v, sum at %v", side, gain)
	}
}

func TestLevelPhase(t *testing.T) {
	kind := Find("level")
	in := sine(440, 0.1, Rate)
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"phase": 1}))
	for i := Rate / 2; i < Rate; i++ {
		if math.Abs(float64(out[i]+in[i])) > 1e-4 {
			t.Fatalf("%v became %v", in[i], out[i])
		}
	}
}

// The gain of every linked block is the same on both sides, and a loud side
// turns a quiet one down.
func TestLinked(t *testing.T) {
	quiet := make([]float32, len(testSound))
	for i, v := range testSound {
		quiet[i] = 0.01 * v
	}
	for _, name := range []string{"noise-gate", "compressor", "optical-compressor", "transistor-compressor", "sustainer", "multi-band-compressor", "limiter", "swell", "transient"} {
		kind := Find(name)
		if kind == nil {
			t.Fatal(name)
		}
		left, right := both(kind.New(), kind, testSound, testSound, nil)
		mono := play(kind.New(), kind, testSound, nil)
		for i := range left {
			// a thread may flush denormals or not, which nobody hears
			if apart := max(left[i], right[i], mono[i]) - min(left[i], right[i], mono[i]); apart > 1e-20 {
				t.Fatalf("%s: frame %d: left %v, right %v, mono %v", name, i, left[i], right[i], mono[i])
			}
		}
		left, right = both(kind.New(), kind, testSound, quiet, nil)
		if decibels := 20 * math.Log10(rootMeanSquare(left)/rootMeanSquare(right)); decibels < 25 {
			t.Errorf("%s: sides 40 dB apart come out %.1f dB apart", name, decibels)
		}
	}
}

// Nothing passes the ceiling, whatever comes in and however the drive turns.
func TestLimiterCeiling(t *testing.T) {
	kind := Find("limiter")
	in := append([]float32(nil), testSound...)
	for i := Rate; i < len(in); i += 5003 {
		in[i] = 1 // clicks
	}
	out := play(kind.New(), kind, in, func(frame int, knobs []float32) {
		knobs[0], knobs[1], knobs[2] = float32(frame/Rate%4)*12, -10, 5
	})
	if p := 20 * math.Log10(peak(out)); p > -9.99 || p < -10.5 {
		t.Errorf("it reaches %.2f dB, not -10", p)
	}
	if out = play(kind.New(), kind, in, with(kind, map[string]float32{"ceiling": kind.Parameters[1].Max})); 20*math.Log10(peak(out)) > -0.99 {
		t.Errorf("it reaches %.2f dB, though the pedal ends at -1", 20*math.Log10(peak(out)))
	}
	click := make([]float32, 256)
	click[100] = 0.01
	out = play(kind.New(), kind, click, nil)
	if out[100+ahead] == 0 || peak(out[:100+ahead]) != 0 {
		t.Error("the delay is wrong")
	}
}

// Clean lows is what the original has: a low note stays one, which the peaks alone would bend.
func TestLimiterLows(t *testing.T) {
	for _, amplitude := range []float64{0.04, 0.12, 0.4} {
		out := settled(Find("limiter"), 82, amplitude, nil)
		if got := at(out, 246) - at(out, 82); got > -40 {
			t.Errorf("as it comes, at %v: the third harmonic stands at %.1f dB of the note", amplitude, got)
		}
	}
	for _, test := range []struct {
		lows, release float32
		least, most   float64 // dB
	}{{1, 10, -200, -50}, {1, 50, -200, -60}, {0, 0.5, -18, -10}} {
		out := settled(Find("limiter"), 82, 0.1, map[string]float32{"drive": 25.5, "ceiling": -1, "release": test.release, "lows": test.lows})
		if got := at(out, 246) - at(out, 82); got < test.least || got > test.most {
			t.Errorf("%+v: the third harmonic stands at %.1f dB of the note", test, got)
		}
	}
}

// A short stop does not take the drive away, only rest does.
func TestLimiterRest(t *testing.T) {
	in := sine(220, 0.12, 2*Rate)
	for i := Rate; i < len(in); i++ {
		in[i] *= 0.05
	}
	out := play(Find("limiter").New(), Find("limiter"), in, nil)
	level := func(seconds float64) float64 {
		from := int(seconds * Rate)
		return 20 * math.Log10(rootMeanSquare(out[from:from+Rate/10])/rootMeanSquare(out[Rate/2:Rate]))
	}
	if short, long := level(1.12), level(1.8); short < -1 || long > -20 {
		t.Errorf("after 0.12 s it stands at %.1f dB, after 0.8 s at %.1f", short, long)
	}
}

// With the crossovers anywhere and no cut, the three bands add up flat.
func TestMultiBandFlat(t *testing.T) {
	kind := Find("multi-band-compressor")
	for _, frequency := range []float64{50, 100, 220, 700, 1800, 3000, 9000} {
		got := equalizerGain(kind, frequency, map[string]float32{"ratio": 1, "gain1": 0, "gain2": 0, "gain3": 0})
		if math.Abs(got) > 0.1 {
			t.Errorf("%v Hz: %.2f dB", frequency, got)
		}
	}
}

// However hard a compressor is played, more guitar never makes less sound.
func TestHarderIsNotQuieter(t *testing.T) {
	alternating := strums()
	for i := range alternating {
		if i/Rate%2 == 0 {
			alternating[i] *= 0.25
		}
	}
	for _, test := range []struct {
		name string
		mode float32
	}{{"optical-compressor", 0}, {"optical-compressor", 1}, {"transistor-compressor", 2}, {"compressor", 0}, {"limiter", 0}} {
		kind, set := Find(test.name), map[string]float32{}
		switch test.name {
		case "optical-compressor":
			set["mode"] = test.mode
		case "transistor-compressor":
			set["ratio"] = test.mode
		}
		before := math.Inf(-1)
		for _, louder := range []float64{-12, 0, 9} {
			in := strums()
			for i := range in {
				in[i] *= float32(0.3 * math.Pow(10, louder/20))
			}
			level := 20 * math.Log10(rootMeanSquare(play(kind.New(), kind, in, with(kind, set))[Rate:]))
			if level < before-0.3 {
				t.Errorf("%s, choice %v: %v dB more guitar comes out at %.1f dB, after %.1f", test.name, test.mode, louder, level, before)
			}
			before = level
		}
		if test.name != "optical-compressor" {
			continue
		}
		out := play(kind.New(), kind, alternating, with(kind, set))
		body := func(strum int) float64 {
			return 20 * math.Log10(rootMeanSquare(out[strum*Rate+Rate/5:strum*Rate+Rate*9/10]))
		}
		for strum := 1; strum < 4; strum += 2 {
			if got := body(strum) - body(strum-1); got < 0 {
				t.Errorf("%s, choice %v: a strum 12 dB harder comes out %.1f dB louder", test.name, test.mode, got)
			}
		}
	}
}

// The cell lets go of the most of a loud note at once and of the rest slowly, and in the end of all.
func TestOpticalRelease(t *testing.T) {
	in := sine(1000, 0.12, 5*Rate)
	for i := 2 * Rate; i < len(in); i++ {
		in[i] *= 0.2 // less would be rest
	}
	out := play(Find("optical-compressor").New(), Find("optical-compressor"), in, nil)
	level := func(seconds float64) float64 {
		from := int((2 + seconds) * Rate)
		return 20 * math.Log10(rootMeanSquare(out[from:from+Rate/100]))
	}
	for _, want := range []struct{ seconds, least, most float64 }{{0.02, 4, 6}, {0.05, 2.8, 4.2}, {0.2, 0.9, 1.8}, {0.5, 0.1, 0.5}, {1.5, -0.1, 0.1}} {
		if left := level(2.9) - level(want.seconds); left < want.least || left > want.most {
			t.Errorf("%v s after a loud note it still takes %.1f dB, not %v to %v", want.seconds, left, want.least, want.most)
		}
	}
}

// Warmth brings an octave up and gives the lows body, quarter by quarter, with hardly a rasp.
func TestOpticalWarmth(t *testing.T) {
	kind := Find("optical-compressor")
	warmth := kind.index("warmth")
	for _, amplitude := range []float64{0.04, 0.12, 0.4} {
		var octaves, rasps, bodies [5]float64
		for i, value := range kind.Parameters[warmth].quarters() {
			out := settled(kind, 110, amplitude, map[string]float32{"warmth": value})
			bodies[i] = at(settled(kind, 60, amplitude, map[string]float32{"warmth": value}), 60) - at(settled(kind, 1000, amplitude, map[string]float32{"warmth": value}), 1000)
			if i > 0 && bodies[i] < bodies[i-1]+0.5 {
				t.Errorf("at %v a quarter of the warmth brings the lows from %.1f to %.1f dB", amplitude, bodies[i-1], bodies[i])
			}
			octaves[i], rasps[i] = at(out, 220)-at(out, 110), at(out, 330)-at(out, 110)
			if i > 0 && octaves[i] < octaves[i-1]+1.5 {
				t.Errorf("at %v a quarter of the warmth brings the octave from %.1f to %.1f dB", amplitude, octaves[i-1], octaves[i])
			}
		}
		if octaves[4] < -18 || slices.Max(rasps[:]) > rasps[0]+4 {
			t.Errorf("at %v the octaves are %.1f dB, the rasps %.1f", amplitude, octaves, rasps)
		}
	}
}

// As a limiter the optical compressor makes up for what it takes away.
func TestOpticalLimitKeepsTheLevel(t *testing.T) {
	kind, in := Find("optical-compressor"), strums()
	least, most := math.Inf(1), math.Inf(-1)
	for _, reduction := range []float32{0, 20, 40, 55, 70, 85, 100} {
		level := 20 * math.Log10(rootMeanSquare(play(kind.New(), kind, in, with(kind, map[string]float32{"mode": 1, "reduction": reduction}))))
		least, most = min(least, level), max(most, level)
	}
	if most-least > 6 {
		t.Errorf("the reduction changes the level by %.1f dB", most-least)
	}
}

// In a fast line the compressor keeps a body behind the pick, and the transient shaper
// only leaves a slap.
func TestTransientShortensFastNotes(t *testing.T) {
	for _, every := range []float64{0.14, 0.18, 0.22} {
		in := lineAfterChord(false, 3, every)
		stands := func(name string) float64 {
			kind := Find(name)
			out := play(kind.New(), kind, in, nil)
			var pick, body float64
			for n := 5; n < 15; n++ {
				at := Rate + int(float64(n)*every*Rate)
				pick += 20 * math.Log10(rootMeanSquare(out[at:at+Rate/50]))
				body += 20 * math.Log10(rootMeanSquare(out[at+Rate*6/100:at+Rate*13/100]))
			}
			return (pick - body) / 10
		}
		if shaper, compressor := stands("transient"), stands("compressor"); shaper < compressor+3 {
			t.Errorf("notes every %v s stand %.1f dB over their bodies, and %.1f in the compressor", every, shaper, compressor)
		}
	}
}

// Every pick starts from nothing and rises over the time set.
func TestSwell(t *testing.T) {
	kind := Find("swell")
	in := guitar(2, 110, 146.8)
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"attack": 400, "curve": 0}))
	level := func(samples []float32, seconds float64) float64 {
		at := int(seconds * Rate)
		return rootMeanSquare(samples[at : at+Rate/50])
	}
	for _, pick := range []float64{0, 1} {
		early := level(out, pick+0.02) / level(in, pick+0.02)
		late := level(out, pick+0.6) / level(in, pick+0.6)
		if early > 0.15 || late < 0.95 {
			t.Errorf("pick at %v s: %.2f of the level at first, %.2f later", pick, early, late)
		}
	}
}

// strums plays four chords into one another, a second each, the strings 8 ms apart.
func strums() []float32 {
	out := make([]float32, 4*Rate)
	for n := range 4 {
		for i, frequency := range []float64{82.4, 123.5, 164.8, 207.7, 246.9, 329.6} {
			at := n*Rate + i*Rate/125
			for j, v := range guitar(float64(len(out)-at)/Rate, frequency) {
				out[at+j] += 0.25 * v
			}
		}
	}
	return out
}

// A pick over strings that still ring swells too, soon and without a leak, and a
// chord that only beats does not.
func TestSwellOverRingingStrings(t *testing.T) {
	kind, in := Find("swell"), strums()
	level := func(samples []float32, from, to float64) float64 {
		return 20 * math.Log10(rootMeanSquare(samples[int(from*Rate):int(to*Rate)]))
	}
	for _, sensitivity := range []float32{80, 100} {
		out := play(kind.New(), kind, in, with(kind, map[string]float32{"sensitivity": sensitivity, "attack": 200}))
		for pick := 1.0; pick < 4; pick++ {
			if got := level(out, pick+0.004, pick+0.04) - level(in, pick+0.004, pick+0.04); got > -15 {
				t.Errorf("sensitivity %v: the pick at %v s is at %.1f dB", sensitivity, pick, got)
			}
			for at := pick + 0.4; at < pick+0.95; at += 0.05 {
				if got := level(out, at, at+0.05) - level(in, at, at+0.05); got < -3 {
					t.Errorf("sensitivity %v: at %.2f s it is at %.1f dB, though nothing was picked", sensitivity, at, got)
				}
			}
		}
	}
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"sensitivity": 0}))
	if got := level(out, 2.05, 2.1) - level(in, 2.05, 2.1); got < -3 {
		t.Errorf("a deaf one swells: %.1f dB", got)
	}
}

// A compressor lets a pick knock, also over strings that still ring: 12 dB louder at
// once, a note stands out by far more than that until the cut has followed.
func TestCompressorKnocks(t *testing.T) {
	kind, in := Find("compressor"), sine(220, 0.2, 4*Rate)
	for i := range in {
		if i%Rate < Rate/2 {
			in[i] /= 4
		}
	}
	out := play(kind.New(), kind, in, nil)
	for pick := Rate / 2; pick < len(in); pick += Rate {
		if got := 20 * math.Log10(peak(out[pick:pick+Rate/100])/peak(out[pick+Rate*3/10:pick+Rate*4/10])); got < 8 {
			t.Errorf("at %v s the pick stands out by %.1f dB", float64(pick)/Rate, got)
		}
	}
}

// Whatever lifts quiet sounds leaves the hiss of a distortion alone when the strings
// are damped, also when that is far louder than the hiss of a guitar.
func TestRest(t *testing.T) {
	in := strums()[:3*Rate]
	for i := range in {
		in[i] = 0.25 * signal.Tanh(4*in[i])
		if i > 2*Rate {
			in[i] = 0.015 * testSound[(i*7919)%20000]
		}
	}
	for _, name := range []string{"compressor", "optical-compressor", "transistor-compressor", "multi-band-compressor", "upward-compressor", "limiter", "sustainer"} {
		kind := Find(name)
		out := play(kind.New(), kind, in, nil)
		playing, rest := rootMeanSquare(out[Rate:2*Rate]), rootMeanSquare(out[5*Rate/2:])
		before := 20 * math.Log10(rootMeanSquare(in[Rate:2*Rate])/rootMeanSquare(in[5*Rate/2:]))
		if got := 20 * math.Log10(playing/rest); got < 20 || got < before-10 {
			t.Errorf("%s: %.1f dB between playing and rest, and %.1f before it", name, got, before)
		}
	}
}

// Strings that beat make no tick: their peaks jump, and the gain does not follow at once.
func TestSwellOverBeatingStrings(t *testing.T) {
	kind := Find("swell")
	in := make([]float32, 4*Rate)
	for _, frequency := range []float64{110, 125, 140, 155, 170} {
		for i, v := range sine(frequency, 0.08, len(in)) {
			in[i] += v
		}
	}
	out := play(kind.New(), kind, in, nil)
	var high [2]signal.StateVariable
	for i := range high {
		high[i].Tune(3000, math.Sqrt2/2)
	}
	for i := range out {
		_, _, v := high[0].Process(out[i])
		_, _, in[i] = high[1].Process(v)
	}
	if got := 20 * math.Log10(peak(in[2*Rate:])/rootMeanSquare(out[2*Rate:])); got > -40 {
		t.Errorf("it ticks at %.1f dB of the note", got)
	}
}

// lineAfterChord plays a chord for a second and then a line of notes, softer by some dB.
func lineAfterChord(chord bool, softer, every float64) []float32 {
	out := make([]float32, 5*Rate)
	if chord {
		copy(out, strums()[:Rate])
	}
	level := float32(math.Pow(10, -softer/20))
	for at, n := Rate, 0; at < len(out); at, n = at+int(every*Rate), n+1 {
		note := guitar(1, []float64{110, 164.8, 220, 277.2}[n%4])
		for i, v := range note[:min(int(every*Rate), len(out)-at)] {
			out[at+i] += level * v
		}
	}
	return out
}

// Softer notes after a loud chord get their picks and their bodies as if it had not been.
func TestTransientAfterLoudChord(t *testing.T) {
	kind := Find("transient")
	for _, softer := range []float64{6, 12, 18} {
		after, alone := lineAfterChord(true, softer, 0.45), lineAfterChord(false, softer, 0.45)
		first, second := play(kind.New(), kind, after, nil), play(kind.New(), kind, alone, nil)
		for at := Rate + Rate*45/100; at+Rate/2 < len(after); at += Rate * 45 / 100 {
			if got := 20 * math.Log10(peak(first[at:at+Rate/30])/peak(after[at:at+Rate/30])); got < 5 {
				t.Errorf("%v dB softer: the pick at %.2f s gets %.1f dB louder", softer, float64(at)/Rate, got)
			}
			body := func(samples []float32) float64 { return rootMeanSquare(samples[at+Rate/10 : at+Rate*4/10]) }
			if got := 20 * math.Log10(body(first)/body(second)); got < -3 {
				t.Errorf("%v dB softer: the note at %.2f s is %.1f dB below what it is alone", softer, float64(at)/Rate, got)
			}
		}
	}
}

// Notes in a fast line keep their bodies.
func TestCompressorFastNotes(t *testing.T) {
	kind, in := Find("compressor"), lineAfterChord(false, 3, 0.14)
	out := play(kind.New(), kind, in, nil)
	for n := 5; n < 20; n++ {
		from, to := Rate+int((float64(n)*0.14+0.06)*Rate), Rate+int((float64(n)*0.14+0.13)*Rate)
		if got := 20 * math.Log10(rootMeanSquare(out[from:to])/rootMeanSquare(in[from:to])); got < -7 {
			t.Errorf("the body of note %d is at %.1f dB", n, got)
		}
	}
}

// A note through the upward compressor is held down when it is struck and grows as it rings.
func TestUpwardBlooms(t *testing.T) {
	kind, in := Find("upward-compressor"), guitar(4, 110)
	out := play(kind.New(), kind, in, nil)
	level := func(from, to float64) float64 {
		return 20 * math.Log10(rootMeanSquare(out[int(from*Rate):int(to*Rate)]))
	}
	bloom := level(1.5, 3)
	if got := bloom - level(0.15, 0.25); got < 6 {
		t.Errorf("it grows by %.1f dB", got)
	}
	if got := bloom - level(0.005, 0.05); got < 6 {
		t.Errorf("the pick is held down by %.1f dB", got)
	}
}

// The gate as it comes shuts out what a high-gain drive makes of the hiss at rest, and
// opens at once for a softer note.
func TestGateBehindDrive(t *testing.T) {
	kind := Find("noise-gate")
	in := slices.Concat(decibelSine(-24, 1), decibelSine(-44, 1), decibelSine(-30, 1))
	out := play(kind.New(), kind, in, nil)
	gain := func(from, to float64) float64 {
		a, b := int(from*Rate), int(to*Rate)
		return 20 * math.Log10(rootMeanSquare(out[a:b])/rootMeanSquare(in[a:b]))
	}
	if got := gain(1.3, 1.4); got > -25 {
		t.Errorf("0.3 s after the note the hiss is at %.1f dB of itself", got)
	}
	if got := gain(2.02, 2.1); got < -1 {
		t.Errorf("the next note is at %.1f dB of itself", got)
	}
}

// Dirt is not a volume knob.
func TestGritKeepsTheLevel(t *testing.T) {
	kind, in := Find("transistor-compressor"), strums()
	least, most := math.Inf(1), 0.0
	for _, grit := range []float32{0, 25, 50, 75, 100} {
		level := rootMeanSquare(play(kind.New(), kind, in, with(kind, map[string]float32{"grit": grit})))
		least, most = min(least, level), max(most, level)
	}
	if got := 20 * math.Log10(most/least); got > 2 {
		t.Errorf("the grit changes the level by %.1f dB", got)
	}
}

// The tilt leaves its pivot alone and moves the ends apart.
func TestTilt(t *testing.T) {
	kind := Find("tilt")
	lean := map[string]float32{"tilt": 10, "pivot": 700, "level": 0}
	pivot := equalizerGain(kind, 700, lean) // which moves a little, so that all of it stays as loud
	if math.Abs(pivot) > 2 {
		t.Errorf("the pivot moves by %.2f dB", pivot)
	}
	for _, test := range []struct{ frequency, want float64 }{{30, -9.7}, {15000, 9.7}} {
		got := equalizerGain(kind, test.frequency, lean) - pivot
		if math.Abs(got-test.want) > 0.7 {
			t.Errorf("%v Hz: %.2f dB, not %v", test.frequency, got, test.want)
		}
	}
	in := guitar(2, 110, 164.8, 329.6)
	if top := peak(run(t, "tilt", in, 120, map[string]float32{"tilt": 11, "high": 9, "air": 18})); top > 0.89 {
		t.Errorf("hard picks reach %.1f dB with all its highs up", 20*math.Log10(top))
	}
}

// Hum and its harmonics go, a note between them stays, and nothing rings.
func TestHum(t *testing.T) {
	kind := Find("hum")
	for mains, frequency := range []float64{50, 60} {
		set := map[string]float32{"mains": float32(mains), "hiss": 0}
		for _, n := range []float64{1, 2, 3, 7, 12} {
			if got := equalizerGain(kind, n*frequency, set); got > -30 {
				t.Errorf("%v Hz: %.1f dB", n*frequency, got)
			}
		}
		if got := equalizerGain(kind, 3.5*frequency, set); got < -1 {
			t.Errorf("between, at %v Hz: %.1f dB", 3.5*frequency, got)
		}
	}
	// each knob does what it says
	for _, want := range []struct {
		knob        string
		value       float32
		hertz       float64
		least, most float64
	}{{"harmonics", 3, 240, -1, 1}, {"depth", 50, 60, -7, -5}, {"width", 50, 61, -32, -10}, {"width", 5, 61, -3, 0.5}} {
		set := map[string]float32{"hiss": 0, "harmonics": 1, want.knob: want.value}
		if got := equalizerGain(kind, want.hertz, set); got < want.least || got > want.most {
			t.Errorf("%s at %v: %v Hz changes by %.1f dB", want.knob, want.value, want.hertz, got)
		}
	}
	// a note beside a harmonic keeps its body while it rings
	if got := equalizerGain(kind, 98, map[string]float32{"mains": 0, "hiss": 0}); got < -1.5 {
		t.Errorf("a low G loses %.1f dB", got)
	}
	// the hiss under a note that has died goes too
	noise := make([]float32, Rate)
	for i := range noise {
		noise[i] = 0.001 * (testSound[i%2000] + testSound[(i*7919)%20000])
	}
	if decibels := 20 * math.Log10(rootMeanSquare(play(kind.New(), kind, noise, nil))/rootMeanSquare(noise)); decibels > -6 {
		t.Errorf("hiss changes by %.1f dB", decibels)
	}
	in := append(sine(120, 0.3, Rate), make([]float32, Rate/2)...)
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"width": 8}))
	if p := 20 * math.Log10(peak(out[Rate+Rate/5:])); p > -50 {
		t.Errorf("0.2 s after the hum it rings at %.0f dB", p)
	}
}

// What bends the wave may not fold back: of a high note, all that is not a
// harmonic stays far below.
func TestDynamicsAliasing(t *testing.T) {
	const frequency = 4500
	for name, values := range map[string]map[string]float32{
		"optical-compressor": {"warmth": 100}, "transistor-compressor": {"grit": 100, "release": 500}, "sustainer": {"release": 1000}, "exciter": {"highs": 100, "lows": 100},
	} {
		out := settled(Find(name), frequency, 0.3, values)
		loud := at(out, frequency)
		for n := 6; n <= 9; n++ {
			fold := math.Abs(float64(n*frequency) - Rate)
			if fold > Rate/2 {
				continue
			}
			if got := at(out, fold) - loud; got > -50 {
				t.Errorf("%s: harmonic %d folds back to %v Hz at %.0f dB", name, n, fold, got)
			}
		}
	}
}

// Turning any knob from end to end while a note sounds may glide but not
// click, except where a fast attack is what was asked for.
func TestDynamicsKnobs(t *testing.T) {
	in := sine(220, 0.2, 2*Rate)
	for _, name := range []string{"compressor", "optical-compressor", "transistor-compressor", "sustainer", "multi-band-compressor", "limiter", "swell", "transient", "tilt", "exciter", "hum", "widener", "stereo", "level", "graphic-equalizer", "parametric-equalizer"} {
		kind := Find(name)
		for i, parameter := range kind.Parameters {
			var steady float64
			for _, v := range []float32{parameter.Min, parameter.Max} {
				out := play(kind.New(), kind, in, func(_ int, knobs []float32) { knobs[i] = v })
				steady = max(steady, roughness(out[Rate:]))
			}
			out := play(kind.New(), kind, in, func(frame int, knobs []float32) {
				knobs[i] = parameter.Min
				if frame/(Rate/10)%2 == 1 {
					knobs[i] = parameter.Max
				}
			})
			if r := roughness(out[Rate/2:]); r > 1.5*steady+0.01 {
				t.Errorf("%s: turning the %s makes a roughness of %.4f, against %.4f held", name, parameter.Name, r, steady)
			}
		}
	}
}

func TestDynamicsAllocations(t *testing.T) {
	context := Context{Tempo: 120}
	for _, name := range []string{"noise-gate", "compressor", "optical-compressor", "transistor-compressor", "sustainer", "multi-band-compressor", "limiter", "swell", "transient", "tilt", "exciter", "hum", "widener", "stereo"} {
		kind := Find(name)
		block, knobs, left, right := kind.New(), kind.Defaults(), sine(220, 0.5, Frames), sine(220, 0.5, Frames)
		if allocations := testing.AllocsPerRun(100, func() {
			block.Process(left, knobs, &context)
			if stereo, ok := block.(Stereo); ok {
				stereo.ProcessStereo(left, right, knobs, &context)
			}
		}); allocations != 0 {
			t.Errorf("%s allocates %v times a block", name, allocations)
		}
	}
}

// A switch that changes how the gain comes back is no bang under a note that is held.
func TestSwitchOfTimes(t *testing.T) {
	for name, knob := range map[string]string{"compressor": "automatic"} {
		kind := Find(name)
		place := slices.IndexFunc(kind.Parameters, func(p Parameter) bool { return p.Name == knob })
		for _, release := range []float32{100, 1200} {
			for _, amplitude := range []float64{0.04, 0.12, 0.4, 1} {
				for _, frequency := range []float64{82, 110, 440} {
					// how loud every hundredth of a second is, from one to the other after two seconds
					levels := func(from, to float32) (levels []float64) {
						out := play(kind.New(), kind, sine(frequency, amplitude, 5*Rate), func(frame int, knobs []float32) {
							knobs[slices.IndexFunc(kind.Parameters, func(p Parameter) bool { return p.Name == "release" })] = release
							knobs[place] = from
							if frame >= 2*Rate {
								knobs[place] = to
							}
						})
						for at := 2 * Rate; at < len(out); at += Rate / 100 {
							levels = append(levels, 20*math.Log10(peak(out[at-Rate/50:at])))
						}
						return levels
					}
					off, on := levels(0, 0), levels(1, 1)
					for i, turned := range [][]float64{levels(0, 1), levels(1, 0)} {
						worst := -200.0
						for j, v := range turned {
							worst = max(worst, v-max(off[j], on[j]))
						}
						if *table {
							t.Logf("%s, %v ms, %v at %v Hz, to %d: %.2f dB louder", name, release, amplitude, frequency, 1-i, worst)
						}
						if worst > 1.5 {
							t.Errorf("%s, %v ms, %v at %v Hz: turned to %d it is %.1f dB louder than either", name, release, amplitude, frequency, 1-i, worst)
						}
					}
				}
			}
		}
	}
}

// They play on after a frame that is no number.
func TestLevellersRecover(t *testing.T) {
	for _, name := range []string{"compressor", "optical-compressor", "limiter", "noise-gate", "expander"} {
		for _, bad := range []float32{float32(math.NaN()), float32(math.Inf(1))} {
			kind, in := Find(name), sine(220, 0.1, 2*Rate)
			clean := play(kind.New(), kind, in, nil)
			in[Rate/2] = bad
			got, want := peak(unguarded(kind.New(), kind, in, nil)[3*Rate/2:]), peak(clean[3*Rate/2:])
			if math.Abs(got-want) > 0.1*want {
				t.Errorf("%s after %v: %v, not %v", name, bad, got, want)
			}
		}
	}
}

// However fast a knob is turned under a held note, and wherever the others stand, it is never
// louder than where the knob comes by.
func TestTurningIsNoBang(t *testing.T) {
	for _, name := range []string{"compressor", "optical-compressor", "limiter"} {
		kind := Find(name)
		for place, parameter := range kind.Parameters {
			for _, others := range []float32{-1, 0, 1} { // as they come, or all at one end
				for _, amplitude := range []float64{0.04, 0.4} {
					in := sine(110, amplitude, 3*Rate)
					levels := func(turn func(seconds float64) float32) (levels []float64) {
						out := play(kind.New(), kind, in, func(frame int, knobs []float32) {
							for i, p := range kind.Parameters {
								if others >= 0 && p.Name != "gain" && p.Name != "makeup" {
									knobs[i] = p.Min + others*(p.Max-p.Min)
								}
							}
							knobs[place] = turn(float64(frame)/Rate - 1.5)
						})
						for at := Rate; at <= len(out); at += Rate / 100 {
							levels = append(levels, 20*math.Log10(peak(out[at-Rate/50:at])+1e-6))
						}
						return levels
					}
					way := parameter.quarters()
					if len(parameter.Choices) > 0 {
						way = [5]float32{0, 0, 0, 1, 1}
					}
					still := make([]float64, 5)
					for i, value := range way {
						still[i] = slices.Max(levels(func(float64) float32 { return value }))
					}
					for _, seconds := range []float64{0.01, 0.5} {
						for _, down := range []bool{false, true} {
							worst := slices.Max(levels(func(now float64) float32 {
								part := min(max(now/seconds, 0), 1)
								if down {
									part = 1 - part
								}
								return way[int(math.Round(4*part))]
							})) - slices.Max(still)
							if *table {
								t.Logf("%-20s %-10s others %2v, %4v, %4v s, down %-5v: %5.2f dB louder", name, parameter.Name, others, amplitude, seconds, down, worst)
							}
							if worst > 1.5 {
								t.Errorf("%s: %s turned in %v s, down %v, at %v with the others at %v: %.1f dB louder", name, parameter.Name, seconds, down, amplitude, others, worst)
							}
						}
					}
				}
			}
		}
	}
}
