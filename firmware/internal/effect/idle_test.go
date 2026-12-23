package effect

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// apartSides makes a sound of one side stereo: the right side is late, and quieter.
type apartSides struct {
	past [Rate / 100]float32
	at   int
}

func (a *apartSides) ProcessStereo(_, right, _ []float32, _ *Context) {
	for i, v := range right {
		right[i], a.past[a.at] = 0.6*a.past[a.at], v
		a.at = (a.at + 1) % len(a.past)
	}
}

// unheard are the knobs that only another sound makes heard: one beside them,
// noise, which the test sound has none of, or a model that is driven.
var unheard = []string{"level phase", "impulse-response polarity", "hum hiss", "noise-gate threshold", "neural-amp-modeler calibrate"}

// The app shows only the knobs that change the sound, so Idle must name those that do
// not and no others: in mono and in stereo, with each kind of file, and at each choice
// of each switch, every knob is turned from end to end.
func TestIdle(t *testing.T) {
	left, right := roomResponse(Rate, 0.5, 1), roomResponse(Rate, 0.5, 2)
	mono, stereo := encode(left, Rate, 3, 32, 1, false), interleave(left, right, Rate)
	sizes, err := os.ReadFile("../neural-amp-modeler/testdata/slimmable.nam")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]map[string]func() Block{
		"neural-amp-modeler": {
			"levels": func() Block { return withLevel(t, `"output_level_dbu": 12.3, `) },
			"knobs":  func() Block { return load(t, "neural-amp-modeler", []byte(captured)) },
			"sizes":  func() Block { return load(t, "neural-amp-modeler", sizes) },
		},
		"impulse-response":        {"mono": nil, "stereo": nil},
		"impulse-response-reverb": {"mono": nil, "stereo": nil},
	}
	for kind, blocks := range files {
		if kind != "neural-amp-modeler" {
			blocks["mono"] = func() Block { return load(t, kind, mono) }
			blocks["stereo"] = func() Block { return load(t, kind, stereo) }
		}
		blocks["none"] = Find(kind).New
	}
	for _, kind := range Kinds() {
		blocks := files[kind.Name]
		if kind.Files == "" {
			blocks = map[string]func() Block{"none": kind.New}
		}
		if kind.Name == "looper" {
			continue // its knobs are for what it plays next
		}
		for file, load := range blocks {
			t.Run(kind.Name+" "+file, func(t *testing.T) {
				t.Parallel()
				idleOf(t, kind, load, false)
				if _, ok := inStereo(load()); ok {
					idleOf(t, kind, load, true)
				}
			})
		}
	}
}

func idleOf(t *testing.T, kind *Kind, load func() Block, stereo bool) {
	check := func(state string, at int, choice int) {
		for i, parameter := range kind.Parameters {
			if parameter.Name == state || slices.Contains(unheard, kind.Name+" "+parameter.Name) {
				continue
			}
			if state == "bars" && choice == 3 && parameter.Name == "feedback" {
				continue // two bars of tape are longer than the test sound, and the layers come after them
			}
			for _, setup := range []map[string]float32{nil, setups[kind.Name+"."+parameter.Name]} {
				knobs := kind.Defaults()
				for name, value := range setup {
					knobs[kind.index(name)] = value
				}
				if at >= 0 {
					knobs[at] = float32(choice)
				}
				far, idle := sweep(kind, load, knobs, i, stereo)
				if far > 0.5 && !idle {
					break
				}
				if far > 0.5 && idle || !idle && (setup != nil || setups[kind.Name+"."+parameter.Name] == nil) {
					t.Errorf("%s with %s %v, stereo %v: moves the sound by %.1f dB, idle %v", parameter.Name, state,
						choice, stereo, far, idle)
				}
			}
		}
	}
	check("nothing", -1, 0)
	for i, parameter := range kind.Parameters {
		for choice := range parameter.Choices {
			if strings.HasPrefix(parameter.Name, "sync") && choice != 0 && choice != 5 {
				continue // a note is a note
			}
			check(parameter.Name, i, choice)
		}
	}
}

// sweep turns a knob from end to end and returns how far that moves the sound, up to
// what is heard, and whether Idle names the knob.
func sweep(kind *Kind, load func() Block, knobs []float32, knob int, stereo bool) (most float64, idle bool) {
	runtime.LockOSThread() // or it would wander to a thread that another test left flushing
	defer runtime.UnlockOSThread()
	signal.FlushDenormals()
	parameter := kind.Parameters[knob]
	values := []float32{parameter.Min, parameter.Max, parameter.Default}
	for choice := range parameter.Choices {
		values = append(values, float32(choice))
	}
	var first sound
	for i, value := range values {
		knobs[knob] = value
		slot, chain := NewSlot(2, kind, load(), true, knobs), &Chain{}
		slot.Warm()
		ready(slot.Block)
		if stereo {
			chain.Slots = append(chain.Slots, NewSlot(1, gainKind, wide(&apartSides{}), true, nil))
		}
		chain.Slots = append(chain.Slots, slot)
		idle = slices.Contains(chain.Idle(len(chain.Slots)-1), uint32(knob))
		if now := heard(chain, testSound); i == 0 {
			first = now
		} else if most = max(most, first.apart(now)); most > 0.5 {
			break
		}
	}
	return most, idle
}

// The knobs that make a block prepare something say so, as a foot may not turn them.
func TestHeavy(t *testing.T) {
	for name, want := range map[string][]int{
		"impulse-response":        slices.Concat(impulseResponseRecipe.knobs, secondResponseRecipe.knobs),
		"impulse-response-reverb": impulseResponseReverbRecipe.knobs, "neural-amp-modeler": {3},
	} {
		for i, parameter := range Find(name).Parameters {
			if parameter.Heavy != slices.Contains(want, i) {
				t.Errorf("%s of %s: heavy is %v", parameter.Name, name, parameter.Heavy)
			}
		}
	}
}
