package effect

import (
	"errors"
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/neural-amp-modeler"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	tone := func(name, title string) Param { return Param{Name: name, Title: title, Max: 10, Default: 5} }
	register(&Kind{Name: "neural-amp-modeler", Title: "Neural Amp Modeler", Group: "amplifier",
		About: "A model of a real amp, from TONE3000",
		Files: "models", New: func() Block { return &amp{} },
		// presets keep the knobs by their order: new ones go to the end
		Params: []Param{
			{Name: "input", Title: "Input", Unit: "dB", Min: -24, Max: 24},
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 24},
			switchKnob("normalize", "Loudness", 1, "as captured", "normalized", "calibrated"),
			switchKnob("size", "Model size", 0, "full", "smallest", "75%", "50%", "25%"),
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

// amp plays a model of an amp or a pedal, of any format that neural_amp_modeler reads. Those
// that were captured with a gain or a tone knob have them here. Its loudness
// is as the model was captured, or normalized to -18 dB as in the plugin, or
// calibrated: as many dBu as the captured amp gave. The input is calibrated
// when the model gets as many dBu as it did when it was captured. For both the
// pedal has to know what full scale is, in dBu: about 1 with the gain of the
// input all the way down. A size that comes in starts at rest, so the sound
// dips for 10 ms out and 10 ms in on the way, rather than click.
type amp struct {
	model *neural_amp_modeler.Model
	late  int     // how many frames the model delays the sound
	sign  float32 // whether it turns the sound upside down
	size  int
	fade  float32 // of the output, which dips while the size changes and rises after Load

	gate                        gate
	gains                       [MaxFrames]float32
	tight                       section
	tone                        [2][4]section
	dc                          [2]signal.OffsetBlocker
	dry                         *signal.Delay
	input, output, wet, through ease
	right                       [MaxFrames]float32
}

func (a *amp) Load(_ string, data []byte) error {
	m, err := neural_amp_modeler.Load(data)
	if err != nil {
		return err
	}
	if !m.Fit(busiest) {
		return errors.New("the model is too big: a processor of the pedal cannot play it in time")
	}
	a.late, a.sign = m.Delay()
	a.model, a.dry = m, signal.NewDelay(a.late+MaxFrames)
	a.settle()
	return nil
}

func (a *amp) settle() {
	for i := range a.model.Outputs() {
		a.dc[i].Settle(a.model.Rest(i))
	}
}

func (a *amp) memory(knob func(int) float32) [][]float32 {
	if a.model == nil {
		return nil
	}
	return a.model.Memory(sizes[choice(knob(3), len(sizes))])
}

func (a *amp) sleeps() bool { return a.model != nil && a.model.Follows() }

func (a *amp) wake(from Block) {
	model, dry, other := a.model, a.dry, from.(*amp)
	*a = *other
	a.model, a.dry = model, dry
	a.model.Follow(other.model)
	a.dry.Follow(other.dry)
}

func (a *amp) stereo() bool { return a.model != nil && a.model.Outputs() == 2 }

func (a *amp) Process(x, p []float32, _ *Context) {
	if a.model == nil {
		return
	}
	if !a.stereo() {
		a.play(x, nil, p)
		return
	}
	r := a.right[:len(x)]
	a.play(x, r, p)
	for i := range x {
		x[i] = 0.5 * (x[i] + r[i])
	}
}

// ProcessStereo is for a model of two outputs, which has one input.
func (a *amp) ProcessStereo(l, r, p []float32, _ *Context) {
	for i := range l {
		l[i] = 0.5 * (l[i] + r[i])
	}
	a.play(l, r, p)
}

func (a *amp) play(x, r, p []float32) {
	const off = -120
	threshold := p[8]
	if threshold <= -70 {
		threshold = off
	}
	gains := a.gains[:len(x)]
	a.gate.gains(gains, x, x, []float32{threshold, 4, 1, 20, 60, -60})
	db := p[0]
	if level, ok := a.model.InputLevel(); ok && choice(p[11], 2) == 1 {
		db += p[12] - level
	}
	input := signal.Gain(db)
	a.tight.aim(signal.HighPass, p[9], math.Sqrt2/2, 0)
	for i, v := range x {
		if v != v || v > 1e4 || v < -1e4 {
			v = 0 // the model would remember it for its whole receptive field
		}
		a.dry.Write(v)
		x[i] = v * a.input.next(input)
	}
	if p[9] > 20 || a.tight.moving {
		filtered(x, &a.tight)
	}
	dry := a.late + len(x)

	for knob := range a.model.Knobs() {
		a.model.Turn(knob, p[13+knob]/10)
	}
	a.model.Process(x, r)
	db = p[1]
	switch loudness, ok := a.model.Loudness(); choice(p[2], 3) {
	case 1:
		if ok {
			db += -18 - loudness
		}
	case 2:
		if level, ok := a.model.OutputLevel(); ok {
			db += level - p[12]
		}
	}
	output := signal.Gain(db)
	size, target := choice(p[3], len(sizes)), float32(1)
	if a.model.Size(sizes[size]) != a.model.Size(sizes[a.size]) {
		target = 0
	}
	for side, y := range [2][]float32{x, r} {
		if y == nil {
			continue
		}
		t := &a.tone[side]
		t[0].aim(signal.LowShelf, 150, 0.707, 4*(p[4]-5))
		q := float32(0.7)
		if p[5] < 5 {
			q = 1.5
		}
		t[1].aim(signal.Bell, 425, q, 3*(p[5]-5))
		t[2].aim(signal.HighShelf, 1800, 0.707, 2*(p[6]-5))
		t[3].aim(signal.HighShelf, 4500, 0.707, 2.4*(p[7]-5))
		for i, v := range y {
			y[i] = a.dc[side].Process(v)
		}
		filtered(y, &t[0], &t[1], &t[2], &t[3])
	}
	wet, through := balance(p[10])
	for i := range x {
		a.fade = towards(a.fade, target, 1.0/fade)
		g := a.output.next(output) * curve(a.fade) * gains[i] * a.wet.next(wet)
		d := a.sign * a.dry.At(dry-i) * a.through.next(through)
		x[i] = x[i]*g + d
		if r != nil {
			r[i] = r[i]*g + d
		}
	}
	if target == 0 && a.fade == 0 {
		a.size = size
		a.model.SetSize(sizes[size])
		a.settle()
	}
}
