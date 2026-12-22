package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "polyphonic-octave", Title: "Octave Organ", Group: "pitch",
		About: "Octaves of whole chords, like an organ",
		New:   newPolyphonicOctave, Parameters: []Parameter{
			percentKnob("dry", "Dry", 0, 40),
			percentKnob("sub-octave", "One down", 0, 70),
			percentKnob("up", "One up", 0, 80),
			percentKnob("up2", "Two up", 0, 50),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 5, Max: 2000, Default: 15, Log: true},
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 200, Max: 5000, Default: 5000, Log: true},
		}})
}

// polyphonicOctave plays chords an octave down, one up and two up, like the stops of
// an organ. It takes the sound apart into narrow bands, each a wave of its own
// level and phase, and plays each band at half or twice its phase:
// E. Thuillier, "Real-Time Polyphonic Octave Doubling for the Guitar" (2016),
// which the open source TerrariumPoly (MIT) follows too. There are no grains,
// so nothing repeats and nothing warbles, and each band swells by itself. The
// bands run at a quarter of the rate. Two octaves up is the first one shifted
// once more, which is cleaner than four times the phase.
type polyphonicOctave struct {
	bands               signal.Octaves
	down                signal.Quad
	up                  [2]signal.Quad
	four                [4]float32
	frame               int
	tone                [2]signal.StateVariable
	frequency           float32 // log2, smoothed
	dry                 signal.Smooth
	subOctave, one, two signal.Smooth
	out                 [2][4]float32 // the first two voices together, and one up alone
	tape                pitchTape
	head                pitchHead
}

const octaveRate = Rate / 4

func newPolyphonicOctave() Block {
	polyphonicOctave := &polyphonicOctave{frequency: octaves(5000), tape: newPitchTape()}
	polyphonicOctave.tape.tune(2)
	turn, frequency := 0.0, 36.0
	for i := 0; frequency < octaveRate/4.8; i++ {
		width := 14 + 0.022*frequency
		r := math.Exp(-2 * math.Pi * width / octaveRate)
		w := 2 * math.Pi * frequency / octaveRate
		g := (1 - r) * (1 - r)
		polyphonicOctave.bands.Add(i, [2]float32{float32(r * math.Cos(w)), float32(r * math.Sin(w))},
			[2]float32{float32(g * math.Cos(turn)), float32(g * math.Sin(turn))})
		next := frequency + width
		// turned so that neighbours agree on the phase of a wave between them
		turn -= 2 * (next - frequency) / width
		frequency = next
	}
	return polyphonicOctave
}

func (o *polyphonicOctave) Process(samples, knobs []float32, _ *Context) {
	rise := min(1000/(knobs[4]*octaveRate), 1)
	o.frequency += settle(0.0016, len(samples)) * (octaves(knobs[5]) - o.frequency)
	o.tone[0].Tune(hertz(o.frequency), 0.541)
	o.tone[1].Tune(hertz(o.frequency), 1.307)
	for i, in := range samples {
		o.four[o.frame] = in
		output, up := o.out[0][o.frame], o.out[1][o.frame]
		if o.frame++; o.frame == 4 {
			o.frame = 0
			var in [1]float32
			o.down.Down(in[:], o.four[:])
			sub, one := o.bands.Next(in[0], rise)
			o.up[0].Up(o.out[0][:], []float32{o.subOctave.Value*sub + o.one.Value*one})
			o.up[1].Up(o.out[1][:], []float32{one})
		}
		o.subOctave.Next(knobs[1] / 40)
		o.one.Next(knobs[2] / 33)
		o.tape.write(up)
		output += o.two.Next(knobs[3]/30) * o.head.next(&o.tape, 2)
		output, _, _ = o.tone[0].Process(output)
		output, _, _ = o.tone[1].Process(output)
		samples[i] = o.dry.Next(knobs[0]/50)*in + output
	}
}
