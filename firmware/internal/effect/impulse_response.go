package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "impulse-response", Title: "Impulse Response", Group: "cabinet",
		About: "A real cabinet captured as an impulse response, from TONE3000",
		Files: "impulses",
		New:   func() Block { return &cabinet{} },
		// presets keep the knobs by their order: new ones go to the end
		Params: []Param{
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12, Default: 0},
			{Name: "low", Title: "Low cut", Unit: "Hz", Min: 20, Max: 1200, Default: 20, Log: true},
			{Name: "high", Title: "High cut", Unit: "Hz", Min: 1500, Max: 20000, Default: 20000, Log: true},
			percentKnob("mix", "Mix", 0, 100),
			{Name: "resonance", Title: "Resonance", Unit: "dB", Min: -12, Max: 12},
			{Name: "presence", Title: "Presence", Unit: "dB", Min: -12, Max: 12},
			percentKnob("distance", "Distance", 0, 0),
			{Name: "delay", Title: "Delay", Unit: "ms", Max: 100},
			{Name: "length", Title: "Length", Unit: "%", Min: 1, Max: 100, Default: 100, Log: true},
			switchKnob("phase", "Phase", 0, "as recorded", "minimum"),
			switchKnob("polarity", "Polarity", 0, "normal", "inverted"),
		}})
}

// cabinet plays the sound through the impulse response of a speaker cabinet
// and a microphone, one for each side when the file is stereo, or four from each side to each. The responses
// are made as loud as each other on load. Distance moves the microphone away:
// it takes the lows that a close one adds, and the highs that the air takes.
type cabinet struct {
	responses
	low, high [2]section
	resonance [2]section
	presence  [2]section
	near, air [2]section
	gain, mix ease
	mixes     [MaxFrames]float32
	gains     [MaxFrames]float32
	dry       [2][MaxFrames]float32
	right     [MaxFrames]float32
}

var cabinetRecipe = &recipe{
	sides: 1,
	knobs: []int{8, 9, 7}, // length, phase and delay
	room:  func(taps int) (least, most int) { return taps + Rate/10, taps + Rate/10 },
	taps:  cabinetTaps,
	make: func(h []float32, p shape, _ *impulse) []float32 {
		h = gentle.Clone(h[:cabinetTaps(len(h), shape{p[0]})])
		if p[0] < 100 { // it fades out over the last half
			half := len(h) / 2
			for i := range half {
				h[len(h)-1-i] *= curve(float32(i) / float32(half))
			}
		}
		if choice(p[1], 2) == 1 {
			h = signal.MinimumPhase(h)
		}
		if p[2] == 0 {
			return h
		}
		return append(make([]float32, int(p[2]*Rate/1000)), h...)
	},
}

func cabinetTaps(taps int, p shape) int {
	if p[0] < 100 {
		taps = max(int(p[0]/100*float32(taps)), 16)
	}
	return taps + int(p[2]*Rate/1000)
}

func (c *cabinet) Load(_ string, data []byte) error { return c.load(data, cabinetRecipe) }

func (c *cabinet) stereo() bool { return c.file != nil && len(c.file.channels) > 1 }

func (c *cabinet) Process(x, p []float32, _ *Context) {
	if c.file == nil {
		return
	}
	if !c.stereo() {
		c.process(p, x)
		return
	}
	r := c.right[:len(x)]
	copy(r, x)
	c.process(p, x, r)
	for i := range x {
		x[i] = 0.5 * (x[i] + r[i])
	}
}

func (c *cabinet) ProcessStereo(l, r, p []float32, _ *Context) { c.process(p, l, r) }

func (c *cabinet) process(p []float32, sides ...[]float32) {
	c.turn(p, len(sides[0]))
	gain, mix := signal.Gain(p[0]), p[3]/100
	if choice(p[10], 2) == 1 {
		gain = -gain
	}
	n := len(sides[0])
	mixes, gains := c.mixes[:n], c.gains[:n]
	for i := range mixes {
		mixes[i], gains[i] = c.mix.next(mix), c.gain.next(gain)
	}
	for s, x := range sides {
		copy(c.dry[s][:], x)
	}
	c.convolve(sides...)
	for s, x := range sides {
		dry := c.dry[s][:n]
		c.low[s].aim(signal.HighPass, p[1], math.Sqrt2/2, 0)
		c.high[s].aim(signal.LowPass, p[2], math.Sqrt2/2, 0)
		c.resonance[s].aim(signal.Bell, 90, 1, p[4])
		c.presence[s].aim(signal.HighShelf, 3500, 0.707, p[5])
		c.near[s].aim(signal.LowShelf, 250, 0.6, -0.12*p[6])
		c.air[s].aim(signal.HighShelf, 3000, 0.5, -0.18*p[6])
		c.low[s].filter(x, p[1] > 20)
		c.high[s].filter(x, p[2] < 20000)
		c.resonance[s].filter(x, p[4] != 0)
		c.presence[s].filter(x, p[5] != 0)
		c.near[s].filter(x, p[6] != 0)
		c.air[s].filter(x, p[6] != 0)
		for i, v := range x {
			x[i] = dry[i] + mixes[i]*(gains[i]*v-dry[i])
		}
	}
}

// filter runs over a block, unless it would change nothing.
func (s *section) filter(x []float32, on bool) {
	if on || s.moving {
		filtered(x, s)
	}
}
