package effect

import (
	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
	"github.com/jeonghyeon-net/stompi/firmware/internal/nam"
)

func init() {
	register(&Kind{Name: "amp", Title: "NAM", Group: "amp",
		About: "A model of a real amp, from TONE3000",
		Files: "models", New: func() Block { return &amp{} },
		Params: []Param{
			{Name: "input", Title: "Input", Unit: "dB", Min: -24, Max: 24},
			{Name: "level", Title: "Level", Unit: "dB", Min: -24, Max: 24},
			{Name: "normalize", Title: "Normalize", Max: 1, Default: 1, Choices: []string{"off", "on"}},
			{Name: "size", Title: "Size", Max: 1, Choices: []string{"full", "lite"}},
		}})
}

// amp plays a model of an amp or a pedal from Neural Amp Modeler. Normalize
// brings every model to the level the plugin does, -18 dB less the loudness
// its file gives. Size chooses between the models of an A2 file: the one
// that comes in starts at rest, as after silence, so the sound dips for 10 ms
// out and 10 ms in on the way, rather than click.
type amp struct {
	model        *nam.Model
	input, level dsp.Smooth
	dc           dsp.DCBlocker
	lite         bool
	right        [MaxFrames]float32 // of a model in stereo, whose left side plays
	fade         float32            // of the output, which dips while the size changes and rises after Load
}

func (a *amp) Load(_ string, data []byte) error {
	m, err := nam.Load(data)
	if err != nil {
		return err
	}
	a.model, a.lite = m, false
	a.dc.Settle(m.Rest(0))
	return nil
}

func (a *amp) Process(x, p []float32, _ *Context) {
	if a.model == nil {
		return
	}
	in := dsp.DB(p[0])
	for i, v := range x {
		v *= a.input.Next(in)
		if v != v || v > 1e4 || v < -1e4 {
			v = 0 // the model would remember it for its whole receptive field
		}
		x[i] = v
	}
	if a.model.Outputs() == 1 {
		a.model.Process(x, nil)
	} else {
		a.model.Process(x, a.right[:len(x)])
	}
	gain := dsp.DB(p[1])
	if loudness, ok := a.model.Loudness(); ok && p[2] >= 0.5 {
		gain *= dsp.DB(-18 - loudness)
	}
	lite := p[3] >= 0.5
	target := float32(1)
	if lite != a.lite && a.model.Sizes() > 1 {
		target = 0
	}
	for i := range x {
		a.fade = towards(a.fade, target, 1.0/fade)
		x[i] = a.dc.Process(x[i]) * a.level.Next(gain) * curve(a.fade)
	}
	if target == 0 && a.fade == 0 {
		a.lite = lite
		size := 1.0
		if lite {
			size = 0
		}
		a.model.SetSize(size)
		a.dc.Settle(a.model.Rest(0))
	}
}
