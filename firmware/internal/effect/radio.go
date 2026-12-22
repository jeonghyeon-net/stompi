package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "radio", Title: "Radio", Group: "filter",
		About: "A small radio, a phone, a megaphone",
		New:   func() Block { return newRadio() },
		Params: []Param{
			hzKnob("low", "Low", 80, 1200, 450),
			hzKnob("high", "High", 1000, 9000, 2800),
			percentKnob("honk", "Honk", 0, 50),
			{Name: "grit", Title: "Grit", Unit: "dB", Min: 0, Max: 40, Default: 20},
			percentKnob("fading", "Fading", 0, 40),
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// radio is a small speaker far from the station: a narrow band with steep
// sides, a honk in its middle, a cheap amplifier that clips unevenly at
// twice the rate, and the slow fading of short waves, which reach it on two
// ways whose lengths wander.
type radio struct {
	sides                      [2]radioSide
	low, high                  glide
	near, far                  signal.Oscillator
	honk, in, out, fading, wet signal.Smooth
	ways, levels, fades, wets  [MaxFrames]float32
}

type radioSide struct {
	lows, highs [2]signal.StateVariable
	middle      signal.StateVariable
	over        signal.Twice
	narrowed    [MaxFrames]float32
	doubled     [2 * MaxFrames]float32
	dc          signal.OnePole
	way         *signal.Delay
}

func newRadio() *radio {
	r := &radio{honk: signal.Smooth{Value: 0.5}, in: signal.Smooth{Value: 10}, out: signal.Smooth{Value: makeup(10)}, fading: signal.Smooth{Value: 0.4}, wet: signal.Smooth{Value: 1}}
	for i := range r.sides {
		r.sides[i].dc.Tune(20)
		r.sides[i].way = signal.NewDelay(Rate / 200)
	}
	return r
}

func (r *radio) Process(x, p []float32, c *Context) { r.play([][]float32{x}, p) }
func (r *radio) ProcessStereo(left, right, p []float32, c *Context) {
	r.play([][]float32{left, right}, p)
}

func (r *radio) tune() {
	for i := range r.sides {
		s := &r.sides[i]
		// Butterworth, of fourth order each
		for j, q := range [2]float32{0.541, 1.307} {
			s.lows[j].Tune(r.low.hz(), q)
			s.highs[j].Tune(r.high.hz(), q)
		}
		s.middle.Tune(signal.Exp2(0.4*r.low.now+0.6*r.high.now), 4)
	}
}

func (r *radio) play(sides [][]float32, p []float32) {
	first := r.low.aim(p[0])
	if r.high.aim(p[1]) || first {
		r.tune()
	}
	drive := signal.Gain(p[3])
	level := makeup(drive)
	const bias = 0.3
	rest := signal.Tanh(bias)
	for i := range sides[0] {
		moved := r.low.next()
		if r.high.next() || moved {
			r.tune()
		}
		honk, in, out := r.honk.Next(p[2]/100), r.in.Next(drive), r.out.Next(level)
		fading, wet := r.fading.Next(p[4]/100), r.wet.Next(p[5]/100)
		r.levels[i], r.fades[i], r.wets[i] = 0.75*out, fading, wet
		r.ways[i] = 60 + 25*signal.Sine(r.near.Next(0.23)) + 20*signal.Sine(r.far.Next(0.61))
		for j, x := range sides {
			s := &r.sides[j]
			_, _, y := s.lows[0].Process(x[i])
			_, _, y = s.lows[1].Process(y)
			_, band, _ := s.middle.Process(y)
			s.narrowed[i] = in * (y + honk*band)
		}
	}
	for j, x := range sides {
		s := &r.sides[j]
		narrowed, doubled := s.narrowed[:len(x)], s.doubled[:2*len(x)]
		s.over.Up(doubled, narrowed)
		for i, v := range doubled {
			doubled[i] = signal.Tanh(v+bias) - rest
		}
		s.over.Down(narrowed, doubled)
		s.dc.HighPass(narrowed)
		for i, y := range narrowed {
			y, _, _ = s.highs[0].Process(y)
			y, _, _ = s.highs[1].Process(y)
			s.way.Write(y)
			x[i] = blend(x[i], r.levels[i]*(y+r.fades[i]*s.way.Read(r.ways[i])), r.wets[i])
		}
	}
}
