package effect

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// Every knob does what its title says, for all kinds alike.

// mixes returns the place of the knob that goes from the guitar to the effect, or -1.
// The kinds that play a file have tests of their own.
func (k *Kind) mixes() int {
	if k.Files != "" {
		return -1
	}
	return slices.IndexFunc(k.Parameters, func(parameter Parameter) bool { return parameter.Title == "Blend" || parameter.Title == "Mix" })
}

// swinging is the test sound without what does not swing, which some kinds take away.
func swinging() []float32 {
	samples, blocker := slices.Clone(testSound), signal.OffsetBlocker{}
	for i, v := range samples {
		samples[i] = blocker.Process(v)
	}
	return samples
}

// Turned down, a blend or a mix leaves the guitar itself, and the more it is turned up, the
// less of that is left.
func TestMixGoesToTheEffect(t *testing.T) {
	samples := swinging()
	guitar := hear(append(slices.Clone(samples), samples...))
	for _, kind := range Kinds() {
		at := kind.mixes()
		if at < 0 {
			continue
		}
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			knobs, far := kind.Defaults(), [3]float64{}
			for i := range far {
				knobs[at] = kind.Parameters[at].Max * float32(i) / 2
				far[i] = heard(&Chain{Slots: []*Slot{NewSlot(1, kind, kind.New(), true, knobs)}}, samples).apart(guitar)
			}
			if far[0] > 0.5 {
				t.Errorf("turned down it is still %.1f dB from the guitar", far[0])
			}
			if far[1] < 0.2*far[2] || far[1] > far[2] {
				t.Errorf("%.1f dB from the guitar halfway, and %.1f dB at the end", far[1], far[2])
			}
		})
	}
}

// Turned up, nothing of the guitar goes beside a drive, and turned down nothing of the
// drive; the level turns both.
func TestBlendLeavesNoGuitar(t *testing.T) {
	for blend, most := range map[float32]float64{0: 1, 50: 0.5, 100: 0} {
		for _, level := range []float32{-24, 0, 12} {
			var out []float32
			drive := drive{}
			for block := range slices.Chunk(sine(330, 0.1, Rate), Frames) {
				knobs := []float32{level, 30, blend}
				drive.part(block, knobs)
				clear(block)
				drive.join(block, knobs, 0)
				out = append(out, block...)
			}
			left := rootMeanSquare(out[Rate/2:]) / (0.1 * math.Sqrt2 / 2) / float64(signal.Gain(level))
			if math.Abs(left-most) > 0.01 {
				t.Errorf("at %g %% and %g dB there is %.2f of the guitar, not %.2f", blend, level, left, most)
			}
		}
	}
}

// A level turns all of the sound by the decibels it shows, but for what the roof takes that
// keeps the loudest from clipping.
func TestLevelIsInDecibels(t *testing.T) {
	samples := swinging()
	for i := range samples {
		samples[i] *= 0.1
	}
	for _, kind := range Kinds() {
		at := slices.IndexFunc(kind.Parameters, func(parameter Parameter) bool {
			return (parameter.Title == "Level" || parameter.Title == "Output") && parameter.Unit == "dB"
		})
		if at < 0 || kind.Files != "" || kind.Name == "looper" { // which plays nothing yet
			continue
		}
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			loud := func(level float32) float64 {
				out := play(kind.New(), kind, samples, func(_ int, knobs []float32) { knobs[at] = level })
				return 20 * math.Log10(rootMeanSquare(out[len(out)/2:]))
			}
			least, whole := kind.Parameters[at].Min+1, kind.Parameters[at].Max-kind.Parameters[at].Min-1 // the very least may be silence
			quietest := loud(least)
			for i := range 4 {
				turned := whole * float32(i+1) / 4
				roof := [4]float64{0.5, 0.5, 1.1, 3.5}[i]
				if got := loud(least+turned) - quietest; got > float64(turned)+0.5 || got < float64(turned)-roof {
					t.Errorf("%g dB more are %.1f dB", turned, got)
				}
			}
		})
	}
}

// Turned up, an echo, a reverb and another pitch come without the guitar, which would
// come at once.
func TestMixLeavesNoGuitar(t *testing.T) {
	random, noise := rand.New(rand.NewPCG(1, 9)), make([]float32, 3*Rate)
	for i := range noise {
		noise[i] = 0.1 * (2*random.Float32() - 1)
	}
	for _, kind := range Kinds() {
		at := kind.mixes()
		if at < 0 || !slices.Contains([]string{"delay", "reverb", "pitch"}, kind.Group) || kind.Name == "glitch" { // which plays what comes in when it does not repeat
			continue
		}
		out := play(kind.New(), kind, noise, func(_ int, knobs []float32) { knobs[at] = 100 })
		var left, whole float64
		for i, v := range noise {
			left += float64(v) * float64(out[i])
			whole += float64(v) * float64(v)
		}
		if left /= whole; math.Abs(left) > 0.1 {
			t.Errorf("%s: %.2f of the guitar is left", kind.Name, left)
		}
	}
}
