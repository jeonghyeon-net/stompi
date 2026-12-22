package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	names := make([]string, len(pickups))
	for i := range pickups {
		names[i] = pickups[i].name
	}
	register(&Kind{Name: "pickup", Title: "Pickup Changer", Group: "equalizer",
		About: "Turns single coils into humbuckers, or back",
		New:   func() Block { return &pickup{} },
		Parameters: []Parameter{
			switchKnob("from", "Your pickup", 0, "single coil", "humbucker"),
			switchKnob("to", "Becomes", 5, names...),
			percentKnob("tone", "Tone", 0, 100),
			{Name: "cable", Title: "Cable", Unit: "m", Min: 1, Max: 20, Default: 5, Log: true},
			{Name: "level", Title: "Level", Unit: "dB", Min: -12, Max: 12},
		}})
}

// coil is what a pickup hears of a string. Its coil makes a resonance with
// the cable, which the knobs of the guitar damp: henries, and megohms across it.
// Where it sits, and the two rows of poles of a humbucker, lift and take away what
// has its waves there: a shelf of the lows, a bell with its frequency, and a
// shelf of the highs, in dB. See M. Zollner, "Physics of the Electric Guitar" (2014).
type coil struct {
	name                    string
	henries, megohms        float32
	low, middle, bell, high float32
	level                   float32 // as loud as the others
}

var (
	pickups = [...]coil{
		{"bridge single coil", 2.8, 0.11, -6, 1600, 2, 1, 2.6},
		{"two in between", 1.8, 0.11, -3, 750, -10, 1, 3.7},
		{"neck single coil", 2.4, 0.11, 3, 1300, -4, 0, -1.5},
		{"fat single coil", 6, 0.18, -1, 1200, 5, 0, -0.2},
		{"bridge humbucker", 5.5, 0.2, 0, 700, 5, -5, -1.8},
		{"neck humbucker", 4.5, 0.2, 6, 1200, -5, -5, -3.6},
		{"out of phase", 1.3, 0.11, -15, 1800, 3, 0, 5},
		{"active", 1.2, 0.05, -1, 3000, 3, 0, 0.8},
	}
	ownPickups = [...]coil{{henries: 2.5, megohms: 0.11}, {henries: 4.5, megohms: 0.2, high: -3, level: 0.2}}
)

// pickup takes the resonance of one pickup away and puts that of another there.
type pickup struct {
	parts             eased // of both circuits
	set               [12]float32
	resonance         signal.Section
	low, middle, high section
	level             signal.Smooth
}

func (p *pickup) Process(samples, knobs []float32, _ *Context) {
	from, to := &ownPickups[choice(knobs[0], len(ownPickups))], &pickups[choice(knobs[1], len(pickups))]
	parts := p.parts.span([]float32{from.henries, from.megohms, to.henries, to.megohms, knobs[2] / 100, signal.Log2(knobs[3])})
	if *parts != p.set {
		curve := signal.Ratio(circuit(parts[0], parts[1], 1, 5), circuit(parts[2], parts[3], parts[4], signal.Exp2(parts[5])))
		if p.set == [12]float32{} {
			p.resonance.Set(curve)
		}
		p.resonance.Move(curve, len(samples))
		p.set = *parts
	}
	signal.Filter(samples, &p.resonance)
	p.low.aim(signal.LowShelf, 350, 0.6, to.low)
	p.middle.aim(signal.Bell, to.middle, 0.7, to.bell)
	p.high.aim(signal.HighShelf, 2500, 0.6, to.high-from.high)
	filtered(samples, &p.low, &p.middle, &p.high)
	p.level.Scale(samples, signal.Gain(knobs[4]+to.level+from.level-4*(1-parts[4])*(1-parts[4])))
}

// circuit is what a coil under its load divides its sound by, a polynomial: with
// the capacity of its own and of the cable, in millionths of a farad, and the tone knob
// from 0 to 1.
func circuit(henries, megohms, tone, cable float32) [3]float32 {
	const wire, dark = 0.008, 0.022 // megohms of the wire, and the capacitor of the tone
	own := 0.00012 + 0.0001*cable
	capacity, across, knob := own, 1/megohms, 0.5*tone*tone
	for range 3 { // what the tone knob and its capacitor are at the resonance
		turn := 1e6 / (henries * capacity) // squared
		part := 1 / (1 + turn*knob*knob*dark*dark)
		capacity, across = own+dark*part, 1/megohms+turn*dark*dark*knob*part
	}
	return [3]float32{1 + wire*across, 1e-6*henries*across + wire*capacity, 1e-6 * henries * capacity}
}
