package effect

import (
	"math"
	"testing"
	"time"
)

// knobs is TestEveryKnobIsHeard for a kind that plays a file: each knob is
// turned with others at values, and all of them must be heard.
func knobs(t *testing.T, kind *Kind, load func(knob string) Block, values map[string]map[string]float32, skip ...string) {
	for i, parameter := range kind.Parameters {
		at := func(value float32) sound {
			knobs := kind.Defaults()
			for name, v := range values[parameter.Name] {
				knobs[kind.index(name)] = v
			}
			knobs[i] = value
			block := load(parameter.Name)
			slot := NewSlot(1, kind, block, true, knobs)
			slot.Warm()
			ready(block)
			return heard(&Chain{Slots: []*Slot{slot}}, testSound)
		}
		if len(parameter.Choices) > 0 {
			var all []sound
			for c := range parameter.Choices {
				all = append(all, at(float32(c)))
			}
			for first := range all {
				for b := range first {
					d := all[first].apart(all[b])
					t.Logf("%-10s %5.1f dB between %s and %s", parameter.Name, d, parameter.Choices[b], parameter.Choices[first])
					if d < 1.5 && !contains(skip, parameter.Name) {
						t.Errorf("%s: %s and %s are only %.1f dB apart", parameter.Name, parameter.Choices[b], parameter.Choices[first], d)
					}
				}
			}
			continue
		}
		middle := (parameter.Min + parameter.Max) / 2
		if parameter.Log {
			middle = float32(math.Sqrt(float64(parameter.Min) * float64(parameter.Max)))
		}
		low, average, high := at(parameter.Min), at(middle), at(parameter.Max)
		whole, first, second := low.apart(high), low.apart(average), average.apart(high)
		t.Logf("%-10s %5.1f dB, by halves %.1f and %.1f", parameter.Name, whole, first, second)
		if whole < 3 || first < 1 || second < 1 {
			t.Errorf("%s: only %.1f dB from end to end, by halves %.1f and %.1f", parameter.Name, whole, first, second)
		}
	}
}

func contains(all []string, text string) bool {
	for _, v := range all {
		if v == text {
			return true
		}
	}
	return false
}

// ready waits until a block has made the responses that its knobs ask for.
func ready(block Block) {
	var responses *responses
	if made, ok := block.(*widened); ok {
		if reverb, ok := made.Stereo.(*impulseResponseReverb); ok {
			responses = &reverb.responses
		}
	} else if cabinet, ok := block.(*impulseResponse); ok {
		responses = &cabinet.responses
	}
	for responses != nil && responses.busy && responses.ready.Load() == nil {
		time.Sleep(time.Millisecond)
	}
}
