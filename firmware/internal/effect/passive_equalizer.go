package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "passive-equalizer", Title: "Passive Tube Equalizer", Group: "equalizer",
		About: "Boost and cut the same lows at once, for weight without mud",
		New:   func() Block { return &passiveEqualizer{} },
		Parameters: []Parameter{
			frequencyKnob("low", "Low", 20, 300, 80),
			percentKnob("low-boost", "Low boost", 0, 0), percentKnob("low-cut", "Low cut", 0, 0),
			frequencyKnob("high", "High", 1000, 16000, 3500),
			percentKnob("high-boost", "High boost", 0, 0), percentKnob("width", "Width", 0, 60),
			percentKnob("high-cut", "High cut", 0, 0),
			percentKnob("warmth", "Warmth", 0, 15),
			{Name: "level", Title: "Level", Unit: "dB", Min: -12, Max: 12},
		}})
}

// passiveEqualizer is a studio equalizer of the fifties: only coils, capacitors
// and resistors, with a tube that makes up for what they lose. Its low cut
// reaches higher than its low boost, so both at once lift the lowest notes and
// clear what is just above them. The parts are those of a real one, as a wave
// digital model of it found them (Sound and Music Computing, 2024), in thousands
// of ohms and in seconds.
type passiveEqualizer struct {
	knobs        eased
	set          [12]float32
	lows, highs  signal.Section
	top          signal.OnePole
	lift         float32
	left, warmth slide
	level        slide
	over         signal.Twice
	doubled      [2 * MaxFrames]float32
	offset       signal.OffsetBlocker
}

func (e *passiveEqualizer) Process(samples, knobs []float32, _ *Context) {
	for len(samples) > 0 {
		count := min(len(samples), span)
		e.span(samples[:count], e.knobs.span(knobs))
		samples = samples[count:]
	}
}

func (e *passiveEqualizer) span(samples []float32, knobs *[12]float32) {
	if *knobs != e.set {
		lows, lift := lowNetwork(knobs[0], knobs[1]/100, knobs[2]/100)
		highs := highNetwork(knobs[3], knobs[4]/100, knobs[5]/100)
		if e.set == [12]float32{} {
			e.lows.Set(lows)
			e.highs.Set(highs)
		}
		e.lows.Move(lows, len(samples))
		e.highs.Move(highs, len(samples))
		e.set, e.lift = *knobs, lift
	}
	signal.Filter(samples, &e.lows, &e.highs)
	// what a capacitor lets past the end of the high cut, and from where
	cut := knobs[6] / 100
	e.top.Tune(1180 / (cut + 0.091))
	e.left.to((0.091+cut*(1-cut))/(0.091+cut), len(samples))
	for i, v := range samples {
		low, high := e.top.Process(v)
		samples[i] = low + e.left.next()*high
	}
	drive := 0.1 + knobs[7]*(0.06+0.002*knobs[7])
	e.warmth.to(drive, len(samples))
	// the sound stays about as loud
	boost := knobs[4] / 100
	loud := knobs[8] - (0.4+0.001*knobs[0])*e.lift - 3.5*boost*boost*boost
	e.level.to(signal.Gain(loud)*makeup(drive), len(samples))
	doubled := e.doubled[:2*len(samples)]
	e.over.Up(doubled, samples)
	for i := range samples {
		in := e.warmth.next()
		doubled[2*i], doubled[2*i+1] = glow(in*doubled[2*i]), glow(in*doubled[2*i+1])
	}
	e.over.Down(samples, doubled)
	for i, v := range samples {
		samples[i] = e.offset.Process(v) * e.level.next()
	}
}

// lowNetwork is the curve of the two capacitors for the lows, each beside its
// knob: that of the cut in the way of the sound, that of the boost under all of
// it. It also returns by how many dB the lowest notes are lifted.
func lowNetwork(frequency, boost, cut float32) (curve signal.Curve, lift float32) {
	under, before := 8.2*boost*boost+0.02, 110*cut*cut*cut+0.3 // knobs that turn evenly to the ear
	time := 0.0333 / frequency
	slow, fast := [2]float32{1, under * time}, [2]float32{1, before * time / 30}
	through := [2]float32{12 + before, 12 * fast[1]}
	above := product(slow, [2]float32{155, 155 * fast[1]})
	below := product(slow, [2]float32{155 + 13*before, 155 * fast[1]})
	for i, v := range through {
		above[i] += 15.5 * under * v
		below[i] += under * v
	}
	return signal.Ratio(above, below), decibels(above[0] / below[0])
}

// highNetwork is the curve of a coil and a capacitor that let the highs past the
// resistor in their way.
func highNetwork(frequency, boost, width float32) signal.Curve {
	const coil = 3.464 // the root of its inductance over the capacity
	turn := 1 / (2 * math.Pi * frequency)
	rest := 0.39 + 3.9*width
	above, below := rest+12*boost, rest+(11.15*(1-boost)+0.85)*boost
	return signal.Ratio([3]float32{1, above * turn / coil, turn * turn}, [3]float32{1, below * turn / coil, turn * turn})
}

// product multiplies two polynomials of the first degree.
func product(first, second [2]float32) [3]float32 {
	return [3]float32{first[0] * second[0], first[0]*second[1] + first[1]*second[0], first[1] * second[1]}
}
