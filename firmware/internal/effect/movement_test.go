package effect

import (
	"math"
	"slices"
	"testing"
)

func init() {
	swaying = append(swaying, "bucket-chorus", "studio-chorus")
	// what is loud gets through a pushed tremolo
	for _, knob := range []string{"rate", "depth", "lag"} {
		setup("tube-tremolo", knob, map[string]float32{"depth": 100, "drive": 9})
	}
	setup("vibrato", "human", map[string]float32{"depth": 100})
	setup("bucket-chorus", "spread", map[string]float32{"depth": 100})
	setup("bucket-chorus", "sync", map[string]float32{"mode": 1, "depth": 100})
	setup("random-phaser", "rate", map[string]float32{"sync": 0})
	setup("random-phaser", "spread", map[string]float32{"range": 100})
	measured["vibrato wait"] = true // TestVibratoWaits
	musical["trill"] = true         // of notes, as chord is
	setup("organ", "percussion", map[string]float32{"twelfth": 0})
	setup("choir", "attack", map[string]float32{"dry": 0})
	setup("choir", "vowel", map[string]float32{"dry": 0})
	setup("choir", "low", map[string]float32{"dry": 0})
	setup("choir", "crowd", map[string]float32{"dry": 0})
	setup("choir", "high", map[string]float32{"dry": 0})
	setup("chord-synthesizer", "attack", map[string]float32{"dry": 0})
	setup("bells", "rate", map[string]float32{"sway": 100})
	setup("theremin", "rate", map[string]float32{"vibrato": 100})
	setup("game-console", "trill", map[string]float32{"decay": 4000, "hit": 0})
	setup("game-console", "speed", map[string]float32{"decay": 4000, "hit": 0})
	setup("glitch", "rate", map[string]float32{"sync": 0, "chance": 100})
	setup("glitch", "what", map[string]float32{"chance": 100, "pieces": 8})
	setup("glitch", "sync", map[string]float32{"chance": 100})
	setup("glitch", "pieces", map[string]float32{"chance": 100})
	setup("glitch", "spread", map[string]float32{"chance": 100})
	byNature["organ"], byNature["bells"], byNature["chord-synthesizer"] = 4, 6, 7 // have to hear the notes first
	byNature["theremin"], byNature["game-console"] = 32, 32                       // have to hear the pitch first
	for _, knob := range bending {
		measured[knob.kind+" "+knob.name] = true
	}
}

// bending are knobs that TestMovementBends looks after, since the bands of the other
// test hardly hear a pitch that sways.
var bending = []struct {
	kind, name string
	delay      func(Stereo) float32
}{
	{"bucket-chorus", "rate", func(block Stereo) float32 { return block.(*bucketChorus).sides[0].at.now }},
	{"bucket-chorus", "depth", func(block Stereo) float32 { return block.(*bucketChorus).sides[0].at.now }},
	{"studio-chorus", "rate", func(block Stereo) float32 { return block.(*studioChorus).voices[0].at.now }},
	{"studio-chorus", "depth", func(block Stereo) float32 { return block.(*studioChorus).voices[0].at.now }},
}

func TestMovementBends(t *testing.T) {
	for _, test := range bending {
		kind := Find(test.kind)
		index := knob(t, kind, test.name)
		p := kind.Parameters[index]
		middle := (p.Min + p.Max) / 2
		if p.Log {
			middle = float32(math.Sqrt(float64(p.Min * p.Max)))
		}
		var bends [3]float64
		for i, value := range []float32{p.Min, middle, p.Max} {
			block, knobs := kind.New().(*widened).Stereo, kind.Defaults()
			knobs[index] = value
			var last float64
			for at := 0; at < 25*Rate; at += span {
				var left, right [span]float32
				block.ProcessStereo(left[:], right[:], knobs, &Context{Tempo: 120})
				now := float64(test.delay(block))
				if at > Rate {
					bends[i] = max(bends[i], math.Abs(1200*math.Log2(1-(now-last)/span)))
				}
				last = now
			}
		}
		t.Logf("%-16s %-6s %5.1f, %5.1f and %5.1f cents", test.kind, test.name, bends[0], bends[1], bends[2])
		if bends[1]-bends[0] < 6 || bends[2]-bends[1] < 12 || bends[2]-bends[0] < 25 {
			t.Errorf("%s of %s bends the pitch by %.1f, %.1f and %.1f cents only", test.name, test.kind, bends[0], bends[1], bends[2])
		}
	}
}

// A held note begins to sway when the knob says, and each note anew.
func TestVibratoWaits(t *testing.T) {
	kind := Find("vibrato")
	for _, test := range []struct{ wait, still, full float32 }{{0, 0, 0}, {200, 0.2, 0.7}, {800, 0.75, 1.6}} {
		vibrato, knobs := newVibrato(), kind.Defaults()
		knobs[knob(t, kind, "wait")] = test.wait
		note := strum(2, 220)
		in := append(note, note...)
		for at := 0; at+span <= len(in); at += span {
			vibrato.ProcessStereo(in[at:at+span], make([]float32, span), knobs, &Context{})
			second := float32(at%len(note)) / Rate
			if sway := vibrato.grown[1]; second > 0.15 && second < test.still && sway > 0.1 || second > test.full && sway < 0.9 {
				t.Fatalf("waits %v ms: %.2f of the depth after %.2f s", test.wait, sway, second)
			}
		}
	}
}

// Every stroke of steady strumming is heard, and strings that only ring are not.
func TestStrokes(t *testing.T) {
	count := func(in []float32) int {
		strokes := newStrokes()
		for _, v := range append(make([]float32, Rate/10), in...) {
			strokes.next(0.3 * v)
		}
		return strokes.onsets
	}
	for _, chord := range [][]float64{{146.8}, {82.4, 123.5, 164.8, 207.7, 246.9, 329.6}, {98, 123.5, 146.8, 196, 246.9, 392}, {110, 116.5, 220, 233.1}} {
		if n := count(strum(3, chord...)); n != 1 {
			t.Errorf("%v is struck once, not %d times", chord, n)
		}
		for _, seconds := range []float64{0.125, 0.25} {
			one, in := strum(seconds, chord...), []float32(nil)
			for i := range Rate / 100 { // the pick damps the strings
				one[len(one)-1-i] *= min(float32(i)/(Rate/200), 1) * 0.5
			}
			for range 16 {
				in = append(in, one...)
			}
			if n := count(in); n < 15 || n > 16 {
				t.Errorf("%v is struck 16 times, not %d, every %v s", chord, n, seconds)
			}
		}
	}
}

// The voices sing each note of a chord in tune, and hardly any that nobody plays.
func TestChordVoices(t *testing.T) {
	sine := map[string]float32{"sub-octave": 0, "fifth": 0, "unison": 100, "octave": 0, "twelfth": 0, "top": 0, "percussion": 0, "chorus": 0, "drive": 0}
	for _, test := range []struct{ notes, others []float64 }{
		{[]float64{41.2}, []float64{55, 61.7, 110}},
		{[]float64{82.4, 123.5, 164.8, 207.7, 246.9, 329.6}, []float64{98, 146.8, 185, 220, 277.2, 293.7}},
		{[]float64{110, 164.8, 196, 261.6, 329.6}, []float64{82.4, 130.8, 146.8, 233.1, 293.7}},
	} {
		output := playWith(Find("organ"), Find("organ").New(), strum(2, test.notes...), 120, sine)[Rate/3:]
		var most, least, stray float64
		least = 1
		for _, note := range test.notes {
			// a second, in which none of them turns into another
			level := toneIn(output[:Rate], note)
			most, least = max(most, level), min(least, level)
			if cents, _ := followPartial(output, note); math.Abs(cents) > 6 {
				t.Errorf("%.1f of %v is %.1f cents off", note, test.notes, cents)
			}
		}
		for _, other := range test.others {
			stray = max(stray, toneIn(output[:Rate], other))
		}
		t.Logf("%v: the quietest is %.1f dB below the loudest, and others %.1f dB", test.notes, 20*math.Log10(most/least), 20*math.Log10(most/stray))
		if least < 0.12*most || stray > 0.05*most {
			t.Errorf("%v: at %.4f to %.4f, and others at %.4f", test.notes, least, most, stray)
		}
	}
}

// A sub octave never silences a string that plays the same note, however both are struck.
func TestSubOctaveStays(t *testing.T) {
	in, turned := strum(0.25, 220), float32(1)
	low := strum(0.25, 110)
	for len(in) < 3*Rate {
		for i, v := range in[:len(low)] {
			in = append(in, v+turned*low[i])
		}
		turned = -turned
	}
	for _, name := range []string{"organ", "chord-synthesizer"} {
		output := playWith(Find(name), Find(name).New(), in, 120, nil)
		least, most := math.Inf(1), 0.0
		for at := Rate; at < len(in); at += Rate / 4 {
			level := toneIn(output[at+Rate/20:at+Rate/4], 110)
			least, most = min(least, level), max(most, level)
		}
		if most > 1.6*least {
			t.Errorf("%s: the lowest note is %.1f dB louder in some strokes than in others", name, 20*math.Log10(most/least))
		}
	}
}

// Strings that ring on and beat against each other do not strike a bell again, and one
// that a finger hammers on without a pick does.
func TestBellsAreStruckOnce(t *testing.T) {
	kind := Find("bells")
	strikes := func(in []float32, from float64) (count int, rest float64) {
		bells, knobs := newBells(), kind.Defaults()
		knobs[knob(t, kind, "decay")], knobs[knob(t, kind, "sway")] = 300, 0
		var before [chordBands]float32
		var most float64
		for at := 0; at+span <= len(in); at += span {
			left := slices.Clone(in[at : at+span])
			bells.ProcessStereo(left, slices.Clone(left), knobs, &Context{})
			for k := range bells.bars {
				now := bells.bars[k].brisk
				if at > int(from*Rate) && now > before[k]+0.1 && now > 0.97 && bells.chord.voices[k].gain > 0.0005 {
					count++
				}
				before[k] = now
			}
			for _, v := range left {
				most = max(most, math.Abs(float64(v)))
				if at > Rate {
					rest = max(rest, math.Abs(float64(v)))
				}
			}
		}
		return count, 20 * math.Log10(rest/most+1e-9)
	}
	for _, chord := range [][]float64{{82.4, 123.5, 164.8, 207.7, 246.9, 329.6}, {98, 123.5, 146.8, 196, 246.9, 392}, {110, 116.5, 220, 233.1}} {
		if count, rest := strikes(strum(3, chord...), 0.2); count > 0 || rest > -30 {
			t.Errorf("%v: struck %d times while it rings, at %.1f dB after a second", chord, count, rest)
		}
	}
	in, hammered := strum(1.5, 220), sine(293.7, 0.1, Rate*3/2)
	for i := range in {
		on := min(max(float32(i-Rate/2)/(0.03*Rate), 0), 1)
		in[i] = (1-on)*in[i] + on*hammered[i]
	}
	if count, _ := strikes(in, 0.4); count == 0 {
		t.Error("a note without a pick is not struck")
	}
}

// The console plays the notes of a guitar in tune.
func TestGameConsoleIsInTune(t *testing.T) {
	set := map[string]float32{"trill": 0, "hit": 0, "wave": 2, "decay": 4000}
	for note := 40; note <= 84; note += 4 {
		frequency := 440 * math.Exp2(float64(note-69)/12)
		output := playWith(Find("game-console"), Find("game-console").New(), strum(1.5, frequency), 120, set)
		if cents, _ := followPartial(output[Rate/4:], frequency); math.Abs(cents) > 3 {
			t.Errorf("%.1f Hz is %.1f cents off", frequency, cents)
		}
	}
}

// A sound that breaks off leaves the last note where it was.
func TestNotesDoNotJumpAtTheEnd(t *testing.T) {
	for at := range Rate / 50 {
		if at%97 != 0 {
			continue
		}
		in := append(strum(1, 146.8)[:Rate*9/10+at], make([]float32, Rate/2)...)
		theremin, console := newTheremin().(*theremin), newGameConsole().(*gameConsole)
		for from := 0; from+Frames <= len(in); from += Frames {
			theremin.Process(slices.Clone(in[from:from+Frames]), Find("theremin").Defaults(), &Context{})
			console.Process(slices.Clone(in[from:from+Frames]), Find("game-console").Defaults(), &Context{})
			for _, note := range []float32{theremin.heard.note, console.heard.note} {
				if cents := 1200 * math.Log2(float64(note)/146.8); from > Rate/2 && math.Abs(cents) > 30 {
					t.Fatalf("%.0f cents off %.3f s after the start", cents, float64(from)/Rate)
				}
			}
		}
	}
}

func TestMovementSwitches(t *testing.T) {
	for _, test := range [][2]string{{"bucket-chorus", "mode"}, {"twin-phaser", "sweep"}, {"twin-phaser", "route"}, {"twin-phaser", "shape"}, {"touch-phaser", "stages"}} {
		kind := Find(test[0])
		index, n := knob(t, kind, test[1]), 0
		var held float64
		for c := range kind.Parameters[index].Choices {
			held = max(held, roughness(run(t, test[0], sine(220, 0.5, Rate), 120, map[string]float32{test[1]: float32(c)})[Rate/4:]))
		}
		out := play(kind.New(), kind, sine(220, 0.5, Rate), func(at int, knobs []float32) {
			if at/(Rate/20) != n {
				n++
				knobs[index] = float32(n % len(kind.Parameters[index].Choices))
			}
		})
		if r := roughness(out[Rate/4:]); r > max(0.002, 1.5*held) {
			t.Errorf("%s: switching the %s makes a roughness of %.4f, against %.4f", test[0], test[1], r, held)
		}
	}
}
