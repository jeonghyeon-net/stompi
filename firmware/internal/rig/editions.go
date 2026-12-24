package rig

import (
	"math"
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
)

// edition is how the knobs turn now.
const edition = 6

// turned are the knobs that turn another way since an edition, or another part of their
// way: what to turn each to for what it did.
var turned = [edition + 1]map[string]map[string]func(float32) float32{3: {
	"feedback-drive": {"tone": from(0, 80)},
	"sub-fuzz":       {"tone": from(0, 75)},
	"pulse-fuzz":     {"tone": from(0, 80)},
	"chainsaw":       {"buzz": from(0, 75)},
	"bass-driver":    {"presence": from(20, 100)},
	"muted-strings":  {"ring": bent(1 / 2.5)},
	"pickup":         {"tone": bent(1 / 0.8)},
	"swell":          {"sensitivity": wider},
	"noise-gate":     {"range": over},
	"expander":       {"range": over},
}, 4: {
	"analog": {
		"low":   moved(40, 20),
		"high":  func(value float32) float32 { return min(moved(1500, 5000)(value), 5000) },
		"drive": func(value float32) float32 { return max(0, value-12) / 24 * 20 },
	},
}, 5: {
	"compressor": {
		"knee":    func(value float32) float32 { value = moved(3, 0)(value); return value * value / 36 }, // from dB
		"low-cut": moved(400, 60),
		"makeup":  func(value float32) float32 { return min(moved(12.5, 15)(value)*0.8, 23) },
	},
}, 6: {
	"optical-compressor":      {"warmth": func(value float32) float32 { return value / 2 }}, // it bends more than twice as much
	"delay":                   {"low": lowLoosened, "high": highLoosened},
	"ducking":                 {"low": lowLoosened, "high": highLoosened},
	"multi-tap":               {"low": lowLoosened, "high": highLoosened},
	"tape":                    {"low": lowLoosened, "high": highLoosened},
	"crystals":                {"low": lowLoosened, "high": highLoosened},
	"ping-pong":               {"low": lowLoosened, "high": highLoosened},
	"dual":                    {"low": lowLoosened, "high": highLoosened},
	"reverse":                 {"low": lowLoosened, "high": highLoosened},
	"dream":                   {"low": lowLoosened, "high": highLoosened},
	"rack-delay":              {"low": lowLoosened, "high": highLoosened},
	"low-fidelity-delay":      {"low": lowLoosened, "high": highLoosened},
	"dub-echo":                {"high": highLoosened},
	"raindrops":               {"high": highLoosened},
	"impulse-response-reverb": {"high": highLoosened},
}}

// lowLoosened and highLoosened are for the cuts that let go in the last octave before a guitar
// ends: where their knob stands now to cut at the same frequency.
var lowLoosened, highLoosened = loosened(60, 10), loosened(8000, 22000)

func loosened(end, off float64) func(float32) float32 {
	way := math.Log2(off / end)
	return func(value float32) float32 {
		inside := -math.Log2(float64(value)/end) * math.Copysign(1, way)
		if inside >= 1 {
			return value
		}
		way := math.Abs(way)
		near := min((math.Sqrt(1+4*way*(1-inside))-1)/(2*way), 1)
		return float32(end * math.Pow(2, math.Copysign(1-near, end-off)))
	}
}

// moved is for a knob that nobody has turned if it stands where it stood at first.
func moved(before, now float32) func(float32) float32 {
	return func(value float32) float32 {
		if value == before {
			return now
		}
		return value
	}
}

// from is for a knob in percent that has only a part of its old way.
func from(least, most float32) func(float32) float32 {
	return func(value float32) float32 { return min(max((value-least)/(most-least), 0), 1) * 100 }
}

// bent is for a knob in percent that turned faster at one end.
func bent(power float64) func(float32) float32 {
	return func(value float32) float32 { return 100 * float32(math.Pow(float64(value/100), power)) }
}

func over(value float32) float32 { return 0 - value }

// wider is for the sensitivity of the swell, which now goes on to where only a pick after
// silence counts: both are how far a pick has to rise, in dB over the least.
func wider(value float32) float32 {
	deaf := 1 - float64(value)/100
	rise := deaf * (10 + 8*deaf)
	return 100 * float32(1-(math.Sqrt(2.25*2.25+4*36.25*rise)-2.25)/(2*36.25))
}

// renew has a preset of an older edition sound with the knobs of now as it did, but for
// its models of amps: before 2 they got the guitar far too hot unless somebody saw to it.
func renew(preset *proto.Preset) {
	if preset.Edition >= edition {
		return
	}
	before := preset.Edition
	for _, block := range preset.Chain {
		if at := calibration(block.Kind); before < 2 && at >= 0 && at < len(block.Values) {
			block.Values[at] = 1
		}
	}
	preset.Edition = edition
	kinds := map[uint32]*effect.Kind{}
	renewed := func(block, place uint32, value float32) float32 {
		kind := kinds[block]
		if kind == nil || int(place) >= len(kind.Parameters) {
			return value
		}
		name := kind.Parameters[place].Name
		if name == "blend" && before < 1 {
			value = 100 - value
		}
		for _, since := range turned[before+1:] {
			if now := since[kind.Name][name]; now != nil {
				value = now(value)
			}
		}
		return value
	}
	for _, block := range preset.Chain {
		kinds[block.Id] = effect.Find(block.Kind)
		for place, value := range block.Values {
			block.Values[place] = renewed(block.Id, uint32(place), value)
		}
	}
	for _, scene := range preset.Scenes {
		for i, knob := range preset.Knobs[:min(len(preset.Knobs), len(scene.Values))] {
			scene.Values[i] = renewed(knob.Block, knob.Place, scene.Values[i])
		}
	}
	for _, binding := range preset.Bindings {
		for _, target := range binding.Targets {
			if target.Action == proto.Target_KNOB {
				target.From, target.To = renewed(target.Block, target.Knob, target.From), renewed(target.Block, target.Knob, target.To)
			}
		}
	}
}

// calibration is the place of the knob of a kind that calibrates its input, or -1.
func calibration(kind string) int {
	if found := effect.Find(kind); found != nil {
		return slices.IndexFunc(found.Parameters, func(parameter effect.Parameter) bool { return parameter.Name == "calibrate" })
	}
	return -1
}
