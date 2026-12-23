package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "choir", Title: "Choir", Group: "pitch",
		About: "A choir sings the chords you hold",
		New:   func() Block { return wide(newChoir()) },
		Parameters: []Parameter{
			switchKnob("vowel", "Vowel", 0, "A", "E", "I", "O", "U"),
			percentKnob("low", "Low voices", 0, 50),
			percentKnob("high", "High voices", 0, 30),
			timeKnob("attack", "Attack", 10, 3000, 180),
			timeKnob("release", "Release", 30, 16000, 900),
			percentKnob("crowd", "Crowd", 0, 55),
			percentKnob("bright", "Brightness", 0, 45),
			percentKnob("dry", "Dry", 0, 35),
		}})
}

// choir gives the notes of a chord to singers: the buzz of a throat for each, in
// one mouth whose resonances make the vowel, and then a crowd of six that are never
// quite together. Low and high voices sing an octave below and above.
type choir struct {
	chord     chordVoices
	strokes   strokes
	breath    breath
	low, high float32
	middle    float32
	bright    float32
	mouth     [4]signal.StateVariable
	chest     signal.StateVariable
	at        [4]signal.Smooth // log2 of the resonances
	lines     *signal.Delay
	singers   [6]struct {
		late  [2]float32
		slow  signal.Oscillator
		sway  signal.Oscillator
		at    slide
		place [2]float32
	}
	dice  dice
	dry   slide
	level slide // of the crowd
	knobs eased
}

func newChoir() *choir {
	choir := &choir{chord: newChordVoices(), strokes: newStrokes(), lines: signal.NewDelay(Rate / 15)}
	for i := range choir.singers {
		singer := &choir.singers[i]
		singer.sway.Phase, singer.slow.Phase = float32(i)/6, float32(i)*0.37
		side := float64(i) / 5 * math.Pi / 2
		singer.place = [2]float32{float32(math.Cos(side)), float32(math.Sin(side))}
	}
	choir.chest.Tune(2*220, 0.6)
	for i := range choir.at {
		choir.at[i].Value = mouths[0][i]
	}
	return choir
}

// mouths are the resonances of sung vowels, in octaves above 1 Hz, farther apart than
// those of any one singer.
var mouths = func() (all [5][4]float32) {
	for v, vowel := range [5][4]float32{{870, 1300, 2900, 3700}, {450, 2000, 2800, 3600}, {290, 2500, 3200, 3900}, {460, 780, 2700, 3300}, {320, 620, 2300, 3100}} {
		for i, frequency := range vowel {
			all[v][i] = octaves(frequency)
		}
	}
	return all
}()

// vowelLevels make all vowels as loud as each other.
var vowelLevels = [len(mouths)]float32{0.9, 0.81, 0.9, 0.82, 0.71}

func (c *choir) sing(chord *chordVoices) (left, right float32) {
	var throats float32
	for _, k := range chord.playing[:chord.count] {
		voice := &chord.voices[k]
		if chord.tick == 0 || voice.age < 2 {
			voice.part = buzzing(0.5*voice.frequency, c.bright)
		}
		part, wave := voice.part, voice.wave
		throats += voice.gain * (c.middle*wave.buzz(part*part) + c.low*voice.under.buzz(part) + c.high*wave.times(wave).buzz(part*part*part*part))
	}
	throats *= chord.lift
	var sum float32
	for i := range c.mouth {
		low, band, _ := c.mouth[i].Process(throats)
		sum += band * [4]float32{0.03, 0.09, 0.07, 0.07}[i]
		if i == 0 {
			sum += 0.17 * low
		}
	}
	// the chest sounds below the mouth, and from the middle, or a crowd would cancel it
	low, _, _ := c.chest.Process(throats)
	return sum, 0.68 * low
}

func (c *choir) ProcessStereo(left, right, knobs []float32, _ *Context) {
	touch := newChordTouch(knobs[3], knobs[4], 0.45)
	vowel := &mouths[choice(knobs[0], len(mouths))]
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := c.knobs.span(knobs)
		low := smoothed[1] / 100
		c.low, c.high = 12*low*low*low, 18*smoothed[2]*smoothed[2]/10000
		// more voices are not to be louder
		c.middle = 1 / float32(math.Sqrt(float64(0.35+0.5*c.low*c.low+0.18*c.high*c.high)))
		c.low, c.high = c.low*c.middle, c.high*c.middle
		crowd := smoothed[5] / 100
		// one throat is near, a crowd farther away and rounder
		c.bright = turned(smoothed[6], 700, 8000) * signal.Exp2(0.55-crowd)
		for i := range c.mouth {
			c.at[i].Value += easing * (vowel[i] - c.at[i].Value)
			// at half the rate, twice the frequency
			c.mouth[i].Tune(2*signal.Exp2(c.at[i].Value), 8)
		}
		for i := range c.singers {
			singer := &c.singers[i]
			// each has a sway of its own, and is a little early or late
			singer.late[0] += 0.0006 * (c.dice.next() - singer.late[0])
			singer.late[1] += 0.003 * (singer.late[0] - singer.late[1])
			phase := singer.sway.Next((4.9 + 0.23*float32(i)) * float32(count))
			slow := singer.slow.Next((0.31 + 0.07*float32(i)) * float32(count))
			late := (0.003+0.004*crowd)*float32(i) + 0.0007*(1+signal.Sine(phase)) + 0.002*(1+signal.Sine(slow)) + 0.15*singer.late[1]
			singer.at.to(2+crowd*Rate*max(late, 0), count)
		}
		// all in one place they are far louder
		alone := 1 - min(crowd*crowd/0.0036, 1)
		// and brighter ones are not to be louder
		even := signal.Exp2(1.08*(0.45-smoothed[6]/100) + 0.35*(crowd-0.55))
		c.level.to(0.81*vowelLevels[choice(knobs[0], len(mouths))]*even*(1-0.57*alone), count)
		c.dry.to(smoothed[7]/100, count)
		output := right[:count]
		for i, a := range left[:count] {
			b := output[i]
			in := 0.5 * (a + b)
			c.strokes.next(in)
			y, chest := c.chord.next(in, &touch, c)
			rise := c.breath.next(c.strokes.onsets, knobs[3])
			c.lines.Write(rise * c.level.next() * y)
			chest *= rise
			dry := c.dry.next()
			a, b = dry*a+chest, dry*b+chest
			for j := range c.singers {
				singer := &c.singers[j]
				y := c.lines.Read(singer.at.next())
				a += singer.place[0] * y
				b += singer.place[1] * y
			}
			left[i], output[i] = a, b
		}
		left, right = left[count:], right[count:]
	}
}
