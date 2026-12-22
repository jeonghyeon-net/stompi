package effect

import (
	"math"
	"testing"
	"time"
)

// knobs is TestEveryKnobIsHeard for a kind that plays a file: each knob is
// turned with others at values, and all of them must be heard.
func knobs(t *testing.T, k *Kind, load func(knob string) Block, values map[string]map[string]float32, skip ...string) {
	for i, param := range k.Params {
		at := func(v float32) sound {
			p := k.Defaults()
			for name, v := range values[param.Name] {
				p[k.index(name)] = v
			}
			p[i] = v
			b := load(param.Name)
			s := NewSlot(1, k, b, true, p)
			s.Warm()
			shaped(b)
			return heard(s)
		}
		if len(param.Choices) > 0 {
			var all []sound
			for c := range param.Choices {
				all = append(all, at(float32(c)))
			}
			for a := range all {
				for b := range a {
					d := all[a].apart(all[b])
					t.Logf("%-10s %5.1f dB between %s and %s", param.Name, d, param.Choices[b], param.Choices[a])
					if d < 1.5 && !contains(skip, param.Name) {
						t.Errorf("%s: %s and %s are only %.1f dB apart", param.Name, param.Choices[b], param.Choices[a], d)
					}
				}
			}
			continue
		}
		middle := (param.Min + param.Max) / 2
		if param.Log {
			middle = float32(math.Sqrt(float64(param.Min) * float64(param.Max)))
		}
		low, mid, high := at(param.Min), at(middle), at(param.Max)
		whole, first, second := low.apart(high), low.apart(mid), mid.apart(high)
		t.Logf("%-10s %5.1f dB, by halves %.1f and %.1f", param.Name, whole, first, second)
		if whole < 3 || first < 1 || second < 1 {
			t.Errorf("%s: only %.1f dB from end to end, by halves %.1f and %.1f", param.Name, whole, first, second)
		}
	}
}

func contains(all []string, s string) bool {
	for _, v := range all {
		if v == s {
			return true
		}
	}
	return false
}

// shaped waits until a block has made the responses that its knobs ask for.
func shaped(b Block) {
	var r *responses
	switch b := b.(type) {
	case *cabinet:
		r = &b.responses
	case *widened:
		r = &b.Stereo.(*place).responses
	default:
		return
	}
	for r.busy && r.ready.Load() == nil {
		time.Sleep(time.Millisecond)
	}
}

// heard plays the test sound through a slot.
func heard(s *Slot) sound {
	s.level = 1
	c := &Chain{Slots: []*Slot{s}}
	n := len(testSound)
	both := append(append([]float32(nil), testSound...), testSound...)
	for at := 0; at < n; at += Frames {
		to := min(at+Frames, n)
		if l, r := both[at:to], both[n+at:n+to]; !c.Process(l, r, &Context{Tempo: 120}) {
			copy(r, l)
		}
	}
	return hear(both)
}
