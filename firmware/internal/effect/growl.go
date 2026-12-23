package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := driveParameters(percentKnob("drive", "Drive", 0, 60), switchKnob("grunt", "Grunt", 1, "thin", "full", "fat"),
		switchKnob("attack", "Attack", 1, "soft", "open", "sharp"), percentKnob("bass", "Bass", 0, 50),
		percentKnob("middle", "Middle", 0, 60), percentKnob("treble", "Treble", 0, 50))
	parameters[len(parameters)-1].Default = 20
	parameters[len(parameters)-2].Default = 60
	register(&Kind{Name: "growl", Title: "Growl Drive", Group: "drive",
		About: "Snarling middles for a bass, over its own clean low end",
		New:   newGrowl, Parameters: parameters})
}

// growl is a chain of logic gates misused as amplifiers, which bend softly to
// one side and harder to the other, and snarl high over a hollow. The lows go round
// them, clean and tight. Grunt is how much of the lows gets to them,
// and attack how much of the highs.
type growl struct {
	drive
	grunt, attack, hollow, voice, edge, weight, dull, bass, middle, treble section
	below, under, thin                                                     section
	between, round                                                         signal.OnePole
	gain, clean                                                            signal.Smooth
	lows                                                                   [MaxFrames]float32
	first, last                                                            uneven
}

// grunts are the choices of how much of the lows is driven, by a shelf before the
// gates and from what frequency after them, and how loud the clean lows are, and
// attacks those of the highs. The trims make each as loud as the others.
var (
	grunts  = [3]struct{ shelf, from, clean, trim float32 }{{-24, 500, -2.4, -0.8}, {0, 120, 33, -2.5}, {20, 80, 29.6, -4}}
	attacks = [3]struct{ shelf, trim float32 }{{-24, 4.5}, {3, 0}, {18, -5}}
)

func newGrowl() Block { return &growl{between: pole(60, 4), round: pole(7000, 4)} }

func (g *growl) Process(samples, knobs []float32, _ *Context) {
	grunt, attack := grunts[choice(knobs[1], 3)], attacks[choice(knobs[2], 3)]
	g.grunt.aim(signal.LowShelf, 200, 0.6, grunt.shelf)
	g.weight.aim(signal.LowShelf, 150, 0.6, 4+0.4*grunt.shelf)
	g.attack.aim(signal.HighShelf, 1500, 0.6, 0.3*attack.shelf)
	g.edge.aim(signal.HighShelf, 2500, 0.6, 0.8*attack.shelf)
	g.below.aim(signal.LowPass, 145, 0.7071, 0)
	g.under.aim(signal.LowPass, 145, 0.7071, 0)
	g.thin.aim(signal.HighPass, grunt.from, 0.7071, 0)
	g.hollow.aim(signal.Bell, 500, 0.7, -16)
	g.voice.aim(signal.Bell, 2300, 1.4, 16)
	g.dull.aim(signal.LowPass, 4000, 0.7071, 0)
	g.bass.aim(signal.LowShelf, 180, 0.7071, 0.36*(knobs[3]-50))
	g.middle.aim(signal.Bell, 800, 0.7, 0.24*(knobs[4]-50))
	g.treble.aim(signal.HighShelf, 3000, 0.7071, 0.26*(knobs[5]-50))
	g.part(samples, knobs)
	lows := g.lows[:len(samples)]
	copy(lows, samples)
	filtered(lows, &g.below, &g.under)
	filtered(samples, &g.grunt, &g.attack)
	g.gain.Scale(samples, turned(knobs[0], 2, 60))
	values := g.up(samples)
	g.first.process(values, 0.4)
	g.between.HighPass(values)
	g.round.LowPass(values)
	for i := range values {
		values[i] *= 4
	}
	g.last.process(values, -0.2)
	g.down(samples, values)
	filtered(samples, &g.thin, &g.hollow, &g.voice, &g.edge, &g.weight, &g.dull)
	g.clean.Scale(lows, signal.Gain(grunt.clean))
	for i, low := range lows {
		samples[i] += low
	}
	g.join(samples, knobs, grunt.trim+attack.trim-19.6+0.05*(60-knobs[0]))
	filtered(samples, &g.bass, &g.middle, &g.treble)
}
