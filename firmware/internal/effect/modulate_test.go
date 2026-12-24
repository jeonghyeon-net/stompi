package effect

import (
	"math"
	"testing"
)

// mine are the kinds of this file's blocks.
var mine = []string{"chorus", "flanger", "phaser", "tremolo", "vibrato", "wah", "vibe", "rotary", "harmonic", "ring",
	"dimension", "ensemble", "jet", "barber", "panner", "slicer", "warble", "frequency"}

// swept are those with a rate, and where it is.
var swept = map[string]func(Stereo) *oscillator{
	"chorus":   func(stereo Stereo) *oscillator { return &stereo.(*chorus).oscillator },
	"flanger":  func(stereo Stereo) *oscillator { return &stereo.(*flanger).oscillator },
	"phaser":   func(stereo Stereo) *oscillator { return &stereo.(*phaser).oscillator },
	"tremolo":  func(stereo Stereo) *oscillator { return &stereo.(*tremolo).oscillator },
	"vibrato":  func(stereo Stereo) *oscillator { return &stereo.(*vibrato).oscillator },
	"vibe":     func(stereo Stereo) *oscillator { return &stereo.(*vibe).oscillator },
	"harmonic": func(stereo Stereo) *oscillator { return &stereo.(*harmonic).oscillator },
	"ring":     func(stereo Stereo) *oscillator { return &stereo.(*ring).oscillator },
	"ensemble": func(stereo Stereo) *oscillator { return &stereo.(*ensemble).oscillator },
	"jet":      func(stereo Stereo) *oscillator { return &stereo.(*jet).oscillator },
	"barber":   func(stereo Stereo) *oscillator { return &stereo.(*barber).oscillator },
	"panner":   func(stereo Stereo) *oscillator { return &stereo.(*panner).oscillator },
	"slicer":   func(stereo Stereo) *oscillator { return &stereo.(*slicer).oscillator },
	"warble":   func(stereo Stereo) *oscillator { return &stereo.(*warble).oscillator },
}

// knob returns the index of a kind's knob.
func knob(t *testing.T, kind *Kind, name string) int {
	t.Helper()
	for i, parameter := range kind.Parameters {
		if parameter.Name == name {
			return i
		}
	}
	t.Fatalf("%s has no knob %s", kind.Name, name)
	return -1
}

// note returns the index of a note in Notes.
func note(name string) float32 {
	for i, n := range Notes {
		if n == name {
			return float32(i)
		}
	}
	panic(name)
}

func sine(frequency, level float64, frames int) []float32 {
	samples := make([]float32, frames)
	for i := range samples {
		samples[i] = float32(level * math.Sin(2*math.Pi*frequency*float64(i)/Rate))
	}
	return samples
}

// run plays a sound through a new block with some knobs set, at a tempo.
func run(t *testing.T, name string, in []float32, tempo float32, set map[string]float32) []float32 {
	t.Helper()
	kind := Find(name)
	return runBlock(t, kind, kind.New(), in, tempo, set)
}

func runBlock(t *testing.T, kind *Kind, block Block, in []float32, tempo float32, set map[string]float32) []float32 {
	t.Helper()
	knobs := kind.Defaults()
	for n, v := range set {
		knobs[knob(t, kind, n)] = v
	}
	out := append([]float32(nil), in...)
	context := Context{Tempo: tempo}
	for n := 0; n+Frames <= len(out); n += Frames {
		block.Process(out[n:n+Frames], knobs, &context)
	}
	numbers(out)
	return out
}

// period returns the mean time, in seconds, between the rises of a sound through
// the middle of its range.
func period(samples []float32) float64 {
	low, high := samples[0], samples[0]
	for _, v := range samples {
		low, high = min(low, v), max(high, v)
	}
	middle := (low + high) / 2
	first, last, count := -1, -1, 0
	for i := 1; i < len(samples); i++ {
		if samples[i-1] < middle && samples[i] >= middle {
			if first < 0 {
				first = i
			} else {
				count++
			}
			last = i
		}
	}
	if count == 0 {
		return 0
	}
	return float64(last-first) / float64(count) / Rate
}

// roughness is the largest third difference of a sound: a click stands out in it,
// while a low sine and a slow sweep make little of it.
func roughness(samples []float32) float64 {
	numbers(samples)
	var most float64
	for i := 3; i < len(samples); i++ {
		d := float64(samples[i] - 3*samples[i-1] + 3*samples[i-2] - samples[i-3])
		most = max(most, math.Abs(d))
	}
	return most
}

// switchClicks turns a switch between every pair of its settings and
// back every 50 ms while a sine plays, and fails if that is rougher than any
// setting held.
func switchClicks(t *testing.T, name, parameter string, set map[string]float32) {
	t.Helper()
	kind := Find(name)
	index := knob(t, kind, parameter)
	in := sine(220, 0.5, Rate)
	var steady float64
	for c := range kind.Parameters[index].Choices {
		set[parameter] = float32(c)
		steady = max(steady, roughness(run(t, name, in, 120, set)[Rate/4:]))
	}
	block := kind.New()
	knobs := kind.Defaults()
	for n, v := range set {
		knobs[knob(t, kind, n)] = v
	}
	out := append([]float32(nil), in...)
	context := Context{Tempo: 120}
	choices := len(kind.Parameters[index].Choices)
	for n := 0; n+Frames <= len(out); n += Frames {
		if step := n / (Rate / 20); step%2 == 1 {
			knobs[index] = float32(step / 2 % choices)
		} else {
			knobs[index] = float32((step/2 + 1) % choices)
		}
		block.Process(out[n:n+Frames], knobs, &context)
	}
	if r := roughness(out[Rate/4:]); r > 2*steady {
		t.Errorf("%s: switching the %s is %.1f times as rough as holding it", name, parameter, r/steady)
	}
}

func TestModulationAllocations(t *testing.T) {
	for _, name := range mine {
		kind := Find(name)
		block, knobs, samples := kind.New(), kind.Defaults(), sine(220, 0.5, Frames)
		context := Context{Tempo: 120}
		if n := testing.AllocsPerRun(100, func() { block.Process(samples, knobs, &context) }); n != 0 {
			t.Errorf("%s allocates %v times a block", name, n)
		}
	}
}

// TestModulationLoudness wants every block within 3 dB of what goes in, with
// its defaults.
func TestModulationLoudness(t *testing.T) {
	in := guitar(4, 82.4, 110, 146.8, 196, 246.9, 329.6)
	power := func(samples []float32) (sum float64) {
		for _, v := range samples {
			sum += float64(v) * float64(v)
		}
		return sum
	}
	for _, name := range mine {
		if name == "wah" {
			continue // TestFilterLoudness has it
		}
		out := run(t, name, in, 120, nil)
		if decibels := 10 * math.Log10(power(out)/power(in)); math.Abs(decibels) > 3 {
			t.Errorf("%s changes the level by %.1f dB", name, decibels)
		}
	}
}

// TestModulationRates wants every oscillator at its rate knob, or at the note at
// the tempo, which may change while it plays.
func TestModulationRates(t *testing.T) {
	in := sine(220, 0.5, Rate/2)
	for name, at := range swept {
		kind := Find(name)
		block := kind.New()
		rate := func() float32 { return at(block.(*widened).Stereo).frequency.Value }
		runBlock(t, kind, block, in, 120, map[string]float32{"rate": 3, "sync": 0})
		if r := rate(); math.Abs(float64(r)-3) > 0.01 {
			t.Errorf("%s at 3 Hz runs at %v Hz", name, r)
		}
		runBlock(t, kind, block, in, 90, map[string]float32{"sync": note("1/4.")})
		if r, want := rate(), 1/(1.5*60/90.0); math.Abs(float64(r)-want) > 0.01 {
			t.Errorf("%s at 90 BPM for 1/4. runs at %v Hz, want %v", name, r, want)
		}
	}
}

// response returns the level in dB of a block held still at each frequency,
// from its impulse response once its knobs have settled.
func response(t *testing.T, name string, set map[string]float32, frequency []float64) []float64 {
	t.Helper()
	in := make([]float32, Rate/2)
	// small, so that soft clippers stay out of the way
	in[Rate*3/10] = 0.01
	response := run(t, name, in, 120, set)[Rate*3/10:]
	decibels := make([]float64, len(frequency))
	for j, f := range frequency {
		var real, imaginary float64
		for n, v := range response {
			w := 2 * math.Pi * f * float64(n) / Rate
			real += float64(v) * math.Cos(w)
			imaginary -= float64(v) * math.Sin(w)
		}
		decibels[j] = 10*math.Log10(real*real+imaginary*imaginary+1e-20) + 40
	}
	return decibels
}

// spread returns frequencies from 20 Hz to 20 kHz, evenly in octaves.
func spread(count int) []float64 {
	frequency := make([]float64, count)
	for i := range frequency {
		frequency[i] = 20 * math.Pow(1000, float64(i)/float64(count-1))
	}
	return frequency
}

// pitches returns the frequency of each half cycle of a sound, from its zero
// crossings.
func pitches(samples []float32) []float64 {
	var frequency []float64
	last := -1.0
	for i := 1; i < len(samples); i++ {
		if (samples[i-1] < 0) != (samples[i] < 0) {
			at := float64(i-1) + float64(samples[i-1]/(samples[i-1]-samples[i]))
			if last >= 0 {
				frequency = append(frequency, Rate/(2*(at-last)))
			}
			last = at
		}
	}
	return frequency
}

// bend returns how far, in cents, the pitch of a sound goes down and up from a
// frequency.
func bend(samples []float32, frequency float64) (down, up float64) {
	for _, f := range pitches(samples) {
		c := 1200 * math.Log2(f/frequency)
		down, up = min(down, c), max(up, c)
	}
	return down, up
}

// TestModulationKnobs turns every knob from one end to the other every
// 100 ms while a sine plays: the sound may glide but must not click.
func TestModulationKnobs(t *testing.T) {
	in := sine(220, 0.5, 2*Rate)
	for _, name := range mine {
		kind := Find(name)
		for i, parameter := range kind.Parameters {
			if parameter.Choices != nil {
				continue
			}
			block, knobs := kind.New(), kind.Defaults()
			out := append([]float32(nil), in...)
			context := Context{Tempo: 120}
			for n := 0; n+Frames <= len(out); n += Frames {
				knobs[i] = parameter.Min
				if n/(Rate/10)%2 == 1 {
					knobs[i] = parameter.Max
				}
				block.Process(out[n:n+Frames], knobs, &context)
			}
			// no rougher than it is with the knob at rest at an end
			held := 0.02
			for _, v := range []float32{parameter.Min, parameter.Max} {
				held = max(held, 1.5*roughness(run(t, name, in[:Rate], 120, map[string]float32{parameter.Name: v})[Rate/10:]))
			}
			if r := roughness(out[Rate/10:]); r > held {
				t.Errorf("%s: turning the %s makes a roughness of %.3f", name, parameter.Name, r)
			}
		}
	}
}
