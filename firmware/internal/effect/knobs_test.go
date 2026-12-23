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

// tinted are the kinds that do something to the guitar even without their effect.
var tinted = map[string]string{
	"split":         "its bass and treble are for both",
	"crusher":       "its level is",
	"jet":           "the guitar comes from a tape too",
	"ensemble":      "so do the lowest notes",
	"touch-phaser":  "it turns a part of the guitar over",
	"random-phaser": "the feedback makes it louder",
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
			if most := map[bool]float64{true: 2, false: 0.5}[tinted[kind.Name] != ""]; far[0] > most {
				t.Errorf("turned down it is still %.1f dB from the guitar", far[0])
			}
			if far[1] < 0.2*far[2] || far[1] > far[2] {
				t.Errorf("%.1f dB from the guitar halfway, and %.1f dB at the end", far[1], far[2])
			}
		})
	}
}

// Turned up, nothing of the guitar goes beside a drive: all of it follows the level.
func TestBlendLeavesNoGuitar(t *testing.T) {
	for _, kind := range Kinds() {
		if knobIndex(kind, "blend") < 0 || kind.Group != "drive" {
			continue
		}
		loud := settled(kind, 330, 0.1, map[string]float32{"blend": 100, "lows": 30})
		quiet := settled(kind, 330, 0.1, map[string]float32{"blend": 100, "lows": 30, "level": -24})
		for i, v := range quiet {
			loud[i] -= v * signal.Gain(24)
		}
		if left := rootMeanSquare(loud) / rootMeanSquare(quiet); left > 0.05 {
			t.Errorf("%s: %.2f of what it plays quietly goes past it", kind.Name, left)
		}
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
