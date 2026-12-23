package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	parameters := driveParameters(percentKnob("drive", "Drive", 0, 60), switchKnob("grunt", "Grunt", 1, "thin", "full", "fat"),
		switchKnob("attack", "Attack", 1, "soft", "open", "sharp"), percentKnob("bass", "Bass", 0, 50),
		percentKnob("middle", "Middle", 0, 60), percentKnob("treble", "Treble", 0, 50))
	parameters[len(parameters)-1].Default = 80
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
	grunt, attack, hollow, voice, edge, weight, dull, middle, treble section
	below, under, thin, bass                                         section
	between, round                                                   signal.OnePole
	gain, driven, clean                                              signal.Smooth
	lows                                                             [MaxFrames]float32
	first, last                                                      uneven
}

// grunts are the choices of how much of the lows is driven, by a shelf before the
// gates and from what frequency after them, how loud the clean lows are and how far
// the bass lifts them, and how loud the snarl is with each attack, whose shelves of the
// highs these are.
var (
	grunts = [3]struct {
		shelf, from, clean, lift float32
		trims                    [3]float32
	}{
		{-24, 500, -6, 1, [3]float32{-9.5, -21, -28.4}},
		{0, 120, 10.9, 0.45, [3]float32{-12.6, -22.1, -28.5}},
		{20, 80, 6, 0.45, [3]float32{-24, -24.6, -26.9}},
	}
	attacks = [3]float32{-24, 3, 18}
)

func newGrowl() Block { return &growl{between: pole(60, 4), round: pole(7000, 4)} }

func (g *growl) Process(samples, knobs []float32, _ *Context) {
	grunt, attack := grunts[choice(knobs[1], 3)], choice(knobs[2], 3)
	g.grunt.aim(signal.LowShelf, 200, 0.6, grunt.shelf)
	bass := 0.36 * min(knobs[3]-50, grunt.lift*(knobs[3]-50))
	g.weight.aim(signal.LowShelf, 150, 0.6, 4+0.4*grunt.shelf+bass)
	g.attack.aim(signal.HighShelf, 1500, 0.6, 0.3*attacks[attack])
	g.edge.aim(signal.HighShelf, 2500, 0.6, 0.8*attacks[attack])
	g.below.aim(signal.LowPass, 145, 0.7071, 0)
	g.under.aim(signal.LowPass, 145, 0.7071, 0)
	g.thin.aim(signal.HighPass, grunt.from, 0.7071, 0)
	g.hollow.aim(signal.Bell, 500, 0.7, -16)
	g.voice.aim(signal.Bell, 2300, 1.4, 16)
	g.dull.aim(signal.LowPass, 4000, 0.7071, 0)
	g.bass.aim(signal.LowShelf, 180, 0.7071, bass)
	g.middle.aim(signal.Bell, 800, 0.7, 0.24*(knobs[4]-50))
	g.treble.aim(signal.HighShelf, 3000, 0.7071, 0.26*(knobs[5]-50))
	g.part(samples, knobs)
	lows := g.lows[:len(samples)]
	copy(lows, samples)
	filtered(lows, &g.below, &g.under, &g.bass)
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
	filtered(samples, &g.middle, &g.treble)
	g.driven.Scale(samples, signal.Gain(grunt.trims[attack]+0.05*(60-knobs[0])-0.02*(knobs[4]-60)-0.03*(knobs[5]-50)))
	g.clean.Scale(lows, signal.Gain(grunt.clean))
	for i, low := range lows {
		samples[i] += 0.6 * signal.Bent(low/0.6)
	}
	g.join(samples, knobs, 0)
}
