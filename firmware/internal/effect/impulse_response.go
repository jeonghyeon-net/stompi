package effect

import (
	"maps"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "impulse-response", Title: "Impulse Response", Group: "cabinet",
		About: "Real cabinets as impulse responses, from TONE3000",
		Files: "impulses",
		New:   func() Block { return &impulseResponse{} },
		// presets keep the knobs by their order: new ones go to the end
		Parameters: []Parameter{
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 12, Default: 0},
			{Name: "low", Title: "Low cut", Unit: "Hz", Min: 20, Max: 1200, Default: 20, Log: true},
			{Name: "high", Title: "High cut", Unit: "Hz", Min: 1500, Max: 20000, Default: 20000, Log: true},
			percentKnob("mix", "Mix", 0, 100),
			{Name: "resonance", Title: "Resonance", Unit: "dB", Min: -12, Max: 12},
			{Name: "presence", Title: "Presence", Unit: "dB", Min: -12, Max: 12},
			percentKnob("distance", "Distance", 0, 0),
			Parameter{Name: "delay", Title: "Delay", Unit: "ms", Max: 100}.heavy(),
			Parameter{Name: "length", Title: "Length", Unit: "%", Min: 1, Max: 100, Default: 100, Log: true}.heavy(),
			switchKnob("phase", "Phase", 0, "as recorded", "minimum").heavy(),
			switchKnob("polarity", "Polarity", 0, "normal", "inverted"),
			percentKnob("balance", "Balance", 0, 50),
			Parameter{Name: "second-delay", Title: "Second delay", Unit: "ms", Max: 20}.heavy(),
			switchKnob("second-polarity", "Second polarity", 0, "normal", "inverted"),
		}})
}

// impulseResponse plays the sound through the impulse response of a speaker cabinet
// and a microphone, one for each side when the file is stereo, or four from
// each side to each. The responses are made as loud as each other on load.
// A second one may play beside the first, as another microphone would: both begin
// at the same time, and the second delay sets them apart.
// Distance moves the microphone away: it takes the lows that a close one adds,
// and the highs that the air takes.
type impulseResponse struct {
	responses
	second    responses
	seconds   [2][MaxFrames]float32
	shares    [2]ease // of the first and of the second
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

var (
	impulseResponseRecipe = cabinetRecipe(7)
	secondResponseRecipe  = cabinetRecipe(12)
)

func cabinetRecipe(delay int) *recipe {
	return &recipe{
		sides: 1,
		knobs: []int{8, 9, delay}, // length and phase too
		room:  func(taps int) (least, most int) { return taps + Rate/10, taps + Rate/10 },
		taps:  cabinetTaps,
		make: func(response []float32, knobs shape, _ *impulse) []float32 {
			response = gentle.Clone(response[:cabinetTaps(len(response), shape{knobs[0]})])
			if knobs[0] < 100 { // it fades out over the last half
				half := len(response) / 2
				for i := range half {
					response[len(response)-1-i] *= curve(float32(i) / float32(half))
				}
			}
			if choice(knobs[1], 2) == 1 {
				response = signal.MinimumPhase(response)
			}
			if knobs[2] == 0 {
				return response
			}
			return append(make([]float32, int(knobs[2]*Rate/1000)), response...)
		},
	}
}

func cabinetTaps(taps int, knobs shape) int {
	if knobs[0] < 100 {
		taps = max(int(knobs[0]/100*float32(taps)), min(taps, 16))
	}
	return taps + int(knobs[2]*Rate/1000)
}

func (c *impulseResponse) Load(_ string, data []byte) error {
	defer c.widen()
	return c.load(data, impulseResponseRecipe)
}

// LoadSecond takes the file to play beside the first.
func (c *impulseResponse) LoadSecond(_ string, data []byte) error {
	defer c.widen()
	return c.second.load(data, secondResponseRecipe)
}

func (c *impulseResponse) widen() { c.wide, c.second.wide = c.stereo(), c.stereo() }

func (c *impulseResponse) works(knob int, _ bool, _ func(int) float32) bool {
	return c.file != nil && (knob < 11 || c.second.file != nil)
}

func (c *impulseResponse) stereo() bool {
	several := func(file *impulse) bool { return file != nil && len(file.channels) > 1 }
	return c.file != nil && (several(c.file) || several(c.second.file))
}

func (c *impulseResponse) holds(knob func(int) float32) (map[any]int, int) {
	memory, streamed := c.responses.holds(knob)
	more, others := c.second.holds(knob)
	if memory != nil {
		maps.Copy(memory, more)
	}
	return memory, streamed + others
}

func (c *impulseResponse) Process(samples, knobs []float32, _ *Context) {
	if c.file == nil {
		return
	}
	if !c.stereo() {
		c.process(knobs, samples)
		return
	}
	right := c.right[:len(samples)]
	copy(right, samples)
	c.process(knobs, samples, right)
	for i := range samples {
		samples[i] = 0.5 * (samples[i] + right[i])
	}
}

func (c *impulseResponse) ProcessStereo(left, right, knobs []float32, _ *Context) {
	c.process(knobs, left, right)
}

func (c *impulseResponse) process(knobs []float32, sides ...[]float32) {
	c.turn(knobs, len(sides[0]))
	gain, mix := signal.Gain(knobs[0]), knobs[3]/100
	if choice(knobs[10], 2) == 1 {
		gain = -gain
	}
	count := len(sides[0])
	mixes, gains := c.mixes[:count], c.gains[:count]
	for i := range mixes {
		mixes[i], gains[i] = c.mix.next(mix), c.gain.next(gain)
	}
	for s, samples := range sides {
		copy(c.dry[s][:], samples)
	}
	c.convolve(sides...)
	if c.second.file != nil {
		c.join(knobs, sides)
	}
	for s, samples := range sides {
		dry := c.dry[s][:count]
		c.low[s].cut(samples, signal.HighPass, knobs[1], knobs[1] <= 20)
		c.high[s].cut(samples, signal.LowPass, knobs[2], knobs[2] >= 20000)
		c.resonance[s].aim(signal.Bell, 90, 1, knobs[4])
		c.presence[s].aim(signal.HighShelf, 3500, 0.707, knobs[5])
		c.near[s].aim(signal.LowShelf, 250, 0.6, -0.12*knobs[6])
		c.air[s].aim(signal.HighShelf, 3000, 0.5, -0.18*knobs[6])
		c.resonance[s].filter(samples, knobs[4] != 0)
		c.presence[s].filter(samples, knobs[5] != 0)
		c.near[s].filter(samples, knobs[6] != 0)
		c.air[s].filter(samples, knobs[6] != 0)
		for i, v := range samples {
			samples[i] = dry[i] + mixes[i]*(gains[i]*v-dry[i])
		}
	}
}

// join adds what the second response makes of the dry sound.
func (c *impulseResponse) join(knobs []float32, sides [][]float32) {
	count := len(sides[0])
	c.second.turn(knobs, count)
	var others [2][]float32
	for s := range sides {
		others[s] = c.seconds[s][:count]
		copy(others[s], c.dry[s][:count])
	}
	c.second.convolve(others[:len(sides)]...)
	share := knobs[11] / 100
	second := share
	if choice(knobs[13], 2) == 1 {
		second = -share
	}
	for i := range count {
		one, other := c.shares[0].next(1-share), c.shares[1].next(second)
		for s, samples := range sides {
			samples[i] = one*samples[i] + other*others[s][i]
		}
	}
}

// filter runs over a block, unless it would change nothing.
func (s *section) filter(samples []float32, on bool) {
	if on || s.moving {
		filtered(samples, s)
	}
}
