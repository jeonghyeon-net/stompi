package effect

import (
	"math"
	"os"
	"testing"
)

// heldChord plays a chord that is held, without any attack.
type heldChord struct{ at int }

func (h *heldChord) next(samples []float32) {
	for i := range samples {
		at := 2 * math.Pi * float64(h.at) / Rate
		samples[i] = float32(0.1*math.Sin(110*at) + 0.06*math.Sin(164.8*at) + 0.04*math.Sin(220*at) + 0.02*math.Sin(660*at))
		h.at++
	}
}

// largest is the largest step from one sample to the next in what a chain makes of the chord.
func (h *heldChord) largest(chain *Chain, seconds float64) (step float64) {
	context := &Context{Tempo: 120}
	var left, right [Frames]float32
	last := [2]float32{}
	for block := range int(seconds * Rate / Frames) {
		h.next(left[:])
		right = left
		if !chain.Process(left[:], right[:], context) {
			right = left
		}
		for i := range left {
			for side, now := range [2]float32{left[i], right[i]} {
				if block > 0 || i > 0 {
					step = max(step, math.Abs(float64(now-last[side])))
				}
				last[side] = now
			}
		}
	}
	return step
}

// slotsOf returns a slot of every kind, with a file where it plays one.
func slotsOf(t *testing.T) map[string]*Slot {
	all := map[string]*Slot{}
	for _, kind := range Kinds() {
		block := kind.New()
		switch kind.Name {
		case "neural-amp-modeler":
			data, err := os.ReadFile("../neural-amp-modeler/testdata/a1_nano.nam")
			if err != nil {
				t.Fatal(err)
			}
			if err := block.(Loader).Load("a1_nano.nam", data); err != nil {
				t.Fatal(err)
			}
		case "impulse-response", "impulse-response-reverb":
			block = load(t, kind.Name, encode(cabinetResponse(Rate, 3000, 0.3), Rate, 1, 24, 1, false))
		default:
			if kind.Files != "" {
				t.Errorf("%s has no file in this test", kind.Name)
			}
		}
		all[kind.Name] = NewSlot(1, kind, block, true, nil)
	}
	return all
}

// A block that comes on while a chord is held is not heard to begin: neither what it heard
// before it went off, nor that it heard nothing meanwhile, may leave it as a step.
func TestComingOn(t *testing.T) {
	const more = 1.3 // what two sounds make while one fades into the other
	for name, slot := range slotsOf(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			chord, chain := &heldChord{}, &Chain{Slots: []*Slot{slot}}
			chord.largest(chain, 2)
			on := chord.largest(chain, 3)
			slot.Switch(false)
			goes := chord.largest(chain, 0.1)
			still := max(on, chord.largest(chain, 0.2))
			if goes > more*still {
				t.Errorf("going off makes a step of %.4f, and %.4f is usual", goes, still)
			}
			pauses := []float64{0.05, 0.25, 3}
			if slot.Kind.ringsOn() {
				pauses = append(pauses, 12)
			}
			for _, pause := range pauses {
				chord.largest(chain, pause)
				slot.Switch(true)
				if comes := chord.largest(chain, 0.4); comes > more*still {
					t.Errorf("coming on after %.2f s makes a step of %.4f, and %.4f is usual", pause, comes, still)
				}
				chord.largest(chain, 1)
				slot.Switch(false)
				chord.largest(chain, 0.1)
			}
		})
	}
}

// A block that is added while a chord is held comes in as quietly.
func TestAddedBlock(t *testing.T) {
	all := slotsOf(t)
	delete(all, "synthesizer") // strikes its note
	delete(all, "glitch")      // plays the last two seconds, of which it heard only the end
	for name, slot := range all {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			chord, engine := &heldChord{}, NewEngine()
			var last float32
			play := func(seconds float64) (step float32) {
				var in [Frames]float32
				frames := make([]int32, 2*Frames)
				for range int(seconds * Rate / Frames) {
					chord.next(in[:])
					for i, sample := range in {
						frames[2*i] = int32(sample * (1 << 31))
					}
					engine.Run(frames, func([]float32) {})
					for i := range in {
						now := float32(frames[2*i]) / (1 << 31)
						step, last = max(step, now-last, last-now), now
					}
				}
				return step
			}
			engine.Use(&Chain{}, false)
			play(0.1)
			still := play(0.2)
			slot.Warm()
			engine.Use(&Chain{Slots: []*Slot{slot}}, false)
			comes := play(0.6)
			play(1.4)
			if still = max(still, play(3)); comes > 1.3*still {
				t.Errorf("it comes in with a step of %.4f, and %.4f is usual", comes, still)
			}
		})
	}
}
