package effect

import (
	"flag"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// These tests hear as an ear does, roughly: the level in each of 24 bands of
// the ear, every 21 ms, in dB. What differs by a decibel or two there is
// hard to miss.

var table = flag.Bool("table", false, "print how far every knob moves the sound")

const (
	bands = 24
	hop   = 1024
)

// picture is how loud each band is, over time.
type picture [][bands]float64

func listen(samples []float32) picture {
	transform := signal.NewTransform(hop)
	var picture picture
	spectrum, frame := make([]float32, hop), make([]float32, hop)
	for at := 0; at+hop <= len(samples); at += hop {
		for i := range frame {
			frame[i] = samples[at+i] * float32(0.5-0.5*math.Cos(2*math.Pi*float64(i)/hop))
		}
		transform.Forward(spectrum, frame)
		var power [bands]float64
		for k := 1; k < hop/2; k++ {
			frequency := float64(k) * Rate / hop
			bark := 26.81*frequency/(1960+frequency) - 0.53
			real := k&^3<<1 | k&3 // as the transform keeps its bins
			power[min(max(int(bark), 0), bands-1)] += float64(spectrum[real]*spectrum[real] + spectrum[real+4]*spectrum[real+4])
		}
		var now [bands]float64
		for b, v := range power {
			now[b] = 10 * math.Log10(v/hop/hop+1e-7) // nothing is heard below -70 dB
		}
		picture = append(picture, now)
	}
	return picture
}

// apart is how far two sounds are from each other in dB: on average over the
// bands and the time in which either is heard, or in the region that differs
// most, three bands wide or a fifth of the time long, which counts half: a
// narrow filter and the end of a note are heard too.
func apart(first, second picture) float64 {
	const floor = -69
	frames := min(len(first), len(second))
	var all mean
	region := make([]mean, bands)
	times := make([]mean, 5)
	for t := range frames {
		for k := range bands {
			if first[t][k] <= floor && second[t][k] <= floor {
				continue
			}
			d := math.Abs(first[t][k] - second[t][k])
			all.add(d)
			times[t*5/frames].add(d)
			for r := max(k-1, 1); r <= min(k+1, bands-2); r++ {
				region[r].add(d)
			}
		}
	}
	most := all.value()
	for _, mean := range append(region, times...) {
		if mean.count > all.count/50 {
			most = max(most, mean.value()/2)
		}
	}
	return most
}

// alike is apart once both are as loud as each other: louder is not another
// character.
func alike(first, second picture) float64 {
	const floor = -69
	var louder mean
	for t := range min(len(first), len(second)) {
		for k := range bands {
			if first[t][k] > floor && second[t][k] > floor {
				louder.add(second[t][k] - first[t][k])
			}
		}
	}
	level := louder.value()
	third := make(picture, len(second))
	for t := range second {
		for k := range bands {
			third[t][k] = max(second[t][k]-level, -70)
		}
	}
	return apart(first, third)
}

type mean struct{ sum, count float64 }

func (m *mean) add(value float64) { m.sum += value; m.count++ }

func (m *mean) value() float64 { return number(m.sum / max(m.count, 1)) }

// through plays the test sound through a new block of a kind: chords and single
// notes, loud and quiet, with a gap at the end in which it rings on. What comes
// out is heard from between the speakers, and side by side as in headphones.
func through(kind *Kind, knobs []float32) sound {
	chain := &Chain{Slots: []*Slot{NewSlot(1, kind, kind.New(), true, knobs)}}
	return heard(chain, testSound)
}

// heard plays a sound through a chain that is on.
func heard(chain *Chain, samples []float32) sound {
	both := append(slices.Clone(samples), samples...)
	left, right := both[:len(samples)], both[len(samples):]
	if !send(chain, left, right, Frames, nil) {
		copy(right, left)
	}
	return hear(both)
}

// sound is both sides added up, and one after the other.
type sound [2]picture

func hear(both []float32) sound {
	left, right := both[:len(both)/2], both[len(both)/2:]
	sum := make([]float32, len(left))
	for i := range sum {
		sum[i] = (left[i] + right[i]) / 2
	}
	return sound{listen(sum), listen(both)}
}

func (a sound) apart(other sound) float64 { return max(apart(a[0], other[0]), apart(a[1], other[1])) }

func (a sound) alike(other sound) float64 { return max(alike(a[0], other[0]), alike(a[1], other[1])) }

var testSound = func() []float32 {
	loud := guitar(2, 82.4, 196, 329.6, 659.3)
	quiet := guitar(1, 110, 246.9)
	for i := range quiet {
		quiet[i] *= 0.15
	}
	chord := guitar(1.2, 110)
	for _, frequency := range []float64{164.8, 220, 277.2} {
		for i, v := range guitar(1.2, frequency) {
			chord[i] += v
		}
	}
	for i := range chord {
		chord[i] *= 0.5
	}
	samples := append(append(loud, quiet...), chord...)
	return append(samples, make([]float32, Rate)...)
}()

// setups are knobs that others need in order to do anything, by kind and
// knob: a rate needs its sync off, the ratio of a compressor a low threshold.
var setups = map[string]map[string]float32{}

// setup says that when the test turns a knob of a kind, others are at values.
func setup(kind, knob string, values map[string]float32) {
	setups[kind+"."+knob] = values
}

// plain are the defaults of a kind, but of a delay or a reverb only its repeats or its
// tail are heard: the dry sound would hide what the knobs do to them.
func plain(kind *Kind) []float32 {
	knobs := kind.Defaults()
	if i := knobIndex(kind, "mix"); i >= 0 && (kind.Group == "delay" || kind.Group == "reverb") {
		knobs[i] = 100
	}
	return knobs
}

// idleQuarters are the knobs of which the test sound has nothing to hear in some quarter: it
// is not as loud, as quiet or as bright as that.
var idleQuarters = map[string]bool{"expander threshold": true, "expander high-cut": true, "noise-gate hysteresis": true,
	"multi-band-compressor threshold1": true, "freeze decay": true, "swell sensitivity": true}

// Every knob must be heard: from one end to the other it moves the sound by
// at least 3 dB, and no half or quarter of its way is dead. Every choice of a switch
// must sound different from every other.
func TestEveryKnobIsHeard(t *testing.T) {
	for _, kind := range Kinds() {
		if kind.Files != "" || kind.Name == "looper" || kind.Name == "stereo" {
			continue // these have tests of their own
		}
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			for i, parameter := range kind.Parameters {
				knob := kind.Name + " " + parameter.Name
				if slices.Contains(unheard, knob) || measured[knob] {
					continue // measured: its own test hears what these bands do not
				}
				knobs := kind.Defaults()
				if parameter.Name != "mix" {
					knobs = plain(kind)
				}
				for name, v := range setups[kind.Name+"."+parameter.Name] {
					knobs[kind.index(name)] = v
				}
				turned := func(value float32) sound { knobs[i] = value; return through(kind, knobs) }
				if parameter.Name == "sync" {
					// the times are what they say; that they are followed is enough
					if d := turned(5).apart(turned(11)); d < 1.5 {
						t.Errorf("sync: 1/4 and 1/16 are only %.1f dB apart", d)
					}
					continue
				}
				if len(parameter.Choices) > 0 {
					var all []sound
					for c := range parameter.Choices {
						all = append(all, turned(float32(c)))
					}
					least, pair := math.Inf(1), ""
					for a := range all {
						for b := range a {
							if d := all[a].alike(all[b]); d < least {
								least, pair = d, fmt.Sprintf("%s and %s", parameter.Choices[b], parameter.Choices[a])
							}
						}
					}
					if *table {
						t.Logf("%-12s %5.1f dB between %s", parameter.Name, least, pair)
					}
					limit := 2.5
					if musical[parameter.Name] {
						limit = 1.5
					} else if kind.Name == "speaker-cabinet" {
						limit = 2 // real boxes are more alike
					}
					if least < limit {
						t.Errorf("%s: %s are only %.1f dB apart", parameter.Name, pair, least)
					}
					continue
				}
				var sounds [5]sound
				for at, value := range parameter.quarters() {
					sounds[at] = turned(value)
				}
				whole, first, second := sounds[0].apart(sounds[4]), sounds[0].apart(sounds[2]), sounds[2].apart(sounds[4])
				var quarters [4]float64
				for at := range quarters {
					quarters[at] = sounds[at].apart(sounds[at+1])
				}
				if *table {
					t.Logf("%-12s %5.1f dB, by quarters %.1f", parameter.Name, whole, quarters)
				}
				least := 3.0
				if kind.Group == "reverb" && parameter.Name == "modulation" {
					least = 2.5 // TestReverbsSway hears the rest: it bends the pitch
				}
				if whole < least || first < 1 || second < 1 {
					t.Errorf("%s: only %.1f dB from end to end, by halves %.1f and %.1f", parameter.Name, whole, first, second)
				}
				if slices.Min(quarters[:]) < 0.2 && !idleQuarters[knob] {
					t.Errorf("%s: a quarter of its way does nothing: %.2f", parameter.Name, quarters)
				}
			}
		})
	}
}

// faithful are the kinds that stand on the circuit or the program of an original.
var faithful = map[string]bool{"analog": true, "compressor": true, "limiter": true}

// No two kinds may sound alike as they come, nor like nothing at all. Those that are
// faithful must be 3 dB apart within a group and 5 dB across.
func TestEveryKindHasItsOwnSound(t *testing.T) {
	type own struct {
		*Kind
		sound
		character
	}
	var all []own
	for _, kind := range append(Kinds(), &Kind{Name: "nothing", New: func() Block { return nothing{} }}) {
		if kind.Files != "" || neutral[kind.Name] {
			continue
		}
		now := own{Kind: kind, sound: through(kind, plain(kind))}
		if faithful[kind.Name] || *table {
			now.character = characterOf(kind, plain(kind))
		}
		for _, other := range all {
			if d := now.alike(other.sound); d < 2.5*min(subtle(kind.Name), subtle(other.Name)) && !toldByTouch(kind.Name, other.Name) {
				t.Errorf("%s sounds like %s: %.1f dB apart", kind.Name, other.Name, d)
			}
			both := faithful[kind.Name] && faithful[other.Name]
			if !both && !*table {
				continue
			}
			limit := 3.0
			if kind.Group != other.Group {
				limit = 5
			}
			bands, rest := now.bands(other.character), now.character.apart(other.character)
			if max(bands, rest) >= limit {
				continue
			}
			t.Logf("%s and %s are %.1f dB apart by bands and %.1f by harmonics, decay and pick", kind.Name, other.Name, bands, rest)
			if both {
				t.Error("both are faithful, and too much alike")
			}
		}
		all = append(all, now)
	}
}

// nothing is a block that leaves the sound as it is.
type nothing struct{}

func (nothing) Process(_, _ []float32, _ *Context) {}

// character is how a kind sounds to a guitar at 50 and at 500 mV, and what bands of the
// ear do not tell: the harmonics of steady notes, how a note dies, and how far its pick
// stands out, in dB.
type character struct {
	levels           [2]sound
	harmonics, decay []float64
	pick             float64
}

func characterOf(kind *Kind, knobs []float32) (c character) {
	played := func(samples []float32) []float32 {
		left, right := slices.Clone(samples), slices.Clone(samples)
		if send(&Chain{Slots: []*Slot{NewSlot(1, kind, kind.New(), true, knobs)}}, left, right, Frames, nil) {
			for i, v := range right {
				left[i] = (left[i] + v) / 2
			}
		}
		return left
	}
	loudest := float32(peak(testSound))
	for i, level := range []float32{0.04, 0.4} {
		samples := slices.Clone(testSound)
		for at := range samples {
			samples[at] *= level / loudest
		}
		c.levels[i] = heard(&Chain{Slots: []*Slot{NewSlot(1, kind, kind.New(), true, knobs)}}, samples)
		for _, frequency := range []float64{110, 220} {
			c.harmonics = append(c.harmonics, harmonicsBelow(played(sine(frequency, float64(level), Rate))[Rate/2:], frequency)...)
		}
	}
	silent := Rate / 4
	note := played(append(make([]float32, silent), guitar(1, 110)...))[silent:]
	power := func(from, frames int) float64 {
		return 20 * math.Log10(rootMeanSquare(note[from:from+frames])+1e-4)
	}
	const moment = Rate / 20
	body := power(moment, moment)
	for _, later := range []int{3, 6, 10, 14} {
		c.decay = append(c.decay, max(power(later*moment, moment)-body, -40))
	}
	c.pick = 20*math.Log10(peak(note[:moment/2])+1e-4) - body
	return c
}

// harmonicsBelow returns the levels of the first seven harmonics against the loudest.
func harmonicsBelow(samples []float32, frequency float64) []float64 {
	levels := make([]float64, 7)
	for i := range levels {
		levels[i] = at(samples, frequency*float64(i+1))
	}
	loudest := slices.Max(levels)
	for i, v := range levels {
		levels[i] = max(v-loudest, -60)
	}
	return levels
}

// bands is how far two kinds are apart to the ear once they are equally loud.
func (c character) bands(other character) float64 {
	return (c.levels[0].alike(other.levels[0]) + c.levels[1].alike(other.levels[1])) / 2
}

// apart is the mean of what harmonics, decay and pick differ by.
func (c character) apart(other character) float64 {
	between := func(first, second []float64) float64 {
		var all mean
		for i, v := range first {
			all.add(math.Abs(v - second[i]))
		}
		return all.value()
	}
	return (between(c.harmonics, other.harmonics) + between(c.decay, other.decay) + math.Abs(c.pick-other.pick)) / 3
}

// musical are the choices of notes, times, plain waves and vowels, which are as far
// apart as they are. All others choose a sound.
var musical = map[string]bool{"scale": true, "key": true, "note": true, "chord": true, "octave": true, "pattern": true,
	"range": true, "voice1": true, "voice2": true, "interval": true, "sync-right": true, "wave": true, "from": true, "to": true, "direction": true}

// subtle is how much less than others a kind has to change: what is hardly more than
// nothing may be a tool.
func subtle(name string) float64 {
	if name == "nothing" {
		return 0.6
	}
	return 1
}

// neutral are the kinds that do nothing until a knob is turned, or only for a
// moment, as they should.
var neutral = map[string]bool{"level": true}

func (k *Kind) index(name string) int {
	for i, parameter := range k.Parameters {
		if parameter.Name == name {
			return i
		}
	}
	panic(k.Name + " has no knob " + name)
}
