package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "compressor", Title: "Studio Compressor", Group: "dynamics",
		About: "Lets the pick knock and holds the note down behind it",
		New:   func() Block { return linked(&compressor{}) },
		Parameters: []Parameter{
			{Name: "threshold", Title: "Threshold", Unit: "dB", Min: -60, Max: -20, Default: -43},
			{Name: "ratio", Title: "Ratio", Min: 1, Max: 10, Default: 10, Log: true},
			percentKnob("knee", "Knee", 0, 0),
			{Name: "attack", Title: "Attack", Unit: "ms", Min: 0.1, Max: 30, Default: 30, Log: true},
			Parameter{Name: "release", Title: "Release", Unit: "ms", Min: 100, Max: 1200, Default: 100, Log: true}.with("automatic", 0),
			{Name: "low-cut", Title: "Detector low cut", Unit: "Hz", Min: 60, Max: 4000, Default: 60, Log: true, OffLeast: true},
			{Name: "makeup", Title: "Makeup", Unit: "dB", Min: 0, Max: 24, Default: 12},
			percentKnob("mix", "Mix", 0, 100),
			switchKnob("automatic", "Automatic release", 0, "Off", "On"),
		}})
}

// compressor is the one on the bus of a mixing console: it hears the louder side behind
// its own gain, and a capacitor holds the cut. Its numbers are fitted to control voltages
// from "Evaluating Dynamic Range Compressor Models Using Control-Voltage Measurements"
// by Thompson and others (2026, CC BY 4.0). The original has switches where these knobs go
// on between the marks; knee, low cut and mix are ours.
type compressor struct {
	low          [2]signal.StateVariable
	frequency    glide
	sensitivity  ease
	makeup, wet  ease
	detector     *signal.Detector
	set          [5]float32
	key, control [MaxFrames]float32
}

// marks are the choices of a switch, and what stands behind each of them.
type marks struct{ choices, values []float32 }

var (
	busDrive     = marks{[]float32{2, 4, 10}, []float32{4.79, 16.64, 70.2}} // dB of cut that is asked for at twice the threshold
	busThreshold = marks{[]float32{2, 4, 10}, []float32{0.461, 1, 1.576}}   // against that of 4:1
	busAttack    = marks{[]float32{0.1, 0.3, 1, 3, 10, 30}, []float32{0.000807, 0.001854, 0.00492, 0.0154, 0.0461, 0.1508}}
	busRelease   = marks{[]float32{100, 300, 600, 1200}, []float32{0.0957, 0.1402, 0.2711, 0.5051}}
)

// at goes on evenly by the logarithm from choice to choice, and past the last.
func (m marks) at(knob float32) float32 {
	i := 0
	for i < len(m.choices)-2 && knob > m.choices[i+1] {
		i++
	}
	part := signal.Log2(knob/m.choices[i]) / signal.Log2(m.choices[i+1]/m.choices[i])
	return m.values[i] * signal.Exp2(part*signal.Log2(m.values[i+1]/m.values[i]))
}

func (c *compressor) turn(ratio, knee, attack, release, automatic float32) {
	drive, width := busDrive.at(max(ratio, 2)), 6*sqrt(knee) // up to 60 dB, half of it in the first quarter
	bent := float64(min(max(2-signal.Log2(ratio), 0), 1))    // diodes load the lowest ratio
	dynamics := signal.Dynamics{
		Threshold: decibels(busThreshold.at(max(ratio, 2))),
		Law: func(level float32) float32 {
			cut := drive * (signal.Gain(overshoot(level, 1, width)) - 1)
			if cut > 0 && bent > 0 {
				cut = min(cut, 600)
				cut -= float32(bent * 0.998 * math.Log1p(math.Exp(float64(cut-13.03)/1.345)))
			}
			return cut * min(ratio-1, 1)
		},
		Most: 134, Attack: busAttack.at(attack), Release: busRelease.at(release), Back: true,
	}
	if automatic > 0 {
		dynamics.Release, dynamics.Slow, dynamics.Share = 0.0495, 4.31, 0.0711
	}
	if c.detector == nil {
		c.detector = signal.NewDetector(Rate, dynamics)
	} else {
		c.detector.Set(dynamics)
	}
}

func (c *compressor) gains(gains, left, right, knobs []float32) {
	if set := [5]float32{knobs[1], knobs[2], knobs[3], knobs[4], knobs[8]}; set != c.set {
		c.set = set
		c.turn(set[0], set[1], set[2], set[3], set[4])
	}
	key, control := c.key[:len(gains)], c.control[:len(gains)]
	sensitivity, makeup := signal.Gain(-knobs[0]), signal.Gain(knobs[6])
	c.cut(key, left, right, knobs[5])
	for i := range key {
		key[i] *= c.sensitivity.next(sensitivity)
	}
	c.detector.Process(control, key)
	for i := range gains {
		gains[i] = 1 + c.wet.next(knobs[7]/100)*(fromDecibels(control[i])*c.makeup.next(makeup)-1)
	}
}

// voice ends at 15 V, which is assumed from the supply of the console's amplifiers: 18 dB of gain stand before it.
func (c *compressor) voice(_ int, samples, gains, _ []float32) {
	const rail = 1.5
	for i := range samples {
		samples[i] = min(max(samples[i]*gains[i], -rail), rail)
	}
}

// cut gives the louder side, less its lows if those should not press the rest.
func (c *compressor) cut(key, left, right []float32, frequency float32) {
	tune := c.frequency.aim(frequency)
	if frequency <= 60 && c.frequency.now == c.frequency.to {
		for i := range key {
			key[i] = louder(left[i], right[i])
		}
		return
	}
	for i := range key {
		if c.frequency.next() || tune {
			tune = false
			c.low[0].Tune(c.frequency.frequency(), math.Sqrt2/2)
			c.low[1].Tune(c.frequency.frequency(), math.Sqrt2/2)
		}
		_, _, a := c.low[0].Process(left[i])
		_, _, b := c.low[1].Process(right[i])
		key[i] = louder(a, b)
	}
}
