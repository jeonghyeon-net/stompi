package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/dsp"
)

func init() {
	register(&Kind{Name: "polyoctave", Title: "Octave Organ", Group: "pitch",
		About: "Octaves of whole chords, like an organ",
		New:   newPolyoctave, Params: []Param{
			percentKnob("dry", "Dry", 0, 40),
			percentKnob("sub", "One down", 0, 70),
			percentKnob("up", "One up", 0, 80),
			percentKnob("up2", "Two up", 0, 50),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 5, Max: 2000, Default: 15, Log: true},
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 200, Max: 5000, Default: 5000, Log: true},
		}})
}

// polyoctave plays chords an octave down, one up and two up, like the stops of
// an organ. It takes the sound apart into narrow bands, each a wave of its own
// level and phase, and plays each band at half or twice its phase:
// E. Thuillier, "Real-Time Polyphonic Octave Doubling for the Guitar" (2016),
// which the open source TerrariumPoly (MIT) follows too. There are no grains, so nothing
// repeats and nothing warbles, and each band swells by itself. The bands run at
// a quarter of the rate. Two octaves up is the first one shifted once more, which
// is cleaner than four times the phase.
type polyoctave struct {
	bands         []octaveBand
	down          dsp.Quad
	up            [2]dsp.Quad
	four          [4]float32
	frame         int
	tone          [2]dsp.SVF
	hz            float32 // log2, smoothed
	dry           dsp.Smooth
	sub, one, two dsp.Smooth
	out           [2][4]float32 // the first two voices together, and one up alone
	tape          pitchTape
	head          pitchHead
}

const octaveRate = Rate / 4

type octaveBand struct {
	pr, pi, gr, gi float32 // pole and gain of a complex resonator, twice over
	ar, ai, br, bi float32 // its state: b is the band
	level, slow    float32 // its size now, and rising no faster than the attack
	side           float32 // 1 or -1: on which side of the circle its half phase is
}

func newPolyoctave() Block {
	o := &polyoctave{hz: octaves(5000), tape: newPitchTape()}
	o.tape.tune(2)
	turn := 0.0
	for hz := 36.0; hz < octaveRate/4.8; {
		width := 14 + 0.022*hz
		r := math.Exp(-2 * math.Pi * width / octaveRate)
		w := 2 * math.Pi * hz / octaveRate
		g := (1 - r) * (1 - r)
		o.bands = append(o.bands, octaveBand{side: 1,
			pr: float32(r * math.Cos(w)), pi: float32(r * math.Sin(w)),
			gr: float32(g * math.Cos(turn)), gi: float32(g * math.Sin(turn))})
		next := hz + width
		// turned so that neighbours agree on the phase of a wave between them
		turn -= 2 * (next - hz) / width
		hz = next
	}
	return o
}

// next takes a frame at a quarter of the rate and returns an octave down and
// one up.
func (o *polyoctave) next(x, rise float32) (sub, one float32) {
	for i := range o.bands {
		b := &o.bands[i]
		b.ar, b.ai = b.pr*b.ar-b.pi*b.ai+b.gr*x, b.pr*b.ai+b.pi*b.ar+b.gi*x
		was := b.bi
		b.br, b.bi = b.pr*b.br-b.pi*b.bi+b.ar, b.pr*b.bi+b.pi*b.br+b.ai
		b.level = float32(math.Sqrt(float64(b.br*b.br+b.bi*b.bi))) + 1e-15
		if b.slow += rise * (b.level - b.slow); b.slow > b.level {
			b.slow = b.level
		}
		cos := b.br / b.level
		one += b.slow * (2*cos*cos - 1)
		if cos < 0 && (was < 0) != (b.bi < 0) {
			// half its phase is past a quarter turn, where it is silent, so it
			// may change sides to agree with a louder neighbour
			b.side = -b.side
			if n := o.louder(i); n != nil && (n.side*n.bi < 0) != (b.side*b.bi < 0) {
				b.side = -b.side
			}
		}
		sub += b.slow * b.side * float32(math.Sqrt(float64(max(0.5+0.5*cos, 0))))
	}
	return sub, one
}

func (o *polyoctave) louder(i int) (n *octaveBand) {
	most := o.bands[i].level
	if i > 0 && o.bands[i-1].level > most {
		n, most = &o.bands[i-1], o.bands[i-1].level
	}
	if i+1 < len(o.bands) && o.bands[i+1].level > most {
		n = &o.bands[i+1]
	}
	return n
}

func (o *polyoctave) Process(x, p []float32, _ *Context) {
	rise := min(1000/(p[4]*octaveRate), 1)
	o.hz += settle(0.0016, len(x)) * (octaves(p[5]) - o.hz)
	o.tone[0].Tune(hertz(o.hz), 0.541)
	o.tone[1].Tune(hertz(o.hz), 1.307)
	for i, in := range x {
		o.four[o.frame] = in
		y, up := o.out[0][o.frame], o.out[1][o.frame]
		if o.frame++; o.frame == 4 {
			o.frame = 0
			var in [1]float32
			o.down.Down(in[:], o.four[:])
			sub, one := o.next(in[0], rise)
			o.up[0].Up(o.out[0][:], []float32{o.sub.Value*sub + o.one.Value*one})
			o.up[1].Up(o.out[1][:], []float32{one})
		}
		o.sub.Next(p[1] / 40)
		o.one.Next(p[2] / 33)
		o.tape.write(up)
		y += o.two.Next(p[3]/30) * o.head.next(&o.tape, 2)
		y, _, _ = o.tone[0].Process(y)
		y, _, _ = o.tone[1].Process(y)
		x[i] = o.dry.Next(p[0]/50)*in + y
	}
}
