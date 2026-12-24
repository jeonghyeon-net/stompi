package effect

import (
	"math"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// knobIndex returns the index of a knob of a kind.
func knobIndex(kind *Kind, name string) int {
	return slices.IndexFunc(kind.Parameters, func(parameter Parameter) bool { return parameter.Name == name })
}

// noteIndex returns the index of a length in Notes.
func noteIndex(name string) float32 { return float32(slices.Index(Notes, name)) }

// playWith plays a sound through a block of a kind with knobs set by name, at a
// tempo.
func playWith(kind *Kind, block Block, in []float32, tempo float32, set map[string]float32) []float32 {
	knobs := kind.Defaults()
	for name, v := range set {
		knobs[knobIndex(kind, name)] = v
	}
	out := slices.Clone(in)
	context := Context{Tempo: tempo}
	for n := 0; n+Frames <= len(out); n += Frames {
		block.Process(out[n:n+Frames], knobs, &context)
	}
	numbers(out)
	return out
}

// loudestFrame returns the frame of the loudest sample from a frame on.
func loudestFrame(samples []float32, from int) int {
	at := from
	for i := from; i < len(samples); i++ {
		if math.Abs(float64(samples[i])) > math.Abs(float64(samples[at])) {
			at = i
		}
	}
	return at
}

func TestDelayTimes(t *testing.T) {
	kind := Find("delay")
	for _, test := range []struct {
		tempo        float32
		sync         string
		milliseconds float32
		want         float64 // seconds
	}{
		{120, "free", 20, 0.02},
		{120, "free", 400, 0.4},
		{120, "free", 1234, 1.234},
		{120, "free", 2000, 2},
		{120, "1/4", 0, 0.5},
		{120, "1/8.", 0, 0.375},
		{120, "1/8t", 0, 1.0 / 6},
		{120, "1/1", 0, 2},
		{90, "1/4", 0, 2.0 / 3},
		{90, "1/4.", 0, 1},
		{90, "1/4t", 0, 4.0 / 9},
		{90, "1/16t", 0, 1.0 / 9},
		{90, "5/16", 0, 5.0 / 6},
		{90, "1/1", 0, 4.0 / 3}, // 2.67 s is too long: halved
	} {
		in := make([]float32, 3*Rate)
		in[1000] = 1
		out := playWith(kind, kind.New(), in, test.tempo, map[string]float32{"sync": noteIndex(test.sync), "time": max(test.milliseconds, 20), "feedback": 0, "mix": 100})
		// where the echo starts: the filters of the repeats spread it after
		got, top := 1001, math.Abs(float64(out[loudestFrame(out, 1001)]))
		for math.Abs(float64(out[got])) < 0.2*top {
			got++
		}
		got -= 1000
		if want := test.want * Rate; math.Abs(float64(got)-want) > 1 {
			t.Errorf("%s at %v BPM (%v ms): %d frames, want %.1f", test.sync, test.tempo, test.milliseconds, got, want)
		}
	}
}

func init() {
	setup("analog", "rate", map[string]float32{"depth": 100})
	setup("dream", "rate", map[string]float32{"depth": 60})
	setup("dual", "cross", map[string]float32{"feedback": 60})
	setup("stutter", "repeats", map[string]float32{"time": 40}) // the test sound is short
	setup("low-fidelity-delay", "bits", map[string]float32{"rate": 24000})
}

// echoes are the kinds that repeat what is played.
var echoes = []string{"delay", "tape", "analog", "ping-pong", "reverse", "multi-tap", "dual", "ducking", "dream", "filter-delay", "crystals", "low-fidelity-delay",
	"oil-can", "drum-echo", "rack-delay", "raindrops", "dub-echo", "prism-delay"}

// Every knob goes from end to end, and the tempo changes, while a low sine
// plays: the repeats may bend and fade but not click.
func TestDelayKnobsDoNotClick(t *testing.T) {
	in := sine(110, 0.3, 2*Rate)
	for _, name := range append(echoes, "stutter", "tape-loop") {
		kind := Find(name)
		rough := func(turn func(odd bool, knobs []float32, context *Context)) float64 {
			block, knobs, context := kind.New(), kind.Defaults(), Context{Tempo: 120}
			out := slices.Clone(in)
			for n := 0; n+Frames <= len(out); n += Frames {
				turn(n/(Rate/3)%2 == 1, knobs, &context)
				block.Process(out[n:n+Frames], knobs, &context)
			}
			return roughness(out[Rate/2:])
		}
		check := func(what string, turned, held float64) {
			if turned > 0.012 && turned > 3.5*held {
				t.Errorf("%s: turning %s makes a roughness of %.4f, %.4f held", name, what, turned, held)
			}
		}
		for i, parameter := range kind.Parameters {
			least := rough(func(_ bool, knobs []float32, _ *Context) { knobs[i] = parameter.Min })
			most := rough(func(_ bool, knobs []float32, _ *Context) { knobs[i] = parameter.Max })
			check(parameter.Name, rough(func(odd bool, knobs []float32, _ *Context) {
				if knobs[i] = parameter.Min; odd {
					knobs[i] = parameter.Max
				}
			}), max(least, most))
		}
		sync := knobIndex(kind, "sync")
		if sync < 0 {
			continue
		}
		check("the tempo", rough(func(odd bool, knobs []float32, context *Context) {
			knobs[sync] = noteIndex("1/8.")
			if context.Tempo = 120; odd {
				context.Tempo = 90
			}
		}), rough(func(_ bool, knobs []float32, _ *Context) { knobs[sync] = noteIndex("1/8.") }))
	}
}

// Whatever is played, with the feedback and the resonance all the way up, the
// repeats stay bounded, and once it stops they die away.
func TestDelayFeedbackStaysBounded(t *testing.T) {
	loud := guitar(8, 110, 82.4)
	for i := range loud {
		loud[i] = max(-1, min(4*loud[i], 1))
	}
	in := append(loud, make([]float32, 50*Rate)...)
	for _, name := range echoes {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			kind := Find(name)
			for _, milliseconds := range []float32{20, 150, 2000} {
				set := map[string]float32{"time": milliseconds, "feedback": 200, "mix": 100, "low": guitarLow, "high": guitarHigh, "resonance": 20}
				knobs := kind.Defaults()
				for i, parameter := range kind.Parameters {
					if v, ok := set[parameter.Name]; ok {
						knobs[i] = min(v, parameter.Max)
					}
				}
				out := play(kind.New(), kind, in, func(_ int, turned []float32) { copy(turned, knobs) })
				if p := peak(out); p > 8 {
					t.Errorf("at %v ms it reaches %.2f", milliseconds, p)
				}
				if p := peak(out[len(out)-Rate:]); p > 1e-4 {
					t.Errorf("at %v ms it still makes %.1f dB after 50 s", milliseconds, 20*math.Log10(p))
				}
			}
		})
	}
}

// Up to a mix of 60 % the dry sound stays, so a guitar may get louder by 3 dB, but hardly
// softer. Below 100 % of feedback the repeats fade, with any number of heads.
func TestDelaysKeepTheLoudness(t *testing.T) {
	in := guitar(6, 110, 82.4, 146.8, 196, 123.5, 98)
	for i := range in {
		in[i] *= 0.2
	}
	power := func(samples []float32) (sum float64) {
		for _, v := range samples {
			sum += float64(v) * float64(v)
		}
		return sum
	}
	for _, name := range []string{"delay", "tape", "analog", "ducking", "filter-delay", "low-fidelity-delay", "reverse"} {
		kind := Find(name)
		for _, mix := range []float32{kind.Parameters[knobIndex(kind, "mix")].Default, 60} {
			if name == "ducking" && mix == 60 {
				continue // its repeats stay down while someone plays
			}
			out := playWith(kind, kind.New(), in, 120, map[string]float32{"mix": mix})
			if decibels := 10 * math.Log10(power(out)/power(in)); decibels < -2 || decibels > 3 {
				t.Errorf("%s with a mix of %.0f %% changes the loudness by %+.1f dB", name, mix, decibels)
			}
		}
	}
	quiet := append(guitar(1, 110), make([]float32, 5*Rate)...)
	for _, name := range []string{"tape", "analog"} {
		kind := Find(name)
		for heads := range 5 {
			set := map[string]float32{"feedback": 90, "mix": 100}
			if name == "tape" {
				set["heads"] = float32(heads)
			}
			out := playWith(kind, kind.New(), quiet, 120, set)
			if early, late := power(out[2*Rate:3*Rate]), power(out[5*Rate:]); late > early/2 {
				t.Errorf("%s, heads %v: the repeats do not fade, %.1f dB in 3 s", name, heads, 10*math.Log10(late/early))
			}
		}
	}
}

// With one note after the other, and with all of the feedback, the repeats pile up, but not
// far above the guitar.
func TestDelaysDoNotDrownTheGuitar(t *testing.T) {
	for _, length := range []int{Rate / 8, Rate / 2} {
		var in []float32
		for i := range 8 * Rate / length {
			in = append(in, strum(0.5, 196*math.Exp2(float64(i*5%12)/12))[:length]...)
		}
		for i := range in {
			in[i] *= 0.2
		}
		for _, name := range echoes {
			kind := Find(name)
			end := kind.Parameters[knobIndex(kind, "feedback")].Max
			for what, set := range map[string]map[string]float32{"by itself": nil, "with all of the feedback": {"feedback": end}} {
				out := playWith(kind, kind.New(), in, 120, set)
				if louder := 10 * math.Log10(energy(out, 2, 8)/energy(in, 2, 8)); louder > 4.8 {
					t.Errorf("%s %s is %.1f dB louder with a note every %d ms", name, what, louder, 1000*length/Rate)
				}
			}
		}
	}
}

// A new time may cut into a long stretch of the reverse delay, but not make it click.
func TestReverseChangesItsTime(t *testing.T) {
	in, kind := sine(165, 0.25, 9*Rate), Find("reverse")
	for _, sync := range []string{"1/8", "1/16"} {
		out := play(kind.New(), kind, in, func(frame int, knobs []float32) {
			if knobs[knobIndex(kind, "sync")] = noteIndex("1/1"); frame > 5*Rate {
				knobs[knobIndex(kind, "sync")] = noteIndex(sync)
			}
		})
		if rough := roughness(out[4*Rate:]); rough > 0.002 {
			t.Errorf("from 1/1 to %s it makes a roughness of %.4f", sync, rough)
		}
	}
}

// Every one of many quick notes is heard in the stutter, at once and as loud as it was.
func TestStutterHearsEveryNote(t *testing.T) {
	const length = Rate / 4
	in := make([]float32, 0, 32*length)
	for i := range 32 {
		in = append(in, strum(0.25, 196*math.Exp2(float64(i*5%12)/12))[:length]...)
	}
	for _, gain := range []float32{0.35, 1} {
		quiet := slices.Clone(in)
		for i := range quiet {
			quiet[i] *= gain
		}
		out := playWith(Find("stutter"), newStutter(), quiet, 120, nil)
		for i := range 32 {
			at := float64(i) / 4
			start, whole := energy(out, at, at+0.06)/energy(quiet, at, at+0.06), energy(out, at, at+0.25)/energy(quiet, at, at+0.25)
			if start < 0.5 || whole < 0.25 || whole > 4 {
				t.Errorf("note %d starts %.1f dB louder and is %.1f dB louder", i, 10*math.Log10(start), 10*math.Log10(whole))
			}
		}
	}
}

// Soft notes between loud ones are heard in the stutter too, and none is late once its pick
// is over.
func TestStutterHearsSoftNotes(t *testing.T) {
	for _, length := range []int{Rate / 8, Rate / 4, Rate / 2} {
		var in []float32
		for i := range 6 * Rate / length {
			note := strum(0.5, 196*math.Exp2(float64(i*5%12)/12))[:length]
			for j := range note {
				if note[j] *= min(1, float32(length-j)/240); i%2 == 1 {
					note[j] *= 0.32
				}
			}
			in = append(in, note...)
		}
		out := playWith(Find("stutter"), newStutter(), in, 120, nil)
		for i := 2; i < len(in)/length; i++ { // it has to hear that notes come quickly
			from := i*length + 23*Rate/1000
			var both, played, heard float64
			for j := from; j < from+Rate/25; j++ {
				a, b := float64(in[j]), float64(out[j])
				both, played, heard = both+a*b, played+a*a, heard+b*b
			}
			if like := both / math.Sqrt(played*heard); like < 0.9 {
				t.Errorf("of notes every %d ms, number %d is not heard live: likeness %.2f", 1000*length/Rate, i, like)
			}
		}
	}
}

// A note that a hand chokes behind a drive is no soft stroke: the stutter goes on firing in
// the pause.
func TestStutterFiresAfterChokes(t *testing.T) {
	for _, drive := range []string{"overdrive", "distortion", "fuzz"} {
		for _, step := range []float64{60.0 / 2 / 120, 60.0 / 2 / 140} {
			for _, choke := range []float64{0.05, 0.12} { // seconds down to -60 dB
				var in []float32
				length := int(step * Rate)
				for i := range 16 {
					note := strum(0.4, 98*math.Exp2(float64(i*5%12)/12))[:length]
					for j := length / 2; j < length; j++ {
						note[j] *= float32(math.Pow(10, -3*float64(j-length/2)/Rate/choke))
					}
					in = append(in, note...)
				}
				driven := playWith(Find(drive), Find(drive).New(), in, 120, nil)
				out := playWith(Find("stutter"), newStutter(), driven, 120, nil)
				fired := 0
				for i := 2; i < 16; i++ {
					at := float64(i*length) / Rate
					if energy(out, at+0.75*step, at+step)/step*4 > 0.03*energy(driven, at, at+step/2)/step*2 {
						fired++
					}
				}
				if fired < 13 {
					t.Errorf("%s, a note every %.0f ms, choked in %.0f: only %d of 14 pauses are filled", drive, 1000*step, 1000*choke, fired)
				}
			}
		}
	}
}

// While someone plays one note after the other, the repeats of the ducking delay stay
// under them, but are heard, and flood in after the last one; with the knob all the way
// up they are gone.
func TestDuckingInARiff(t *testing.T) {
	for _, length := range []int{Rate / 8, Rate / 4, Rate / 2} {
		var in []float32
		for i := range 4 * Rate / length {
			in = append(in, strum(0.5, 196*math.Exp2(float64(i*5%12)/12))[:length]...)
		}
		in = append(in, make([]float32, Rate)...)
		levels := func(duck float32) (playing, after float64) {
			out := playWith(Find("ducking"), newDucking(), in, 120, map[string]float32{"mix": 100, "duck": duck})
			return energy(out, 1, 4), energy(out, 4, 4.3) * 10
		}
		level := func(duck float32) float64 { playing, _ := levels(duck); return playing }
		own := Find("ducking").Defaults()[knobIndex(Find("ducking"), "duck")]
		if down := 10 * math.Log10(level(own)/level(0)); down < -14 || down > -4 {
			t.Errorf("with a note every %d ms the repeats are %.1f dB louder", 1000*length/Rate, down)
		}
		playing, after := levels(own)
		if rise := 10 * math.Log10(after/playing); rise < 12 {
			t.Errorf("after notes of %d ms the repeats rise by %.1f dB only", 1000*length/Rate, rise)
		}
		if down := 10 * math.Log10(level(100)/level(0)); down > -12 {
			t.Errorf("with a note every %d ms and all of the duck the repeats are %.1f dB louder", 1000*length/Rate, down)
		}
	}
}

// The repeats of the ducking delay are as far down for a soft guitar as for a loud one.
func TestDuckingFollowsTheGuitar(t *testing.T) {
	for _, gain := range []float64{0.35, 1, 2.8} {
		in := sine(220, 0.15*gain, Rate)
		level := func(duck float32) float64 {
			out := playWith(Find("ducking"), newDucking(), in, 120, map[string]float32{"mix": 100, "duck": duck})
			return energy(out, 0.5, 1)
		}
		if down := 10 * math.Log10(level(58)/level(0)); down < -18 || down > -13 {
			t.Errorf("with a gain of %v the repeats are %.1f dB louder while someone plays", gain, down)
		}
	}
}

// Past 100 % the analog delay and the tape sing on, by themselves, for as long
// as they are fed, about as loud as the guitar was.
func TestDelaysSing(t *testing.T) {
	in := append(guitar(1, 110), make([]float32, 4*Rate)...)
	for _, name := range []string{"analog", "tape"} {
		out := playWith(Find(name), Find(name).New(), in, 120, map[string]float32{"feedback": 120, "mix": 100})
		if p := peak(out[4*Rate:]); p < 0.06 || p > 0.5 {
			t.Errorf("%s sings at %.2f", name, p)
		}
	}
}

// Repeats that pile up are held where they go round, not only where they are heard: turned
// down, no delay gets louder than one that is left alone, and none grows when nobody plays.
func TestDelaysStayHeld(t *testing.T) {
	const turned, window = 10 * Rate, Rate / 4
	in := make([]float32, 0, 15*Rate)
	for len(in) < cap(in) {
		in = append(in, guitar(1, 110, 165)...)
	}
	for _, kind := range Kinds() {
		index := knobIndex(kind, "feedback")
		if kind.Group != "delay" || index < 0 || slices.Contains([]string{"prism-delay", "reverse", "rack-delay"}, kind.Name) {
			continue // the loops of these three open by 2 to 4 dB
		}
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			most := kind.Parameters[index].Max
			with := func(in []float32, after float32) []float32 {
				return play(kind.New(), kind, in, func(at int, knobs []float32) {
					if knobs[index] = most; at >= turned {
						knobs[index] = after
					}
				})
			}
			alone := with(in, most)
			for _, after := range []float32{0.7 * most, 0.4 * most, 0} {
				out := with(in, after)
				for at := turned; at+window <= len(out); at += window {
					if louder := 20 * math.Log10(rootMeanSquare(out[at:at+window])/rootMeanSquare(alone[at:at+window])); louder > 1.5 {
						t.Errorf("turned down to %.0f, it is %.1f dB louder %.2f s later", after, louder, float64(at-turned)/Rate)
						break
					}
				}
			}
			stopped := slices.Clone(in)
			clear(stopped[turned:])
			out := with(stopped, most)
			before := 0.0
			for at := turned - 4*Rate; at < turned; at += Rate {
				before = max(before, rootMeanSquare(out[at:at+Rate]))
			}
			for at := turned; at+Rate <= len(out); at += Rate {
				if louder := 20 * math.Log10(rootMeanSquare(out[at:at+Rate])/before); louder > 1.5 {
					t.Errorf("%d s after the last note it is %.1f dB louder", (at-turned)/Rate, louder)
				}
			}
		})
	}
}

// echoAt returns the frames at which a click comes back, louder than a
// third of the loudest.
func echoAt(samples []float32) (at []int) {
	least := 0.33 * peak(samples)
	for i := 0; i < len(samples); i++ {
		if math.Abs(float64(samples[i])) > least {
			at = append(at, i)
			i += Rate / 200
		}
	}
	return at
}

func TestDelayPatterns(t *testing.T) {
	const milliseconds = Rate / 1000
	for _, test := range []struct {
		name        string
		set         map[string]float32
		left, right []int
	}{
		{"ping-pong", map[string]float32{"time": 200, "width": 100, "feedback": 70}, []int{200, 600}, []int{400, 800}},
		{"ping-pong", map[string]float32{"time": 200, "width": 0, "feedback": 70}, []int{200, 400, 600}, []int{200, 400, 600}},
	} {
		test.set["mix"] = 100
		if i := knobIndex(Find(test.name), "high"); i >= 0 {
			test.set["low"], test.set["high"] = guitarLow, guitarHigh
		}
		kind := Find(test.name)
		knobs := kind.Defaults()
		for name, v := range test.set {
			knobs[knobIndex(kind, name)] = v
		}
		left, right := make([]float32, Rate*9/10), make([]float32, Rate*9/10)
		left[0], right[0] = 1, 1
		stereo := kind.New().(Stereo)
		for n := 0; n+Frames <= len(left); n += Frames {
			stereo.ProcessStereo(left[n:n+Frames], right[n:n+Frames], knobs, &Context{Tempo: 120})
		}
		for side, want := range [2][]int{test.left, test.right} {
			got := echoAt([][]float32{left, right}[side])
			ok := len(got) >= len(want)
			for i := range want {
				ok = ok && got[i]-want[i]*milliseconds >= -1 && got[i]-want[i]*milliseconds <= 3
			}
			if !ok {
				t.Errorf("%s %v: side %d repeats at frames %v, want %v ms", test.name, test.set, side, got, want)
			}
		}
	}
}

// Each jack plays both delays of the dual one, the left one high and the right one low, and
// the taps of the other are high and low in turns.
func TestDelaysHighAndLow(t *testing.T) {
	const milliseconds = Rate / 1000
	for _, test := range []struct {
		name      string
		set       map[string]float32
		high, low []int
	}{
		{"dual", map[string]float32{"time": 300, "right": 500, "feedback": 0}, []int{300}, []int{500}},
		{"dual", map[string]float32{"time": 300, "sync-right": noteIndex("1/8"), "feedback": 80, "cross": 100}, []int{300, 550}, []int{250, 550}},
		{"multi-tap", map[string]float32{"time": 600, "pattern": 0, "shape": 0, "feedback": 0}, []int{200, 400, 600}, []int{100, 300, 500}},
	} {
		test.set["mix"], test.set["low"], test.set["high"] = 100, guitarLow, guitarHigh
		out := playWith(Find(test.name), Find(test.name).New(), click(1), 120, test.set)
		for frequency, want := range map[float64][]int{4000: test.high, 150: test.low} {
			heard := around(out, frequency, 1)
			for _, at := range want {
				from := (at - 25) * milliseconds
				if loudest := loudestFrame(heard[:from+60*milliseconds], from) - at*milliseconds; loudest < -2*milliseconds || loudest > 8*milliseconds ||
					math.Abs(float64(heard[at*milliseconds+loudest])) < 0.3*peak(heard) {
					t.Errorf("%s %v: around %v Hz nothing comes after %d ms", test.name, test.set, frequency, at)
				}
			}
		}
	}
}

// loudestTone returns the frequency of the loudest tone, by bins of 6 Hz.
func loudestTone(samples []float32) float64 {
	const count = 8192
	transform := signal.NewTransform(count)
	spectrum, frame := make([]float32, count), make([]float32, count)
	for i := range frame {
		frame[i] = samples[i] * float32(0.5-0.5*math.Cos(2*math.Pi*float64(i)/count))
	}
	transform.Forward(spectrum, frame)
	best, most := 0, float32(0)
	for k := 1; k < count/2; k++ {
		real := k&^3<<1 | k&3
		if p := spectrum[real]*spectrum[real] + spectrum[real+4]*spectrum[real+4]; p > most {
			best, most = k, p
		}
	}
	return float64(best) * Rate / count
}

func TestCrystalsPitch(t *testing.T) {
	in := sine(440, 0.3, 2*Rate)
	for _, direction := range []float32{0, 1} {
		for pitch, want := range []float64{880, 660, 660, 220, 880} {
			set := map[string]float32{"pitch": float32(pitch), "direction": direction, "feedback": 0, "mix": 100, "grain": 300, "low": guitarLow, "high": 7500}
			out := playWith(Find("crystals"), newCrystalsLeft{newCrystals()}, in, 120, set)
			if frequency := loudestTone(out[Rate:]); math.Abs(frequency-want) > 8 {
				t.Errorf("pitch %d, direction %v: 440 Hz comes back at %.0f Hz, want %.0f", pitch, direction, frequency, want)
			}
		}
	}
}

// newCrystalsLeft is only the left side of it.
type newCrystalsLeft struct{ *crystals }

func (k newCrystalsLeft) Process(samples, knobs []float32, context *Context) {
	k.ProcessStereo(samples, slices.Clone(samples), knobs, context)
}

// A new time bends the pitch of a tape, and leaves that of a digital delay.
func TestTimeBendsPitch(t *testing.T) {
	in := sine(440, 0.1, 3*Rate)
	for name, bends := range map[string]bool{"delay": false, "tape": true, "analog": true} {
		kind := Find(name)
		set := map[string]float32{"feedback": 0, "mix": 100, "wow": 0, "flutter": 0, "depth": 0, "low": guitarLow}
		knobs := kind.Defaults()
		for i, parameter := range kind.Parameters {
			if v, ok := set[parameter.Name]; ok {
				knobs[i] = v
			}
		}
		out := play(kind.New(), kind, in, func(frame int, turned []float32) {
			copy(turned, knobs)
			if turned[0] = 300; frame > 3*Rate/2 {
				turned[0] = 600
			}
		})
		lowest := loudestTone(out[3*Rate/2+4000:])
		if (lowest < 330) != bends {
			t.Errorf("%s: while the time grows, 440 Hz comes back at %.0f Hz", name, lowest)
		}
	}
}

func TestDuckingGetsOutOfTheWay(t *testing.T) {
	in := append(sine(220, 0.5, Rate), make([]float32, Rate)...)
	kind := Find("ducking")
	level := func(duck float32) (playing, after float64) {
		out := playWith(kind, kind.New(), in, 120, map[string]float32{"mix": 100, "duck": duck, "release": 100})
		return peak(out[Rate/2 : Rate]), peak(out[Rate*5/4 : Rate*3/2])
	}
	upPlaying, upAfter := level(0)
	playing, after := level(100)
	if playing > 0.02*upPlaying || after < 0.8*upAfter {
		t.Errorf("ducked %.3f of %.3f while playing, %.3f of %.3f after", playing, upPlaying, after, upAfter)
	}
}

// In mono, both sides added, the repeats must not cancel.
func TestDelaysInMono(t *testing.T) {
	in := guitar(3, 110, 196, 329.6)
	for _, name := range echoes {
		kind := Find(name)
		widened, ok := kind.New().(*widened)
		if !ok {
			continue
		}
		knobs := kind.Defaults()
		knobs[knobIndex(kind, "mix")] = 100
		knobs[knobIndex(kind, "feedback")] = 70 // with less, the side that repeats first is louder
		left, right := slices.Clone(in), slices.Clone(in)
		for n := 0; n+Frames <= len(left); n += Frames {
			widened.ProcessStereo(left[n:n+Frames], right[n:n+Frames], knobs, &Context{Tempo: 120})
		}
		numbers(left, right)
		var sides, sum, leftSum, rightSum float64
		for i := range left {
			a, b := float64(left[i]), float64(right[i])
			leftSum, rightSum = leftSum+a*a, rightSum+b*b
			sides += (a*a + b*b) / 2
			sum += (a + b) * (a + b) / 4
		}
		if decibels := 10 * math.Log10(sum/sides); decibels < -4 {
			t.Errorf("%s loses %.1f dB in mono", name, decibels)
		}
		if decibels := 10 * math.Log10(leftSum/rightSum); math.Abs(decibels) > 3.5 {
			t.Errorf("%s leans to a side by %.1f dB", name, decibels)
		}
	}
}

// Driven hard, a delay may make harmonics, but nothing between them.
func TestDelaysDoNotAlias(t *testing.T) {
	for name, set := range map[string]map[string]float32{
		"tape":     {"heads": 0, "drive": 24, "wow": 0, "flutter": 0, "age": 0},
		"analog":   {"drive": 20, "depth": 0},
		"crystals": {"high": 7500, "direction": 1},
	} {
		in := sine(4100, 0.5, 2*Rate)
		kind := Find(name)
		set["mix"], set["feedback"], set["time"] = 100, 0, 100
		block := kind.New()
		if name == "crystals" {
			block = newCrystalsLeft{newCrystals()}
		}
		out := playWith(kind, block, in, 120, set)[Rate:]
		// everything but the harmonics of the tone, or of its octave
		power := func(frequency float64) (sum float64) {
			var real, imaginary float64
			for i, v := range out[:Rate/2] {
				w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/(Rate/2))
				real += float64(v) * w * math.Cos(2*math.Pi*frequency*float64(i)/Rate)
				imaginary += float64(v) * w * math.Sin(2*math.Pi*frequency*float64(i)/Rate)
			}
			return real*real + imaginary*imaginary
		}
		tone, worst := max(power(4100), power(8200)), 0.0
		for n := 3; n <= 13; n++ {
			f := math.Mod(4100*float64(n), Rate)
			if f = min(f, Rate-f); math.Mod(f, 4100) > 1 {
				worst = max(worst, power(f))
			}
		}
		t.Logf("%s: the loudest alias is at %.0f dB", name, 10*math.Log10(worst/tone))
		if worst > 1e-5*tone {
			t.Errorf("%s: an alias at %.0f dB", name, 10*math.Log10(worst/tone))
		}
	}
}

func TestTimeBlocksDoNotAllocate(t *testing.T) {
	for _, name := range append(echoes, "stutter", "looper", "reverb", "octaver", "tape-loop", "slap-room", "open-piano",
		"choir-reverb", "fuzz-reverb", "melting-reverb", "snowfall") {
		kind := Find(name)
		block, knobs := kind.New(), kind.Defaults()
		samples := guitar(0.1, 110)[:Frames]
		context := Context{Tempo: 120}
		if n := testing.AllocsPerRun(100, func() { block.Process(samples, knobs, &context) }); n != 0 {
			t.Errorf("%s allocates %v times a block", name, n)
		}
	}
}
