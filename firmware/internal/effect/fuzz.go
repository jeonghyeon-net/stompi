package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "fuzz", Title: "Fuzz", Group: "drive", New: func() Block { return &fuzz{} },
		Params: []Param{
			{Name: "fuzz", Title: "Fuzz", Unit: "%", Min: 0, Max: 100, Default: 70},
			{Name: "tone", Title: "Tone", Unit: "%", Min: 0, Max: 100, Default: 50},
			levelParam,
			{Name: "bias", Title: "Bias", Unit: "%", Min: 0, Max: 100, Default: 70},
			{Name: "voicing", Title: "Voicing", Choices: []string{"vintage", "sustain", "octave"}, Max: 2, Default: 1},
			lowsParam, blendParam,
		}})
}

const (
	vintage = iota
	sustain
	octave
)

// fuzzTrims keep each voicing about as loud as a clean guitar, in dB.
var fuzzTrims = [3]float32{-15, -23, -20}

// fuzz has three voicing choices, each a few stages at four times the rate, after
// the models of Yeh's thesis. Vintage is two transistors that clip unevenly
// about a bias, which the playing shifts: starved of bias it gates and
// sputters as a note dies, and with modest gain it cleans up as the guitar's
// volume goes down. Sustain is two soft clippers in a row with filters
// between, and a tone that scoops the mids. Octave clips softly, then folds
// the wave over, which doubles its pitch, and clips again.
type fuzz struct {
	split split
	over  dsp.Oversampler8
	swap  swap
	in    dsp.OnePole // what couples the guitar in, and for octave the low pass first
	gain  dsp.Smooth
	bias  dsp.Smooth
	env   dsp.Envelope
	first dsp.SoftClip
	last  dsp.SoftClip
	fold  dsp.Rectifier
	high  dsp.OnePole // between the stages
	low   dsp.OnePole
	dc    dsp.OnePole
	scoop [2]dsp.OnePole
	at    glide
	tone  dsp.OnePole
	mix   dsp.Smooth
}

func (f *fuzz) Process(x, p []float32, _ *Context) {
	amount, bright, bias := p[0]/100, p[1]/100, p[3]/100
	want := choice(p[4], 3)
	blend, level := f.split.aim(p[5], p[6], p[2]+fuzzTrims[f.swap.now])
	if f.at.aim(800 * float32(math.Pow(12.5, float64(bright)))) {
		f.env.Times(0.005, 0.1)
		f.dc.Tune(15)
		f.scoop[0].Tune(500)
		f.scoop[1].Tune(1500)
		f.tone.Tune(f.at.hz())
		f.mix.Value = bright
		f.bias.Value = 2.5 * (1 - bias)
	}
	for i := range x {
		low, high := f.split.parts(x[i])
		voice, fade, changed := f.swap.next(want)
		if changed {
			f.voice(voice)
			f.gain.Value = 0
			level = dsp.DB(p[2] + fuzzTrims[voice])
		}
		var y float32
		switch voice {
		case vintage:
			y = f.vintage(high, amount, bias)
		case sustain:
			y = f.sustain(high, amount)
		default:
			y = f.octave(high, amount)
		}
		_, y = f.dc.Process(y)
		if voice == sustain {
			m := f.mix.Next(bright)
			l, _ := f.scoop[0].Process(y)
			_, h := f.scoop[1].Process(y)
			y = 2 * ((1-m)*l + m*h)
		} else {
			if f.at.next() {
				f.tone.Tune(f.at.hz())
			}
			y, _ = f.tone.Process(y)
		}
		x[i] = f.split.join(low, high, fade*y, blend, level)
	}
}

// voice readies a voicing to come in, from silence.
func (f *fuzz) voice(v int) {
	f.in.Reset()
	f.high.Reset()
	f.low.Reset()
	f.first.Reset()
	f.last.Reset()
	f.fold.Reset()
	switch v {
	case vintage:
		f.in.Tune(100)
		f.first.Knees(1, 0.6)
	case sustain:
		f.in.Tune(100)
		f.high.Tune(100.0 / oversampled)
		f.low.Tune(4000.0 / oversampled)
		f.first.Knees(1, 1)
		f.last.Knees(1, 1)
	case octave:
		f.in.Tune(3000)
		f.high.Tune(20.0 / oversampled)
		f.first.Knees(1, 1)
		f.last.Knees(1, 1)
	}
}

func (f *fuzz) vintage(x, amount, bias float32) float32 {
	_, x = f.in.Process(x)
	// its input draws on the guitar, so the gain falls with the guitar's
	// volume and it cleans up
	e := f.env.Next(x)
	g := f.gain.Next(dsp.DB(36*amount)) * e / (e + 0.02)
	// the playing pushes the bias further from the middle, the more so the
	// more starved it is, and it takes a moment to come back
	b := f.bias.Next(2.5*(1-bias)) * (1 + 0.5*min(g*e, 1))
	rest := f.first.Curve(b)
	v := f.over.Up(g * x)
	for j := range v {
		v[j] = f.first.Process(v[j]+b) - rest
	}
	return f.over.Down(v)
}

func (f *fuzz) sustain(x, amount float32) float32 {
	_, x = f.in.Process(x)
	g := f.gain.Next(dsp.DB(6 + 30*amount))
	v := f.over.Up(x)
	for j := range v {
		y := f.first.Process(g * v[j])
		_, y = f.high.Process(y)
		y, _ = f.low.Process(y)
		v[j] = f.last.Process(g * y)
	}
	return f.over.Down(v)
}

func (f *fuzz) octave(x, amount float32) float32 {
	x, _ = f.in.Process(x)
	g := f.gain.Next(dsp.DB(6 + 24*amount))
	v := f.over.Up(x)
	for j := range v {
		y := f.fold.Process(f.first.Process(4 * v[j]))
		_, y = f.high.Process(y)
		v[j] = f.last.Process(g * y)
	}
	return f.over.Down(v)
}
