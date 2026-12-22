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

func listen(x []float32) picture {
	fft := signal.NewTransform(hop)
	var p picture
	spectrum, frame := make([]float32, hop), make([]float32, hop)
	for at := 0; at+hop <= len(x); at += hop {
		for i := range frame {
			frame[i] = x[at+i] * float32(0.5-0.5*math.Cos(2*math.Pi*float64(i)/hop))
		}
		fft.Forward(spectrum, frame)
		var power [bands]float64
		for k := 1; k < hop/2; k++ {
			hz := float64(k) * Rate / hop
			bark := 26.81*hz/(1960+hz) - 0.53
			re := k&^3<<1 | k&3 // as the transform keeps its bins
			power[min(max(int(bark), 0), bands-1)] += float64(spectrum[re]*spectrum[re] + spectrum[re+4]*spectrum[re+4])
		}
		var now [bands]float64
		for b, v := range power {
			now[b] = 10 * math.Log10(v/hop/hop+1e-7) // nothing is heard below -70 dB
		}
		p = append(p, now)
	}
	return p
}

// apart is how far two sounds are from each other in dB: on average over the
// bands and the time in which either is heard, or in the region that differs
// most, three bands wide or a fifth of the time long, which counts half: a
// narrow filter and the end of a note are heard too.
func apart(a, b picture) float64 {
	const floor = -69
	frames := min(len(a), len(b))
	var all mean
	region := make([]mean, bands)
	times := make([]mean, 5)
	for t := range frames {
		for k := range bands {
			if a[t][k] <= floor && b[t][k] <= floor {
				continue
			}
			d := math.Abs(a[t][k] - b[t][k])
			all.add(d)
			times[t*5/frames].add(d)
			for r := max(k-1, 1); r <= min(k+1, bands-2); r++ {
				region[r].add(d)
			}
		}
	}
	most := all.value()
	for _, m := range append(region, times...) {
		if m.count > all.count/50 {
			most = max(most, m.value()/2)
		}
	}
	return most
}

// alike is apart once both are as loud as each other: louder is not another
// character.
func alike(a, b picture) float64 {
	const floor = -69
	var louder mean
	for t := range min(len(a), len(b)) {
		for k := range bands {
			if a[t][k] > floor && b[t][k] > floor {
				louder.add(b[t][k] - a[t][k])
			}
		}
	}
	level := louder.value()
	c := make(picture, len(b))
	for t := range b {
		for k := range bands {
			c[t][k] = max(b[t][k]-level, -70)
		}
	}
	return apart(a, c)
}

type mean struct{ sum, count float64 }

func (m *mean) add(v float64) { m.sum += v; m.count++ }

func (m *mean) value() float64 { return m.sum / max(m.count, 1) }

// through plays the test sound through a new block of a kind: chords and single
// notes, loud and quiet, with a gap at the end in which it rings on. What comes
// out is heard from between the speakers, and side by side as in headphones.
func through(k *Kind, p []float32) sound {
	c := &Chain{Slots: []*Slot{NewSlot(1, k, k.New(), true, p)}}
	c.Slots[0].level = 1
	n := len(testSound)
	both := append(slices.Clone(testSound), testSound...)
	for at := 0; at < n; at += Frames {
		to := min(at+Frames, n)
		if l, r := both[at:to], both[n+at:n+to]; !c.Process(l, r, &Context{Tempo: 120}) {
			copy(r, l)
		}
	}
	return hear(both)
}

// sound is both sides added up, and one after the other.
type sound [2]picture

func hear(both []float32) sound {
	l, r := both[:len(both)/2], both[len(both)/2:]
	sum := make([]float32, len(l))
	for i := range sum {
		sum[i] = (l[i] + r[i]) / 2
	}
	return sound{listen(sum), listen(both)}
}

func (a sound) apart(b sound) float64 { return max(apart(a[0], b[0]), apart(a[1], b[1])) }

func (a sound) alike(b sound) float64 { return max(alike(a[0], b[0]), alike(a[1], b[1])) }

var testSound = func() []float32 {
	loud := guitar(2, 82.4, 196, 329.6, 659.3)
	quiet := guitar(1, 110, 246.9)
	for i := range quiet {
		quiet[i] *= 0.15
	}
	chord := guitar(1.2, 110)
	for _, hz := range []float64{164.8, 220, 277.2} {
		for i, v := range guitar(1.2, hz) {
			chord[i] += v
		}
	}
	for i := range chord {
		chord[i] *= 0.5
	}
	x := append(append(loud, quiet...), chord...)
	return append(x, make([]float32, Rate)...)
}()

// setups are knobs that others need in order to do anything, by kind and
// knob: a rate needs its sync off, the ratio of a compressor a low threshold.
var setups = map[string]map[string]float32{}

// setup says that when the test turns a knob of a kind, others are at values.
func setup(kind, knob string, values map[string]float32) {
	setups[kind+"."+knob] = values
}

// Every knob must be heard: from one end to the other it moves the sound by
// at least 3 dB, and no half of its way is dead. Every choice of a switch
// must sound different from every other.
func TestEveryKnobIsHeard(t *testing.T) {
	for _, k := range Kinds() {
		if k.Files != "" || k.Name == "looper" || k.Name == "stereo" {
			continue // these have tests of their own
		}
		t.Run(k.Name, func(t *testing.T) {
			t.Parallel()
			for i, param := range k.Params {
				if param.Name == "phase" {
					continue // not heard without another sound beside it
				}
				p := k.Defaults()
				for name, v := range setups[k.Name+"."+param.Name] {
					p[k.index(name)] = v
				}
				at := func(v float32) sound { p[i] = v; return through(k, p) }
				if param.Name == "sync" {
					// the times are what they say; that they are followed is enough
					if d := at(5).apart(at(11)); d < 1.5 {
						t.Errorf("sync: 1/4 and 1/16 are only %.1f dB apart", d)
					}
					continue
				}
				if len(param.Choices) > 0 {
					var all []sound
					for c := range param.Choices {
						all = append(all, at(float32(c)))
					}
					least, pair := math.Inf(1), ""
					for a := range all {
						for b := range a {
							if d := all[a].alike(all[b]); d < least {
								least, pair = d, fmt.Sprintf("%s and %s", param.Choices[b], param.Choices[a])
							}
						}
					}
					if *table {
						t.Logf("%-12s %5.1f dB between %s", param.Name, least, pair)
					}
					if least < 1.5 {
						t.Errorf("%s: %s are only %.1f dB apart", param.Name, pair, least)
					}
					continue
				}
				middle := (param.Min + param.Max) / 2
				if param.Log {
					middle = float32(math.Sqrt(float64(param.Min) * float64(param.Max)))
				}
				low, mid, high := at(param.Min), at(middle), at(param.Max)
				whole, first, second := low.apart(high), low.apart(mid), mid.apart(high)
				if *table {
					t.Logf("%-12s %5.1f dB, by halves %.1f and %.1f", param.Name, whole, first, second)
				}
				if whole < 3 || first < 1 || second < 1 {
					t.Errorf("%s: only %.1f dB from end to end, by halves %.1f and %.1f", param.Name, whole, first, second)
				}
			}
		})
	}
}

// No two kinds may sound alike as they come, nor like nothing at all.
func TestEveryKindHasItsOwnSound(t *testing.T) {
	type own struct {
		name string
		sound
	}
	all := []own{{"nothing", hear(append(slices.Clone(testSound), testSound...))}}
	for _, k := range Kinds() {
		if k.Files == "" && !neutral[k.Name] {
			all = append(all, own{k.Name, through(k, k.Defaults())})
		}
	}
	for a := range all {
		least, closest := math.Inf(1), ""
		for b := range all {
			if d := all[a].alike(all[b].sound); a != b && d < least {
				least, closest = d, all[b].name
			}
		}
		if *table {
			t.Logf("%-14s %5.1f dB from %s", all[a].name, least, closest)
		}
		if least < 2 {
			t.Errorf("%s sounds like %s: %.1f dB apart", all[a].name, closest, least)
		}
	}
}

// neutral are the kinds that do nothing until a knob is turned, as they should.
var neutral = map[string]bool{"level": true, "graphic-equalizer": true, "parametric-equalizer": true}

func (k *Kind) index(name string) int {
	for i, p := range k.Params {
		if p.Name == name {
			return i
		}
	}
	panic(k.Name + " has no knob " + name)
}
