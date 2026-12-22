package effect

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// tones are the kinds of this file.
var tones = []string{"pickup", "expander", "tamer", "resonator-guitar", "banjo", "muted-strings", "vocoder", "bowed-strings", "feedback-stopper", "upward-compressor"}

// The kinds that shape the tone, and the knobs of theirs that need others.
func init() {
	open := map[string]float32{"threshold": -20, "ratio": 4}
	for _, knob := range []string{"ratio", "range", "attack", "release", "low-cut", "high-cut"} {
		setup("expander", knob, open)
	}
	for _, knob := range []string{"boom", "harshness", "fizz"} {
		setup("tamer", knob+"-frequency", map[string]float32{knob: 100})
	}
	unheard = append(unheard, "tamer boom", "tamer boom-frequency", "tamer fizz") // but in TestTamer
	setup("expander", "threshold", map[string]float32{"ratio": 8, "range": -40})
	setup("expander", "range", map[string]float32{"threshold": -15, "ratio": 8})
	byNature["bowed-strings"] = 25                     // the bow hides the pick
	unheard = append(unheard, "bowed-strings vibrato") // but in TestBowedVibrato
	for _, knob := range []string{"sensitivity", "depth", "width", "hold"} {
		unheard = append(unheard, "feedback-stopper "+knob) // but in TestFeedbackStopper
	}
	neutral["feedback-stopper"] = true
	neutral["tamer"], neutral["expander"] = true, true
}

// The tamer takes what covers the body of a sound away, evenly the more the further its
// knob is turned but by 12 dB at most, and leaves the same alone under a louder body.
func TestTamer(t *testing.T) {
	kind := Find("tamer")
	lost := func(frequency, loud, body float64, knobs map[string]float32) float64 {
		in := sine(frequency, loud, Rate)
		for i, v := range sine(600, body, Rate) {
			in[i] += v
		}
		for _, name := range []string{"boom", "harshness", "fizz"} {
			if _, set := knobs[name]; !set {
				knobs[name] = 0
			}
		}
		out := play(kind.New(), kind, in, with(kind, knobs))
		return 20*math.Log10(loud) - at(out[Rate/2:], frequency)
	}
	for _, part := range []struct {
		name            string
		frequency, loud float64
	}{{"boom", 110, 0.3}, {"harshness", 2800, 0.12}, {"fizz", 9000, 0.05}} {
		last := 0.0
		for i, amount := range []float32{0, 25, 50, 75, 100} {
			less := lost(part.frequency, part.loud, 0.17, map[string]float32{part.name: amount})
			if i == 0 && less > 0.2 || i > 0 && less < last+0.5 || i%2 == 0 && i > 0 && less < float64(i)*2 || less > 12.5 {
				t.Errorf("%s %v takes %.1f dB away, after %.1f", part.name, amount, less, last)
			}
			last = less
		}
		if less := lost(part.frequency, part.loud, 1, map[string]float32{part.name: 30}); less > 1 {
			t.Errorf("a full sound loses %.1f dB of its %s", less, part.name)
		}
	}
	if there, beside := lost(110, 0.3, 0.17, map[string]float32{"boom": 100}), lost(110, 0.3, 0.17, map[string]float32{"boom": 100, "boom-frequency": 250}); beside > there-6 {
		t.Errorf("a boom loses %.1f dB, and %.1f beside it", there, beside)
	}
}

// The coil of a single coil rings higher than that of a humbucker, a long cable
// takes both down, and the tone knob takes the highs.
func TestPickupResonance(t *testing.T) {
	frequency := spread(400)
	peak := func(henries, megohms, tone, cable float32) float64 {
		below, best := circuit(henries, megohms, tone, cable), make([]float64, len(frequency))
		for i, f := range frequency {
			turn := 2 * math.Pi * f
			best[i] = -math.Hypot(float64(below[0])-turn*turn*float64(below[2]), turn*float64(below[1]))
		}
		return peakAt(frequency, best)
	}
	for _, test := range []struct{ got, least, most float64 }{
		{peak(2.5, 0.11, 1, 5), 3300, 4300}, {peak(4.5, 0.2, 1, 5), 2400, 3200}, {peak(4.5, 0.2, 1, 20), 1200, 1700}, {peak(4.5, 0.2, 0, 5), 300, 600},
	} {
		if test.got < test.least || test.got > test.most {
			t.Errorf("a resonance at %.0f Hz is not between %.0f and %.0f", test.got, test.least, test.most)
		}
	}
}

// Turning any knob from end to end while a note sounds is little rougher than the
// roughest place that it stops at, and nothing is allocated.
func TestToneKnobs(t *testing.T) {
	in, context := sine(220, 0.2, Rate), Context{Tempo: 120}
	for _, name := range tones {
		kind := Find(name)
		for i, parameter := range kind.Parameters {
			steps := []float32{parameter.Min, parameter.Max}
			held := 0.004
			for _, v := range steps {
				held = max(held, roughness(run(t, name, in, 120, map[string]float32{parameter.Name: v})[Rate/5:]))
			}
			out := play(kind.New(), kind, in, func(frame int, knobs []float32) { knobs[i] = steps[frame/(Rate/10)%2] })
			if r := roughness(out[Rate/5:]); r > max(2*held, 0.015) {
				t.Errorf("%s: turning the %s is %.1f times as rough as holding it (%.4f)", name, parameter.Name, r/held, r)
			}
		}
		block, knobs, left, right := kind.New(), kind.Defaults(), sine(220, 0.5, Frames), sine(220, 0.5, Frames)
		if n := testing.AllocsPerRun(100, func() {
			block.Process(left, knobs, &context)
			if stereo, ok := block.(Stereo); ok {
				stereo.ProcessStereo(left, right, knobs, &context)
			}
		}); n != 0 {
			t.Errorf("%s allocates %v times a block", name, n)
		}
	}
}

// A cone answers a hit at once, with little that rings on: nine tenths of the energy
// come within 10 ms, as in the recordings, and later when the ring knob is up.
func TestResonatorHit(t *testing.T) {
	late := func(ring float32) int {
		kind, in := Find("resonator-guitar"), make([]float32, Rate/2)
		in[0] = 0.5
		out := play(kind.New(), kind, in, with(kind, map[string]float32{"ring": ring, "short": 0}))
		power, sum := rootMeanSquare(out)*rootMeanSquare(out)*float64(len(out)), 0.0
		for i, v := range out {
			if sum += float64(v * v); sum > 0.9*power {
				return i
			}
		}
		return len(out)
	}
	if usual, long := late(40), late(100); usual > Rate/100 || long < 2*usual {
		t.Errorf("most of a hit has come after %.1f ms, and with a long ring after %.1f", float64(usual)*1000/Rate, float64(long)*1000/Rate)
	}
}

// The hand on a bowed string bends the pitch by up to half a semitone each way.
func TestBowedVibrato(t *testing.T) {
	for _, test := range []struct {
		vibrato     float32
		least, most float64
	}{{0, 0, 2}, {50, 35, 70}, {100, 80, 130}} {
		kind := Find("bowed-strings")
		samples := play(kind.New(), kind, sine(220, 0.1, 2*Rate), with(kind, map[string]float32{"vibrato": test.vibrato, "pressure": 0}))
		low, high, last := math.Inf(1), 0.0, 0.0
		for i := Rate; i < len(samples)-64; i++ {
			if before, after := float64(samples[i-1]), float64(samples[i]); before < 0 && after >= 0 {
				at := float64(i) - after/(after-before)
				if last > 0 {
					low, high = min(low, at-last), max(high, at-last)
				}
				last = at
			}
		}
		if cents := 1200 * math.Log2(high/low); cents < test.least || cents > test.most {
			t.Errorf("vibrato %.0f bends the pitch over %.0f cents", test.vibrato, cents)
		}
	}
}

// A bow keeps the overtones of a string as they are until it is gone, where a pick lets
// them die long before, and it plays all strings of a chord with nothing in between.
func TestBowedOvertones(t *testing.T) {
	kind := Find("bowed-strings")
	still := map[string]float32{"vibrato": 0, "pressure": 0}
	in := make([]float32, 3*Rate)
	for overtone, less := range []float64{1, 0.6, 0.5, 0.4} {
		for i, v := range sine(196*float64(overtone+1), 0.1*less, len(in)) {
			in[i] += v * float32(math.Exp(-float64(i)/Rate*float64(1+overtone)))
		}
	}
	out := play(kind.New(), kind, in, with(kind, still))
	for overtone := 2.0; overtone <= 8; overtone++ {
		early := at(out[Rate/2:Rate], 196*overtone) - at(out[Rate/2:Rate], 196)
		late := at(out[2*Rate:5*Rate/2], 196*overtone) - at(out[2*Rate:5*Rate/2], 196)
		if math.Abs(late-early) > 1.5 || late < -30 {
			t.Errorf("overtone %.0f goes from %.1f to %.1f dB", overtone, early, late)
		}
	}
	chord := sine(110, 0.05, 2*Rate)
	for _, frequency := range []float64{164, 278} {
		for i, v := range sine(frequency, 0.05, len(chord)) {
			chord[i] += v
		}
	}
	out = play(kind.New(), kind, chord, with(kind, still))[Rate:]
	for _, between := range []float64{54, 114, 168, 392} {
		if level := at(out, between); level > at(out, 278)-40 {
			t.Errorf("in a chord %.0f Hz sounds at %.0f dB", between, level)
		}
	}
}

// struckString is one whose overtones die the sooner the higher they are.
func struckString(frequency float64, frames int) []float32 {
	out := make([]float32, frames)
	for overtone := 1.0; overtone*frequency < 6600; overtone++ {
		for i, v := range sine(frequency*overtone, 0.1/overtone, frames) {
			out[i] += v * float32(math.Exp(-float64(i)/Rate*(1.2+0.002*frequency*overtone)))
		}
	}
	return out
}

// Strokes on a string that nobody damps are all heard, and a chord that rings opens nothing.
func TestMutedStringsHearStrokes(t *testing.T) {
	kind := Find("muted-strings")
	each, in := Rate/8, []float32{}
	for range 16 {
		in = append(in, struckString(110, each)...)
	}
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"ring": 0, "length": 60}))
	loud := func(stroke int) float64 { return 20 * math.Log10(rootMeanSquare(out[stroke*each:][:each/2])) }
	for stroke := 1; stroke < 16; stroke++ {
		if less := loud(0) - loud(stroke); less > 6 {
			t.Errorf("stroke %d is %.0f dB softer than the first", stroke, less)
		}
	}
	// the overtones of real strings beat, each at a pace of its own
	chord, chance := make([]float32, 6*Rate), drift{seed: 7}
	for _, frequency := range []float64{82.4, 123.5} {
		for overtone := 1.0; overtone*frequency < 7000; overtone++ {
			for range 2 {
				beat, dying := 6*float64(chance.random()), 0.5+0.1*overtone*float64(chance.random())
				for i, v := range sine(overtone*frequency+beat, 0.03/overtone, len(chord)) {
					chord[i] += v * float32(math.Exp(-float64(i)/Rate*dying))
				}
			}
		}
	}
	out = play(kind.New(), kind, chord, with(kind, map[string]float32{"ring": 0}))
	for i := Rate; i < len(out); i += Rate / 50 {
		if rest := 20 * math.Log10(rootMeanSquare(out[i:i+Rate/50])/rootMeanSquare(out[:Rate/5])); rest > -40 {
			t.Fatalf("a chord that rings opens after %.2f s, at %.0f dB", float64(i)/Rate, rest)
		}
	}
}

// A bow starts no louder than it goes on, and those of other strings hardly pause.
func TestBowedStart(t *testing.T) {
	kind := Find("bowed-strings")
	bow := func(in []float32) []float32 {
		return play(kind.New(), kind, in, with(kind, map[string]float32{"vibrato": 0, "pressure": 0}))
	}
	for _, notes := range [][]float64{{110}, {196}, {440}, {110, 164.8, 220, 277.2}} {
		in := make([]float32, Rate)
		for _, note := range notes {
			for i, v := range struckString(note, Rate) {
				in[i] += v
			}
		}
		out := bow(in)
		if more := 20 * math.Log10(rootMeanSquare(out[:Rate/10])/rootMeanSquare(out[Rate/4:Rate/2])); more > 2 {
			t.Errorf("%v Hz start %.1f dB louder than they go on", notes, more)
		}
	}
	in := struckString(110, 2*Rate)
	for i, v := range struckString(293.7, Rate) {
		in[Rate+i] += v
	}
	out := bow(in)
	before := at(out[Rate*4/5:Rate], 110)
	for i := Rate; i < Rate*3/2; i += Rate / 50 {
		if less := before - at(out[i:i+Rate/22], 110); less > 8 {
			t.Errorf("a string loses %.1f dB %.2f s after another is struck", less, float64(i-Rate)/Rate)
		}
	}
}

// Quick notes follow each other without a hole, and none sounds on into the next.
func TestBowedNotes(t *testing.T) {
	kind := Find("bowed-strings")
	const length = Rate / 4
	notes := []float64{110, 196, 277.2, 196, 293.7, 440, 392, 523.3}
	in := make([]float32, len(notes)*length)
	for i, note := range notes {
		copy(in[i*length:], struckString(note, length))
	}
	out := play(kind.New(), kind, in, with(kind, map[string]float32{"vibrato": 0}))
	for i, note := range notes {
		now := out[i*length : (i+1)*length]
		end := now[length*2/3:]
		for from := Rate / 25; from < length-Rate/50; from += Rate / 50 {
			if hole := 20 * math.Log10(rootMeanSquare(end)/rootMeanSquare(now[from:from+Rate/50])); hole > 10 {
				t.Errorf("%.0f Hz has a hole of %.1f dB after %d ms", note, hole, from*1000/Rate)
			}
		}
		if i > 0 {
			if less := at(end, note) - at(end, notes[i-1]); less < 10 {
				t.Errorf("%.0f Hz sounds on, only %.1f dB softer than %.0f Hz", notes[i-1], less, note)
			}
		}
	}
}

// The vocoder stays on a note that wavers, and sings high ones no louder than low ones.
func TestVocoderNotes(t *testing.T) {
	kind := Find("vocoder")
	wavering, phase := make([]float32, 2*Rate), 0.0
	for i := range wavering {
		phase += 220 * math.Exp2(math.Sin(2*math.Pi*3*float64(i)/Rate)*45/1200) / Rate
		wavering[i] = 0.1 * float32(math.Sin(2*math.Pi*phase)+0.5*math.Sin(4*math.Pi*phase)+0.3*math.Sin(6*math.Pi*phase))
	}
	block := newVocoder()
	play(block, kind, wavering[:Rate/2], nil)
	held := block.held
	for i := Rate / 2; i+Frames <= len(wavering); i += Frames {
		if block.Process(wavering[i:i+Frames], kind.Defaults(), &Context{Tempo: 120}); block.held != held {
			t.Fatalf("goes from %.0f to %.0f semitones", held, block.held)
		}
	}
	least, most := math.Inf(1), math.Inf(-1)
	for _, frequency := range []float64{82.4, 110, 146.8, 196, 246.9, 329.6, 440, 659.3} {
		in := guitar(1, frequency)
		more := 20 * math.Log10(rootMeanSquare(play(newVocoder(), kind, in, nil))/rootMeanSquare(in))
		least, most = min(least, more), max(most, more)
	}
	if most-least > 6 {
		t.Errorf("sings some notes %.1f dB louder than others", most-least)
	}
}

// The saws of the vocoder beat, but it does not come and go.
func TestVocoderHolds(t *testing.T) {
	kind := Find("vocoder")
	for _, note := range []float64{110, 196, 330} {
		in := sine(note, 0.1, 3*Rate)
		for harmonic := 2.0; harmonic < 12; harmonic++ {
			for i, v := range sine(note*harmonic, 0.1/harmonic, 3*Rate) {
				in[i] += v
			}
		}
		out := play(newVocoder(), kind, in, with(kind, map[string]float32{"chord": 2}))
		least, most := math.Inf(1), 0.0
		for from := Rate / 2; from < len(out)-Rate/20; from += Rate / 20 {
			level := rootMeanSquare(out[from : from+Rate/20])
			least, most = min(least, level), max(most, level)
		}
		if ripple := 20 * math.Log10(most/least); ripple > 7 {
			t.Errorf("%.0f Hz comes and goes by %.1f dB", note, ripple)
		}
	}
}

// The vocoder sings the very note that is played, not one between two of them.
func TestVocoderTune(t *testing.T) {
	kind := Find("vocoder")
	for semitone := range 37 {
		frequency := 82.407 * math.Exp2(float64(semitone)/12)
		out := play(newVocoder(), kind, guitar(2, frequency), with(kind, map[string]float32{"chord": 0, "breath": 0, "pick": 0}))[Rate/2:]
		best, most := 0.0, math.Inf(-1)
		for cents := -60.0; cents <= 60; cents++ {
			if level := at(out, frequency*math.Exp2(cents/1200)); level > most {
				best, most = cents, level
			}
		}
		if math.Abs(best) > 10 {
			t.Errorf("%.1f Hz is sung %.0f cents away", frequency, best)
		}
	}
}

// howl lets a speaker sound back into the strings, louder than it should at 1 kHz,
// for some seconds, and then holds it off for some more. It returns the block, when
// it first cut something, in seconds, and how loud the howl was at last, in dB.
func howl(knobs map[string]float32, over float32, on, off int) (stopper *feedbackStopper, first float64, last float64) {
	kind := Find("feedback-stopper")
	stopper, values := newFeedbackStopper(), kind.Defaults()
	with(kind, knobs)(0, values)
	var room section
	room.aim(signal.Bell, 1000, 20, 20)
	back, heard := make([]float32, 48), []float32{}
	for i := range (on + off) * Rate / len(back) {
		back[0] += 1e-4
		stopper.Process(back, values, &Context{Tempo: 120})
		filtered(back, &room)
		if i < on*Rate/len(back) && i > (on*Rate-Rate/4)/len(back) {
			heard = append(heard, back...)
		}
		for j, v := range back {
			back[j] = 0.5 * signal.Tanh(2*signal.Gain(over-20)*v)
			if i >= on*Rate/len(back) {
				back[j] = 0
			}
		}
		if first == 0 && stopper.filters[0].decibels < 0 {
			first = float64(i*len(back)) / Rate
		}
	}
	return stopper, first, 20 * math.Log10(rootMeanSquare(heard))
}

func TestFeedbackStopper(t *testing.T) {
	if _, first, last := howl(nil, -3, 4, 0); first != 0 || last > -50 {
		t.Errorf("cuts at %.1f s though nothing howls, at %.0f dB", first, last)
	}
	_, slow, _ := howl(map[string]float32{"sensitivity": 0}, 6, 3, 0)
	_, middle, last := howl(nil, 6, 3, 0)
	_, quick, _ := howl(map[string]float32{"sensitivity": 100}, 6, 3, 0)
	if quick == 0 || quick > middle-0.05 || middle > slow-0.05 || last > -50 {
		t.Errorf("stops a howl after %.2f, %.2f and %.2f s, down to %.0f dB", slow, middle, quick, last)
	}
	for _, depth := range []float32{6, 12, 24} {
		if _, _, last := howl(map[string]float32{"depth": depth, "width": 6}, depth-5, 6, 0); last > -50 {
			t.Errorf("a depth of %v dB does not stop a howl that is %v dB over: %.0f dB", depth, depth-5, last)
		}
		if _, _, last := howl(map[string]float32{"depth": depth, "width": 6}, depth+3, 6, 0); last < -30 {
			t.Errorf("a depth of %v dB stops a howl that is %v dB over", depth, depth+3)
		}
	}
	lost := func(width float32) float64 {
		kind := Find("feedback-stopper")
		stopper := newFeedbackStopper()
		stopper.filters[0] = howlFilter{frequency: 1000, decibels: -24, rest: 60}
		sound := sine(1080, 0.1, Rate/2)
		for i, v := range sine(540, 0.1, Rate/2) { // or it would howl itself
			sound[i] += v
		}
		return at(play(stopper, kind, sound, with(kind, map[string]float32{"width": width}))[Rate/4:], 1080) + 20
	}
	if narrow, middle, wide := lost(0.5), lost(1.7), lost(6); narrow < -2 || middle > narrow-1 || wide > middle-3 {
		t.Errorf("beside the howl it loses %.1f, %.1f and %.1f dB", narrow, middle, wide)
	}
	for _, hold := range []float32{1, 5} {
		values := map[string]float32{"hold": hold}
		early, _, _ := howl(values, 6, 2, 0)
		late, _, _ := howl(values, 6, 2, int(hold)+6)
		if early.filters[0].decibels > -6 || late.filters[0].decibels != 0 {
			t.Errorf("with a hold of %v s it is at %.0f dB and then at %.0f", hold, early.filters[0].decibels, late.filters[0].decibels)
		}
	}
	// a high note may have hardly any overtones, but it dies
	for _, frequency := range []float64{440, 659, 880, 1175} {
		for _, overtone := range []float64{-20, -26} {
			for _, dying := range []float64{7, 20} {
				in := make([]float32, 2*Rate)
				for part := range 4 {
					for i, v := range sine(frequency*float64(part+1), 0.1*math.Pow(10, overtone*float64(part)/20), len(in)) {
						in[i] += v * float32(math.Pow(10, -dying*float64(part+1)*float64(i)/Rate/20))
					}
				}
				stopper := newFeedbackStopper()
				if play(stopper, Find("feedback-stopper"), in, nil); stopper.filters[0].decibels != 0 {
					t.Errorf("cuts a note of %v Hz with an overtone at %v dB that dies by %v dB a second", frequency, overtone, dying)
				}
			}
		}
	}
	// strings have overtones and die away, also behind what keeps them up
	notes := append([]float32{}, testSound...)
	for _, frequency := range []float64{82.4, 110, 196, 329.6, 440, 880} {
		notes = append(notes, guitar(2, frequency)...)
	}
	for _, name := range []string{"level", "compressor", "sustainer", "lead"} {
		kind, before := Find("feedback-stopper"), Find(name)
		stopper := newFeedbackStopper()
		play(stopper, kind, play(before.New(), before, notes, nil), nil)
		for _, filter := range stopper.filters {
			if filter.decibels != 0 {
				t.Errorf("cuts %.0f Hz out of the strings behind a %s", filter.frequency, name)
			}
		}
	}
}
