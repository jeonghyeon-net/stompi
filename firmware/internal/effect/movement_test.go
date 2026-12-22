package effect

import (
	"math"
	"testing"
)

func init() {
	swaying = append(swaying, "bucket-chorus", "studio-chorus", "twin-phaser", "tube-tremolo", "singing-vibrato", "random-phaser")
	setup("studio-chorus", "circle", map[string]float32{"dry": 0, "rate": 1.5})
	setup("singing-vibrato", "breath", map[string]float32{"depth": 100, "wait": 10, "rise": 20})
	setup("singing-vibrato", "human", map[string]float32{"depth": 100, "wait": 10, "rise": 20})
	setup("tube-tremolo", "rate", map[string]float32{"depth": 100})
	setup("singing-vibrato", "rate", map[string]float32{"depth": 100, "wait": 10, "rise": 20})
	setup("bucket-chorus", "spread", map[string]float32{"depth": 100})
	setup("bucket-chorus", "sync", map[string]float32{"mode": 1, "depth": 100})
	setup("bucket-chorus", "tone", map[string]float32{"mode": 1})
	setup("tube-tremolo", "lag", map[string]float32{"depth": 100})
	setup("random-phaser", "rate", map[string]float32{"sync": 0})
	setup("random-phaser", "spread", map[string]float32{"range": 100})
	for _, knob := range []string{"wait", "rise"} { // TestSingingVibratoWaits
		measured["singing-vibrato "+knob] = true
	}
	for _, knob := range bending {
		measured[knob.kind+" "+knob.name] = true
	}
}

// bending are knobs that TestMovementBends looks after, since the bands of the other
// test hardly hear a pitch that sways.
var bending = []struct {
	kind, name string
	delay      func(Stereo) float32
}{
	{"bucket-chorus", "rate", func(block Stereo) float32 { return block.(*bucketChorus).sides[0].at.now }},
	{"bucket-chorus", "depth", func(block Stereo) float32 { return block.(*bucketChorus).sides[0].at.now }},
	{"studio-chorus", "rate", func(block Stereo) float32 { return block.(*studioChorus).voices[0].at.now }},
	{"studio-chorus", "depth", func(block Stereo) float32 { return block.(*studioChorus).voices[0].at.now }},
	{"singing-vibrato", "depth", func(block Stereo) float32 { return block.(*singingVibrato).sides[0].at.now }},
}

func TestMovementBends(t *testing.T) {
	for _, test := range bending {
		kind := Find(test.kind)
		index := knob(t, kind, test.name)
		p := kind.Parameters[index]
		middle := (p.Min + p.Max) / 2
		if p.Log {
			middle = float32(math.Sqrt(float64(p.Min * p.Max)))
		}
		var bends [3]float64
		for i, value := range []float32{p.Min, middle, p.Max} {
			block, knobs := kind.New().(*widened).Stereo, kind.Defaults()
			knobs[index] = value
			var last float64
			for at := 0; at < 25*Rate; at += span {
				var left, right [span]float32
				block.ProcessStereo(left[:], right[:], knobs, &Context{Tempo: 120})
				now := float64(test.delay(block))
				if at > Rate {
					bends[i] = max(bends[i], math.Abs(1200*math.Log2(1-(now-last)/span)))
				}
				last = now
			}
		}
		t.Logf("%-16s %-6s %5.1f, %5.1f and %5.1f cents", test.kind, test.name, bends[0], bends[1], bends[2])
		if bends[1]-bends[0] < 6 || bends[2]-bends[1] < 12 || bends[2]-bends[0] < 25 {
			t.Errorf("%s of %s bends the pitch by %.1f, %.1f and %.1f cents only", test.name, test.kind, bends[0], bends[1], bends[2])
		}
	}
}

// A held note begins to sway when the knobs say.
func TestSingingVibratoWaits(t *testing.T) {
	kind := Find("singing-vibrato")
	for _, test := range []struct{ wait, rise, still, full float32 }{{200, 100, 0.15, 0.6}, {800, 100, 0.75, 1.2}, {200, 1500, 0.2, 2}} {
		vibrato, knobs := newSingingVibrato(), kind.Defaults()
		knobs[knob(t, kind, "wait")], knobs[knob(t, kind, "rise")], knobs[knob(t, kind, "human")] = test.wait, test.rise, 0
		in, second := strum(3, 220), float32(0)
		for at := 0; at+span <= len(in); at += span {
			before := second
			second = float32(at) / Rate
			vibrato.ProcessStereo(in[at:at+span], make([]float32, span), knobs, &Context{})
			if depth := vibrato.depth[1]; before < test.still && second >= test.still && depth > 0.1 || before < test.full && second >= test.full && depth < 0.9 {
				t.Errorf("waits %v ms and rises for %v: %.2f of the depth after %.2f s", test.wait, test.rise, depth, second)
			}
		}
	}
}
