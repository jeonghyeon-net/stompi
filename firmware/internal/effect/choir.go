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
			percentKnob("low", "Low voices", 0, 45),
			percentKnob("high", "High voices", 0, 30),
			timeKnob("attack", "Attack", 10, 3000, 160),
			timeKnob("release", "Release", 30, 8000, 700),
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
	low, high float32
	bright    float32
	mouth     [4]signal.StateVariable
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
	knobs eased
}

func newChoir() *choir {
	choir := &choir{chord: newChordVoices(), lines: signal.NewDelay(Rate / 15)}
	for i := range choir.singers {
		singer := &choir.singers[i]
		singer.sway.Phase, singer.slow.Phase = float32(i)/6, float32(i)*0.37
		side := float64(i) / 5 * math.Pi / 2
		singer.place = [2]float32{float32(math.Cos(side)), float32(math.Sin(side))}
	}
	for i := range choir.at {
		choir.at[i].Value = mouths[0][i]
	}
	return choir
}

// mouths are the resonances of vowels, those of talkBox and a fourth, in octaves
// above 1 Hz.
var mouths = func() (all [len(vowels)][4]float32) {
	for v, vowel := range vowels {
		for i, frequency := range vowel {
			all[v][i] = octaves(1.12 * frequency) // between men and women
		}
		all[v][3] = octaves(3500)
	}
	return all
}()

func (c *choir) sing(chord *chordVoices) (left, right float32) {
	var throats float32
	for _, k := range chord.playing[:chord.count] {
		voice := &chord.voices[k]
		if chord.tick == 0 || voice.age < 2 {
			voice.part = buzzing(0.5*voice.frequency, c.bright)
		}
		real, sine, part := voice.real, voice.sine, voice.part
		throats += voice.gain * (buzz(real, sine, part*part) + c.low*buzz(voice.half[0], voice.half[1], part) +
			c.high*buzz(real*real-sine*sine, 2*real*sine, part*part*part*part))
	}
	throats *= chord.lift
	var sum float32
	for i := range c.mouth {
		low, band, _ := c.mouth[i].Process(throats)
		sum += band * [4]float32{0.03, 0.09, 0.07, 0.07}[i]
		if i == 0 { // the chest sounds below the mouth
			sum += 0.17 * low
		}
	}
	return sum, 0
}

func (c *choir) ProcessStereo(left, right, knobs []float32, _ *Context) {
	touch := newChordTouch(knobs[3], knobs[4], 0.45)
	vowel := &mouths[choice(knobs[0], len(mouths))]
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := c.knobs.span(knobs)
		c.low, c.high = 1.5*smoothed[1]/100, 2.5*smoothed[2]/100
		c.bright = turned(smoothed[6], 700, 8000)
		for i := range c.mouth {
			c.at[i].Value += easing * (vowel[i] - c.at[i].Value)
			// at half the rate, twice the frequency
			c.mouth[i].Tune(2*signal.Exp2(c.at[i].Value), 8)
		}
		crowd := smoothed[5] / 100
		for i := range c.singers {
			singer := &c.singers[i]
			// each has a sway of its own, and is a little early or late
			singer.late[0] += 0.0006 * (c.dice.next() - singer.late[0])
			singer.late[1] += 0.003 * (singer.late[0] - singer.late[1])
			phase := singer.sway.Next((4.9 + 0.23*float32(i)) * float32(count))
			slow := singer.slow.Next((0.31 + 0.07*float32(i)) * float32(count))
			singer.at.to(2+crowd*Rate*(0.004*float32(i)+0.0007*(1+signal.Sine(phase))+0.002*(1+signal.Sine(slow))), count)
		}
		c.dry.to(smoothed[7]/100, count)
		output := right[:count]
		for i, a := range left[:count] {
			b := output[i]
			y, _ := c.chord.next(0.5*(a+b), &touch, c)
			c.lines.Write(y)
			dry := c.dry.next()
			a, b = dry*a, dry*b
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
