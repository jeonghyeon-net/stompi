package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "radio", Title: "Radio", Group: "filter",
		About: "A small radio, a phone, a megaphone",
		New:   func() Block { return newRadio() },
		Parameters: []Parameter{
			frequencyKnob("low", "Low", 80, 1200, 450),
			frequencyKnob("high", "High", 1000, 9000, 2800),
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
	offset      signal.OnePole
	way         *signal.Delay
}

func newRadio() *radio {
	radio := &radio{honk: signal.Smooth{Value: 0.5}, in: signal.Smooth{Value: 10}, out: signal.Smooth{Value: makeup(10)}, fading: signal.Smooth{Value: 0.4}, wet: signal.Smooth{Value: 1}}
	for i := range radio.sides {
		radio.sides[i].offset.Tune(20)
		radio.sides[i].way = signal.NewDelay(Rate / 200)
	}
	return radio
}

func (r *radio) Process(samples, knobs []float32, context *Context) {
	r.play([][]float32{samples}, knobs)
}
func (r *radio) ProcessStereo(left, right, knobs []float32, context *Context) {
	r.play([][]float32{left, right}, knobs)
}

func (r *radio) tune() {
	for i := range r.sides {
		radioSide := &r.sides[i]
		// Butterworth, of fourth order each
		for j, q := range [2]float32{0.541, 1.307} {
			radioSide.lows[j].Tune(r.low.frequency(), q)
			radioSide.highs[j].Tune(r.high.frequency(), q)
		}
		radioSide.middle.Tune(signal.Exp2(0.4*r.low.now+0.6*r.high.now), 4)
	}
}

func (r *radio) play(sides [][]float32, knobs []float32) {
	first := r.low.aim(knobs[0])
	if r.high.aim(knobs[1]) || first {
		r.tune()
	}
	drive := signal.Gain(knobs[3])
	level := makeup(drive)
	const bias = 0.3
	rest := signal.Tanh(bias)
	for i := range sides[0] {
		moved := r.low.next()
		if r.high.next() || moved {
			r.tune()
		}
		honk, in, out := r.honk.Next(knobs[2]/100), r.in.Next(drive), r.out.Next(level)
		fading, wet := r.fading.Next(knobs[4]/100), r.wet.Next(knobs[5]/100)
		r.levels[i], r.fades[i], r.wets[i] = 0.75*out, fading, wet
		r.ways[i] = 60 + 25*signal.Sine(r.near.Next(0.23)) + 20*signal.Sine(r.far.Next(0.61))
		for j, samples := range sides {
			radioSide := &r.sides[j]
			_, _, y := radioSide.lows[0].Process(samples[i])
			_, _, y = radioSide.lows[1].Process(y)
			_, band, _ := radioSide.middle.Process(y)
			radioSide.narrowed[i] = in * (y + honk*band)
		}
	}
	for j, samples := range sides {
		radioSide := &r.sides[j]
		narrowed, doubled := radioSide.narrowed[:len(samples)], radioSide.doubled[:2*len(samples)]
		radioSide.over.Up(doubled, narrowed)
		for i, v := range doubled {
			doubled[i] = signal.Tanh(v+bias) - rest
		}
		radioSide.over.Down(narrowed, doubled)
		radioSide.offset.HighPass(narrowed)
		for i, y := range narrowed {
			y, _, _ = radioSide.highs[0].Process(y)
			y, _, _ = radioSide.highs[1].Process(y)
			radioSide.way.Write(y)
			samples[i] = blend(samples[i], r.levels[i]*(y+r.fades[i]*radioSide.way.Read(r.ways[i])), r.wets[i])
		}
	}
}
