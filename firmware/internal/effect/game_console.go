package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "game-console", Title: "Game Console", Group: "pitch",
		About: "Bleeps and trills of an old video game",
		New:   newGameConsole, Parameters: []Parameter{
			switchKnob("wave", "Wave", 1, "thin", "reedy", "hollow", "stairs"),
			switchKnob("trill", "Trill", 1, "off", "octave", "major", "minor seventh", "fifths"),
			Parameter{Name: "speed", Title: "Trill speed", Unit: "Hz", Min: 4, Max: 60, Default: 24, Log: true}.with("trill", 1, 2, 3, 4),
			switchKnob("octave", "Octave", 1, "down", "as played", "up"),
			timeKnob("decay", "Decay", 40, 4000, 500),
			percentKnob("slide", "Slide", 0, 0),
			percentKnob("hit", "Noise hit", 0, 35),
			percentKnob("dry", "Dry", 0, 0),
		}})
}

// trills are the semitones that a voice runs through, over and over, to feign the
// chord that it cannot play.
var trills = [...][]float32{{0}, {0, 12}, {0, 4, 7, 12}, {0, 10, 15, 19}, {0, 7, 12, 19}}

// gameConsole is the sound chip of an early console: a pulse, or a triangle in 16
// stairs, whose pitch knows only semitones and whose volume only 16 steps, and a
// noise from a shift register for the drums.
type gameConsole struct {
	melody  melody
	heard   steadyNote
	strokes strokes
	onsets  int
	level   signal.Envelope
	open    bool
	struck  bool    // a string was just picked
	fall    float32 // of the volume, from 1
	most    float32 // how loud the note was struck
	note    float32 // in semitones from A at 440 Hz, sliding
	step    signal.Oscillator
	index   int
	phase   float32
	wave    retune
	volume  float32
	gain    float32
	shift   uint16
	noise   float32
	beat    float32
	hit     float32
	soft    signal.OnePole
	dry     signal.Smooth
}

func newGameConsole() Block {
	console := &gameConsole{melody: newMelody(), heard: newSteadyNote(), strokes: newStrokes(), shift: 1}
	console.level.Times(0.002, 0.1)
	console.soft.Tune(9000)
	return console
}

// chipWave is a pulse that is high for an eighth, a quarter or half of a period, or a
// triangle in stairs.
func chipWave(kind int, phase, step float32) float32 {
	if kind == 3 {
		y := float32(int(16*(0.5+0.5*signal.Triangle(phase))+0.5)) / 16
		return 2.4 * (y - 0.5)
	}
	end := phase + 1 - [3]float32{0.125, 0.25, 0.5}[kind]
	if end >= 1 {
		end--
	}
	return [3]float32{1.3, 1, 0.8}[kind] * (saw(end, step) - saw(phase, step))
}

func (g *gameConsole) Process(samples, knobs []float32, _ *Context) {
	trill, octave := trills[choice(knobs[1], len(trills))], float32(choice(knobs[3], 3)-1)
	fall := 1000 / (knobs[4] * Rate)
	rest := 0.12 * signal.Exp2(0.44*signal.Log2(knobs[4]/40)) // what never falls
	ring := 0.0004 * signal.Exp2(-knobs[6]/100)               // of the noise, longer when it is louder
	slide := 1 / (1 + raised(knobs[5]/100)*0.25*Rate)
	for i, in := range samples {
		g.strokes.next(in)
		if g.onsets != g.strokes.onsets {
			g.onsets, g.struck = g.strokes.onsets, true
			g.hit = min(4*g.level.Level+0.05, 0.4)
		}
		g.melody.next(in, g.strokes.onsets)
		level := g.level.Next(in)
		g.heard.next(in, &g.melody)
		if g.struck && !g.melody.fresh && level > 0.0015 {
			g.struck, g.open, g.fall, g.most, g.index, g.step.Phase = false, true, 1, 0, 0, 0
		} else if level < 0.0015 {
			g.open = false
		}
		wave, turned, _ := g.wave.next(choice(knobs[0], 4))
		if before := g.step.Phase; g.step.Next(knobs[2]) < before {
			g.index++
		}
		if g.open {
			note := float32(math.Round(float64(12*signal.Log2(g.heard.note/440)))) + trill[g.index%len(trill)]
			g.note += slide * (note - g.note)
			g.most = max(g.most, level)
			g.fall -= fall * g.fall
			// the volume of the string, too, but in steps
			volume := (rest + (1-rest)*g.fall) * raised(1-raised(1-min(level/g.most, 1)))
			g.volume = max(float32(int(15*volume+0.6)), 1) / 15 * signal.Exp2(0.75*signal.Log2(g.most/0.05))
		} else {
			g.volume = 0
		}
		g.gain += 0.02 * (g.volume - g.gain) // the steps do not click
		var output float32
		if g.gain > 1e-6 {
			step := 440 * signal.Exp2(g.note/12+octave) / Rate
			if g.phase += step; g.phase >= 1 {
				g.phase--
			}
			output = 0.049 * g.gain * turned * chipWave(wave, g.phase, step)
		}
		if g.hit > 1e-4 {
			// the pitch of the noise falls as it dies
			if g.beat += 0.06 + 0.5*g.hit; g.beat >= 1 {
				g.beat--
				g.shift = g.shift>>1 | (g.shift^g.shift>>1)&1<<14
				g.noise = 1 - 2*float32(g.shift&1)
			}
			g.hit -= ring * g.hit
			output += 0.009 * knobs[6] * g.hit * g.noise
		}
		output, _ = g.soft.Process(output)
		samples[i] = g.dry.Next(knobs[7]/100)*in + output
	}
}
