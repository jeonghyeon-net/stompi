package effect

import (
	"math"
	"slices"
	"testing"
)

// The knobs for the highs and those for the lows, by title and unit: whether there is
// more of them, or less, the further it is turned up.
var (
	highs = map[string]float64{"Tone %": 1, "Tone Hz": 1, "Tone dB": 1, "Treble %": 1, "Treble dB": 1, "Presence %": 1, "Presence dB": 1,
		"High %": 1, "High dB": 1, "High Hz": 1, "High cut Hz": 1, "Air %": 1, "Air dB": 1, "Top dB": 1, "Buzz %": 1, "Bright %": 1,
		"Brightness %": 1, "High gain dB": 1, "High shelf dB": 1, "High shelf gain dB": 1, "Twang %": 1, "Sparkle %": 1, "Tilt dB": 1,
		"Filter Hz": 1, "Cutoff Hz": 1, "Damping %": -1, "High cut %": -1, "Cut %": -1, "Filter %": -1, "Cable m": -1, "Mute %": -1, "Slew %": -1}
	lows = map[string]float64{"Bass %": 1, "Bass dB": 1, "Low %": 1, "Low dB": 1, "Low gain dB": 1, "Low shelf dB": 1, "Low shelf gain dB": 1,
		"Thump %": 1, "Low cut Hz": -1, "Low Hz": -1, "Tight Hz": -1}
)

func init() {
	// what opens the filter by itself would hide its cutoff
	setup("wave-synthesizer", "cutoff", map[string]float32{"envelope": 0})
	setup("synthesizer", "cutoff", map[string]float32{"sweep": 0})
	setup("chord-synthesizer", "cutoff", map[string]float32{"sweep": 0})
}

// unproven are the knobs that this test cannot hear yet, or that are still to be repaired.
var unproven = []string{"reverb damping", "ducked-reverb damping", "pulse-reverb damping", "shimmer damping", "snowfall damping", "choir-reverb damping",
	"bloom damping", "ducking low", "low-fidelity-delay low", "octaver tone", "polyphonic-octave tone", "freeze tone", "choir bright", "chorus cut", "dimension cut"}

// share is how loud the bands of a sound from one on are to the others, in dB.
func (s sound) share(from int) float64 {
	const silence = 1e-7 // of a picture
	above, below := 1e-9, 1e-9
	for _, side := range s {
		for _, now := range side {
			for band, loud := range now {
				if power := math.Pow(10, loud/10) - silence; band < from {
					below += power
				} else {
					above += power
				}
			}
		}
	}
	return 10 * math.Log10(above/below)
}

// quarters returns a knob at its least, after each quarter of its way as it is drawn, and at its most.
func (p *Parameter) quarters() (values [5]float32) {
	for i := range values {
		part := float32(i) / 4
		values[i] = p.Min + part*(p.Max-p.Min)
		if p.Log {
			values[i] = p.Min * float32(math.Pow(float64(p.Max/p.Min), float64(part)))
		}
	}
	return values
}

// A knob for the highs or the lows turns the way that its name says, all the way.
func TestTonesTurnTheRightWay(t *testing.T) {
	for _, kind := range Kinds() {
		if kind.Files != "" || kind.Name == "looper" {
			continue
		}
		t.Run(kind.Name, func(t *testing.T) {
			t.Parallel()
			for i, parameter := range kind.Parameters {
				name := parameter.Title + " " + parameter.Unit
				way, borders := highs[name], []int{9, 14} // 1 kHz and 2.3 kHz
				if lows[name] != 0 {
					way, borders = -lows[name], []int{2, 4} // 200 and 400 Hz
				}
				if way == 0 || slices.Contains(unproven, kind.Name+" "+parameter.Name) {
					continue
				}
				knobs := plain(kind)
				for name, v := range setups[kind.Name+"."+parameter.Name] {
					knobs[kind.index(name)] = v
				}
				var sounds [5]sound
				for at, value := range parameter.quarters() {
					knobs[i] = value
					sounds[at] = through(kind, knobs)
				}
				shares := make([][5]float64, len(borders))
				if !slices.ContainsFunc(borders, func(border int) bool {
					of, right := &shares[slices.Index(borders, border)], true
					for at := range sounds {
						of[at] = way * sounds[at].share(border)
						right = right && (at == 0 || of[at] > of[at-1]-0.3)
					}
					return right && of[4]-of[0] > 1
				}) {
					t.Errorf("%s: %.1f", name, shares)
				}
			}
		})
	}
}
