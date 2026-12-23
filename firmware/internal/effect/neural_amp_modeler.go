package effect

import (
	"errors"
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/neural-amp-modeler"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	tone := func(name, title string) Parameter { return Parameter{Name: name, Title: title, Max: 10, Default: 5} }
	register(&Kind{Name: "neural-amp-modeler", Title: "Neural Amp Modeler", Group: "amplifier",
		About: "A model of a real amp, from TONE3000",
		Files: "models", New: func() Block { return &neuralAmpModeler{} },
		// presets keep the knobs by their order: new ones go to the end
		Parameters: []Parameter{
			{Name: "input", Title: "Input", Unit: "dB", Min: -24, Max: 24},
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 24},
			switchKnob("normalize", "Loudness", 1, "as captured", "normalized", "calibrated"),
			switchKnob("size", "Model size", 0, "full", "smallest", "75%", "50%", "25%").heavy(),
			tone("bass", "Bass"),
			tone("middle", "Middle"),
			tone("treble", "Treble"),
			tone("presence", "Presence"),
			{Name: "gate", Title: "Gate", Unit: "dB", Min: -70, Max: 0, Default: -70},
			{Name: "tight", Title: "Tight", Unit: "Hz", Min: 20, Max: 800, Default: 20, Log: true},
			percentKnob("mix", "Mix", 0, 100),
			switchKnob("calibrate", "Input calibration", 0, "off", "on"),
			{Name: "full-scale", Title: "Full scale", Unit: "dBu", Min: -40, Max: 24, Default: 1},
			tone("drive", "Captured gain"),
			tone("tone", "Captured tone"),
		}})
}

// sizes are what the choices of size ask of a model that comes in several.
var sizes = [5]float64{1, 0, 0.75, 0.5, 0.25}

// busiest is the most of the time of a processor that a model may take.
var busiest = 0.75

// neuralAmpModeler plays a model of an amp or a pedal, of any format that
// neural_amp_modeler reads. Those that were captured with a gain or a tone knob
// have them here. Its loudness is as the model was captured, or normalized to
// that of the guitar, or calibrated: as many dBu as the captured amp gave.
// The input is calibrated when the model gets as many dBu as it did when it was
// captured. For both the pedal has to know what full scale is, in dBu: about 1
// with the gain of the input all the way down. A size that comes in starts at
// rest, so the sound dips for 10 ms out and 10 ms in on the way, rather than
// click.
type neuralAmpModeler struct {
	model *neural_amp_modeler.Model
	late  int     // how many frames the model delays the sound
	sign  float32 // whether it turns the sound upside down
	gain  float32 // in dB, how much louder than a guitar it plays it
	size  int
	fade  float32 // of the output, which dips while the size changes and rises after Load

	gate                        noiseGate
	gains                       [MaxFrames]float32
	tight                       section
	tone                        [2][4]section
	offset                      [2]signal.OffsetBlocker
	dry                         *signal.Delay
	input, output, wet, through ease
	right                       [MaxFrames]float32
}

func (a *neuralAmpModeler) Load(_ string, data []byte) error {
	model, err := neural_amp_modeler.Load(data)
	if err != nil {
		return err
	}
	if !model.Fit(busiest) {
		return errors.New("the model is too big: a processor of the pedal cannot play it in time")
	}
	a.late, a.sign = model.Delay()
	a.gain = hears(model)
	a.model, a.dry = model, signal.NewDelay(a.late+MaxFrames)
	a.settle()
	return nil
}

// hears plays noise as low and as loud as a guitar through a model, which it leaves
// at rest, and returns by how many dB that comes out louder. What a file says of its
// loudness is about a much louder sound, and many say nothing.
func hears(model *neural_amp_modeler.Model) float32 {
	const blocks = 32
	var samples, second [MaxFrames]float32
	var right []float32
	if model.Outputs() == 2 {
		right = second[:]
	}
	low, before, after, seed := pole(300, 1), pole(100, 1), pole(100, 1), uint32(1)
	var in, out float32
	for block := range blocks {
		for i := range samples {
			seed = seed*1664525 + 1013904223
			value, _ := low.Process(0.5 * float32(int32(seed)) / (1 << 31))
			samples[i] = value
			if _, value = before.Process(value); block >= blocks/2 {
				in += value * value
			}
		}
		gentle.Rest()
		model.Process(samples[:], right)
		for _, value := range samples {
			if _, value = after.Process(value); block >= blocks/2 {
				out += value * value
			}
		}
	}
	model.Reset()
	return min(max(10*float32(math.Log10(float64(max(out, 1e-12)/in))), -40), 40)
}

func (a *neuralAmpModeler) settle() {
	for i := range a.model.Outputs() {
		a.offset[i].Settle(a.model.Rest(i))
	}
}

func (a *neuralAmpModeler) memory(knob func(int) float32) [][]float32 {
	if a.model == nil {
		return nil
	}
	return a.model.Memory(sizes[choice(knob(3), len(sizes))])
}

// works depends on what the model came with: sizes, knobs and levels.
func (a *neuralAmpModeler) works(knob int, _ bool, knobs func(int) float32) bool {
	if a.model == nil {
		return false
	}
	_, input := a.model.InputLevel()
	_, output := a.model.OutputLevel()
	switch knob {
	case 3:
		return a.model.Sizes() > 1
	case 11:
		return input
	case 12: // full scale, for what is calibrated
		return input && choice(knobs(11), 2) == 1 || output && choice(knobs(2), 3) == 2
	case 13, 14:
		return a.model.Knobs() > knob-13
	}
	return true
}

func (a *neuralAmpModeler) sleeps() bool { return a.model != nil && a.model.Follows() }

func (a *neuralAmpModeler) wake(from Block) {
	model, dry, other := a.model, a.dry, from.(*neuralAmpModeler)
	*a = *other
	a.model, a.dry = model, dry
	a.model.Follow(other.model)
	a.dry.Follow(other.dry)
}

func (a *neuralAmpModeler) stereo() bool { return a.model != nil && a.model.Outputs() == 2 }

func (a *neuralAmpModeler) Process(samples, knobs []float32, _ *Context) {
	if a.model == nil {
		return
	}
	if !a.stereo() {
		a.play(samples, nil, knobs)
		return
	}
	right := a.right[:len(samples)]
	a.play(samples, right, knobs)
	for i := range samples {
		samples[i] = 0.5 * (samples[i] + right[i])
	}
}

// ProcessStereo is for a model of two outputs, which has one input.
func (a *neuralAmpModeler) ProcessStereo(left, right, knobs []float32, _ *Context) {
	for i := range left {
		left[i] = 0.5 * (left[i] + right[i])
	}
	a.play(left, right, knobs)
}

func (a *neuralAmpModeler) play(samples, right, knobs []float32) {
	const off = -120
	threshold := knobs[8]
	if threshold <= -70 {
		threshold = off
	}
	gains := a.gains[:len(samples)]
	a.gate.gains(gains, samples, samples, []float32{threshold, 4, 0.3, 20, 60, -60})
	decibels := knobs[0]
	if level, ok := a.model.InputLevel(); ok && choice(knobs[11], 2) == 1 {
		decibels += knobs[12] - level
	}
	input := signal.Gain(decibels)
	a.tight.aim(signal.HighPass, knobs[9], math.Sqrt2/2, 0)
	for i, value := range samples {
		if value != value || value > 1e4 || value < -1e4 {
			value = 0 // the model would remember it for its whole receptive field
		}
		a.dry.Write(value)
		samples[i] = value * a.input.next(input)
	}
	if knobs[9] > 20 || a.tight.moving {
		filtered(samples, &a.tight)
	}
	dry := a.late + len(samples)

	for knob := range a.model.Knobs() {
		a.model.Turn(knob, knobs[13+knob]/10)
	}
	a.model.Process(samples, right)
	decibels = knobs[1]
	switch choice(knobs[2], 3) {
	case 1:
		decibels -= a.gain
	case 2:
		if level, ok := a.model.OutputLevel(); ok {
			decibels += level - knobs[12]
		}
	}
	loud := signal.Gain(decibels)
	size, target := choice(knobs[3], len(sizes)), float32(1)
	if a.model.Size(sizes[size]) != a.model.Size(sizes[a.size]) {
		target = 0
	}
	for index, side := range [2][]float32{samples, right} {
		if side == nil {
			continue
		}
		tone := &a.tone[index]
		tone[0].aim(signal.LowShelf, 150, 0.707, 4*(knobs[4]-5))
		q := float32(0.7)
		if knobs[5] < 5 {
			q = 1.5
		}
		tone[1].aim(signal.Bell, 425, q, 3*(knobs[5]-5))
		tone[2].aim(signal.HighShelf, 1800, 0.707, 2*(knobs[6]-5))
		tone[3].aim(signal.HighShelf, 4500, 0.707, 2.4*(knobs[7]-5))
		for i, v := range side {
			side[i] = a.offset[index].Process(v)
		}
		filtered(side, &tone[0], &tone[1], &tone[2], &tone[3])
	}
	wet, through := blendOf(knobs[10])
	for i := range samples {
		a.fade = towards(a.fade, target, 1.0/fade)
		g := a.output.next(loud) * curve(a.fade) * gains[i] * a.wet.next(wet)
		d := a.sign * a.dry.At(dry-i) * a.through.next(through)
		samples[i] = samples[i]*g + d
		if right != nil {
			right[i] = right[i]*g + d
		}
	}
	if target == 0 && a.fade == 0 {
		a.size = size
		a.model.SetSize(sizes[size])
		a.settle()
	}
}
