package effect

import (
	"math"
	"runtime"
	"slices"
	"sync"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// This test hears as somebody does who swaps one block for another and has one cable: the
// left output only, everything as loud as the guitar, in bands of about three half steps.
// There every kind stands clear of the guitar and of its nearest sibling as it comes,
// alone and in front of an amp. A real green overdrive is about 5 dB from the guitar by this
// measure, and a real distortion 11 to 14.

// transparent are the tools that nobody should hear while the guitar has nothing for them.
var transparent = []string{"level", "stereo", "hum", "feedback-stopper", "noise-gate", "expander", "tamer"}

// standing is how far the kinds of each group have to be from the guitar and from each
// other, first alone and then in front of an amp: a little less than they are.
var standing = map[string][2]struct{ guitar, sibling float64 }{
	"amplifier":  {{4.8, 3.7}, {5, 3.3}},
	"cabinet":    {{3.2, 0}, {2.9, 0}},
	"delay":      {{6.8, 4.1}, {6, 3.6}},
	"drive":      {{4.8, 3}, {3.3, 3.1}},
	"dynamics":   {{3.6, 3.2}, {3.5, 3}},
	"equalizer":  {{4.7, 5.8}, {4.3, 4.9}},
	"filter":     {{5.5, 5.3}, {4.9, 6.2}},
	"modulation": {{3.5, 4.5}, {3.4, 4}},
	"pitch":      {{3.1, 5.4}, {2.9, 5.2}},
	"reverb":     {{6, 4.2}, {4.8, 4.1}},
	"utility":    {{2.5, 0}, {2.5, 0}},
}

// riff is a plucked guitar: chords, a line of single notes and then nothing.
func riff() []float32 {
	in := strumming(0.012, openChords...)
	for _, frequency := range []float64{110, 146.8, 196, 246.9, 329.6, 440} {
		in = append(in, pickedString(frequency, 0.3, true)...)
	}
	louder := float32(20 * math.Log10(0.055/louderHalf(in))) // as a real one is
	return append(turnedUp(in, louder), make([]float32, Rate)...)
}

// oneJack is the left output of a chain of kinds as they come.
func oneJack(in []float32, names ...string) []float32 {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	signal.FlushDenormals() // as the pedal does
	chain := &Chain{}
	for i, name := range names {
		kind := Find(name)
		slot := NewSlot(uint32(i+1), kind, kind.New(), true, nil)
		slot.level = 1
		chain.Slots = append(chain.Slots, slot)
	}
	left, right := slices.Clone(in), slices.Clone(in)
	for at := 0; at+Frames <= len(in); at += Frames {
		chain.Process(left[at:at+Frames], right[at:at+Frames], &Context{Tempo: 120})
	}
	numbers(left)
	return left
}

// fine is how loud each band is over time, against the louder half of the sound, heard
// with long windows for the pitch and with short ones for the time.
type fine [2][][30]float64

func hearFinely(samples []float32) (fine fine) {
	for i, size := range []int{4096, 1024} {
		transform := signal.NewTransform(size)
		spectrum, frame := make([]float32, size), make([]float32, size)
		var levels []float64
		for at := 0; at+size <= len(samples); at += size / 2 {
			for j := range frame {
				frame[j] = samples[at+j] * float32(0.5-0.5*math.Cos(2*math.Pi*float64(j)/float64(size)))
			}
			transform.Forward(spectrum, frame)
			var now [30]float64
			var level float64
			for k := 1; k < size/2; k++ {
				real := k&^3<<1 | k&3 // as the transform keeps its bins
				band := 3.75 * math.Log2(float64(k)*Rate/float64(size)/60)
				if band >= 0 && band < 30 {
					power := float64(spectrum[real]*spectrum[real] + spectrum[real+4]*spectrum[real+4])
					now[int(band)] += power
					level += power
				}
			}
			fine[i], levels = append(fine[i], now), append(levels, level)
		}
		slices.Sort(levels)
		var loud mean
		for _, level := range levels[len(levels)/2:] {
			loud.add(level)
		}
		for t := range fine[i] {
			for band, power := range fine[i][t] {
				fine[i][t][band] = 10 * math.Log10(power/loud.value()+1e-5)
			}
		}
	}
	return fine
}

// from is how far apart two sounds are on average, in dB, wherever one of them is heard.
func (f fine) from(other fine) (apart float64) {
	for i := range f {
		var all mean
		for t := range f[i] {
			for band, level := range f[i][t] {
				if max(level, other[i][t][band]) > -45 {
					all.add(math.Abs(level - other[i][t][band]))
				}
			}
		}
		apart += all.value() / 2
	}
	return apart
}

func TestEveryKindStandsClearInOneJack(t *testing.T) {
	in := riff()
	kinds := slices.DeleteFunc(Kinds(), func(kind *Kind) bool {
		return kind.Files != "" || kind.Name == "looper" || slices.Contains(transparent, kind.Name)
	})
	for i, amp := range [][]string{nil, {"clean", "speaker-cabinet"}} {
		guitar, all := hearFinely(oneJack(in, amp...)), make([]fine, len(kinds))
		var players sync.WaitGroup
		for k, kind := range kinds {
			players.Go(func() { all[k] = hearFinely(oneJack(in, append([]string{kind.Name}, amp...)...)) })
		}
		players.Wait()
		for k, kind := range kinds {
			dry, sibling, closest := all[k].from(guitar), math.Inf(1), "nothing"
			for j, other := range kinds {
				if j == k || other.Group != kind.Group || toldByTouch(kind.Name, other.Name) {
					continue
				}
				if d := all[k].from(all[j]); d < sibling {
					sibling, closest = d, other.Name
				}
			}
			if *table {
				t.Logf("%-10s %-22s %4.1f dB from the guitar, %4.1f from %s, into %v", kind.Group, kind.Name, dry, sibling, closest, amp)
			}
			least := standing[kind.Group][i]
			if kind.Name == "compressor" || kind.Name == "optical-compressor" {
				least.guitar = 2.5 // these bands do not see how a gain moves, TestOpticalTouch does
			}
			if least.guitar == 0 || dry < least.guitar || sibling < least.sibling {
				t.Errorf("%s into %v is %.1f dB from the guitar, and %.1f from %s", kind.Name, amp, dry, sibling, closest)
			}
		}
	}
}
