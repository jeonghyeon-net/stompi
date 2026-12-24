package effect

import (
	"math"

	board "github.com/jeonghyeon-net/stompi/firmware/internal/circuit"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "optical-compressor", Title: "Optical Compressor", Group: "dynamics",
		About: "Holds every note as a hand on the volume would, slowly and unheard, warmed by tubes",
		New:   func() Block { return linked(newOpticalCompressor()) },
		Parameters: []Parameter{
			percentKnob("reduction", "Peak reduction", 0, 70),
			switchKnob("mode", "Mode", 0, "compress", "limit"),
			percentKnob("emphasis", "Emphasis", 0, 0),
			percentKnob("warmth", "Warmth", 0, 80),
			{Name: "gain", Title: "Gain", Unit: "dB", Min: 0, Max: 30, Default: 14},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// opticalCompressor is a tube leveller of the sixties. A panel that glows with the sound
// behind the gain lights a photocell, which draws that sound to ground behind a resistor of
// 68 k. The cell, and what the reduction knob does to the panel, are fitted to recordings of a
// reissue, by S. Hawley for SignalTrain (CC BY 4.0). Ours are the warmth, which is the tubes
// behind it as they were at 0, the makeup that goes with the reduction, and the mix.
type opticalCompressor struct {
	cell                                      *board.Cell
	lows                                      [2]signal.OnePole // before the reduction knob
	highs                                     [2]signal.OnePole // of the tube that feeds the panel
	conducts                                  float32           // the cell and the gain knob beside it, against 68 k
	drive, joint, flat, warmth, makeup, blend ease
	late                                      float32 // the makeup, which waits for the cell
	player                                    player
	drives, rests, blends                     [MaxFrames]float32
}

const gainKnob = 0.68 // conducts that much against 68 k

func newOpticalCompressor() *opticalCompressor {
	o := &opticalCompressor{player: player{wait: Rate / 4, deep: 16}, conducts: gainKnob, cell: board.NewCell(Rate, board.Photocell{
		Law:    func(light float32) float32 { return float32(62250 * math.Exp(-1/math.Sqrt(float64(light)))) },
		Middle: 1, Rise: 0.0458, Fall: 0.02117, Bend: 0.5784, Share: 0.1935, SlowRise: 0.0792, SlowFall: 0.2864,
	})}
	for i := range o.lows {
		o.lows[i].Tune(1800)
		o.highs[i].Tune(4450)
	}
	return o
}

func (o *opticalCompressor) gains(gains, left, right, knobs []float32) {
	reduction := knobs[0] / 100
	joint, drive := float32(0), max(0.85*signal.Exp2(7.6*(reduction-0.65)), 0.78*reduction)
	// a resistor of up to 1 M in the way of the lows, before a knob of 100 k. That the highs press
	// more for it, by as much as the lows press less, is ours: the original has the knob for that.
	flat := 1 / (1 + knobs[2]*knobs[2]/1000)
	drive /= sqrt(flat * sqrt(flat))
	makeup := knobs[4] - 11.8 - 4*reduction + (31.5-2.5*flat)*reduction*reduction
	if choice(knobs[1], 2) == 1 {
		// 2.7 k between the two, as in the original, where one hardly hears it, and three times
		// the light, which is ours
		joint, drive = 0.04, 3*drive
		makeup += min(38*reduction, 8.5) + 7*reduction*reduction*reduction
	}
	bend, makeup, late := 0.085*sqrt(knobs[3])+0.468e-6*knobs[3]*knobs[3]*knobs[3], signal.Gain(makeup), pace(60)
	if o.late == 0 {
		o.late = makeup
	}
	for i := range gains {
		o.late += late * (makeup - o.late)
		flat := o.flat.next(flat)
		a, b := sane(left[i]), sane(right[i])
		light := max(o.hear(0, a, flat), o.hear(1, b, flat))
		joint := o.joint.next(joint)
		through := 1 / (1 + (1+joint)*o.conducts)
		o.conducts = gainKnob + o.cell.Next(o.drive.next(drive)*light*(1+joint*o.conducts)*through)
		gains[i] = (1 + (1+joint)*gainKnob) / (1 + (1+joint)*o.conducts) * min(o.makeup.next(makeup), o.late)
		warm := o.warmth.next(bend)
		o.drives[i], o.rests[i] = 0.19*(1+11*warm), 0.136+0.46*warm
		o.blends[i] = o.blend.next(knobs[5]/100) * min(4*o.player.next(a, b), 1) // at once, or picks lose their front
	}
}

// hear gives how loud the panel hears a side.
func (o *opticalCompressor) hear(side int, sample, flat float32) float32 {
	low, high := o.lows[side].Process(sample)
	low, high = o.highs[side].Process(high + flat*low)
	return louder(low+1.4*high, 0)
}

func (o *opticalCompressor) voice(_ int, samples, gains, _ []float32) {
	for i, dry := range samples {
		dry = sane(dry)
		samples[i] = blend(dry, tubes(dry*gains[i], o.drives[i], o.rests[i]), o.blends[i])
	}
}

// tubes bends a sound as the measured 0.2, 0.5 and 0.9% at 0, 9 and 16 dBu. The further from
// the middle it rests, the more of the bend is an octave, and the less a rasp.
func tubes(sample, drive, rest float32) float32 {
	middle := signal.Tanh(rest)
	return (signal.Tanh(drive*sample+rest) - middle) / ((1 - middle*middle) * drive)
}
