package effect

import (
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// tones are the kinds of this file.
var tones = []string{"passive-equalizer", "pickup", "volume-pedal", "expander", "tamer", "resonator-guitar", "banjo", "muted-strings", "vocoder", "bowed-strings", "feedback-stopper", "upward-compressor"}

// The kinds that shape the tone, and the knobs of theirs that need others.
func init() {
	open := map[string]float32{"threshold": -20, "ratio": 4}
	for _, knob := range []string{"ratio", "range", "attack", "release", "low-cut", "high-cut"} {
		setup("expander", knob, open)
	}
	for _, knob := range []string{"heel", "curve", "dulling"} {
		setup("volume-pedal", knob, map[string]float32{"position": 30})
	}
	for _, knob := range []string{"boom", "harshness", "fizz"} {
		setup("tamer", knob+"-frequency", map[string]float32{knob: 100})
	}
	setup("passive-equalizer", "low", map[string]float32{"low-boost": 100})
	setup("passive-equalizer", "high", map[string]float32{"high-boost": 100})
	setup("passive-equalizer", "width", map[string]float32{"high-boost": 100})
	setup("expander", "threshold", map[string]float32{"ratio": 8, "range": -40})
	setup("expander", "range", map[string]float32{"threshold": -15, "ratio": 8})
	byNature["bowed-strings"] = 25                     // the bow hides the pick
	unheard = append(unheard, "bowed-strings vibrato") // but in TestBowedVibrato
	unheard = append(unheard, "tamer boom")            // but in TestTamer
	for _, knob := range []string{"sensitivity", "depth", "width", "hold"} {
		unheard = append(unheard, "feedback-stopper "+knob) // but in TestFeedbackStopper
	}
	neutral["feedback-stopper"] = true
	neutral["volume-pedal"], neutral["tamer"], neutral["expander"], neutral["passive-equalizer"] = true, true, true, true
}

// The tamer takes a thump away that covers the body of a sound, the more the
// further its knob is turned, and leaves the same thump alone under a louder body.
func TestTamer(t *testing.T) {
	kind := Find("tamer")
	left := func(boom float32, body float64) float64 {
		in := sine(110, 0.3, Rate)
		for i, v := range sine(600, body, Rate) {
			in[i] += v
		}
		out := play(kind.New(), kind, in, with(kind, map[string]float32{"boom": boom}))
		return at(out[Rate/2:], 110) - 20*math.Log10(0.3)
	}
	little, half, most := left(0, 0.1), left(50, 0.1), left(100, 0.1)
	if math.Abs(little) > 0.5 || half > little-3 || most > half-3 {
		t.Errorf("a thump changes by %.1f, %.1f and %.1f dB", little, half, most)
	}
	if rest := left(35, 0.5); rest < -1 {
		t.Errorf("a full sound loses %.1f dB of its lows", -rest)
	}
}

// The passive equalizer against its circuit worked out by the laws of Kirchhoff,
// each frequency against 1 kHz.
func TestPassiveEqualizer(t *testing.T) {
	for _, test := range []struct {
		set       map[string]float32
		frequency []float64
		want      []float64
	}{
		{map[string]float32{"low": 60, "low-boost": 100, "low-cut": 100}, []float64{30, 80, 200, 500}, []float64{18, 14.2, 6.8, -2.9}},
		{map[string]float32{"low": 80, "low-boost": 45, "low-cut": 35, "high": 3500, "high-boost": 50, "width": 60}, []float64{30, 200, 3500, 8000}, []float64{7.5, 5.7, 2.0, 1.4}},
		{map[string]float32{"high-cut": 100}, []float64{200, 3500, 8000}, []float64{1.9, -7, -12.7}},
	} {
		test.set["warmth"] = 0
		middle := equalizerGain(Find("passive-equalizer"), 1000, test.set)
		for i, frequency := range test.frequency {
			if got := equalizerGain(Find("passive-equalizer"), frequency, test.set) - middle; math.Abs(got-test.want[i]) > 1.3 {
				t.Errorf("%v at %v Hz: %.1f dB, not %v", test.set, frequency, got, test.want[i])
			}
		}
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

// The hand on a bowed string bends the pitch by up to half a semitone each way.
func TestBowedVibrato(t *testing.T) {
	for _, test := range []struct {
		vibrato     float32
		least, most float64
	}{{0, 0, 2}, {50, 35, 70}, {100, 80, 130}} {
		kind := Find("bowed-strings")
		samples := play(kind.New(), kind, sine(220, 0.1, 2*Rate), with(kind, map[string]float32{"vibrato": test.vibrato}))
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
	// a string that rings has overtones and dies away
	kind := Find("feedback-stopper")
	stopper, notes := newFeedbackStopper(), append([]float32{}, testSound...)
	play(stopper, kind, notes, nil)
	for _, filter := range stopper.filters {
		if filter.decibels != 0 {
			t.Errorf("cuts %.0f Hz out of the strings", filter.frequency)
		}
	}
}
