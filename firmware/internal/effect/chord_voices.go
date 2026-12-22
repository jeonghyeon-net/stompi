package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// chordVoices hears the notes of a chord and gives each a voice of its own, which a
// kind may let sing as it likes. The sound goes through narrow bands, each a wave of
// its own level and phase, as in E. Thuillier, "Real-Time Polyphonic Octave
// Doubling for the Guitar" (2016). A band that is louder than its neighbors has a
// note, less so where notes an octave or a fifth and so on below explain it. Its
// voice turns at the pitch of that note, bends and all, but at a level that has
// nothing of the string left in it. It runs at half the rate.
type chordVoices struct {
	down       signal.Twice
	up         [2]signal.Twice
	pair       [2]float32
	waiting    float32 // for the bands
	out        [2][2]float32
	frame      int
	bands      [chordBands]chordBand
	voices     [chordBands]chordVoice
	playing    [chordBands]int
	count      int
	tick       int
	loud       float32 // all voices together
	lift, step float32 // that evens them out
}

// chordBand is a complex resonator, twice over.
type chordBand struct {
	pole, gain, first, second [2]float32
}

type chordVoice struct {
	frequency   float32
	below       [4]int // the bands of notes that it may be a harmonic of
	level       float32
	heard       bool
	real, sine  float32    // where in its period it is, on a circle
	turn        [2]float32 // how far it goes in a frame
	half        [2]float32 // the same an octave lower
	gain, slope float32
	part        float32 // see buzz
	age         int     // frames since its note began
}

const (
	chordBands = 59
	chordRate  = Rate / 2
	bandRate   = Rate / 4
	chordTick  = 32
	chordLeast = 0.0008 // the level of a note that is just heard
)

func newChordVoices() chordVoices {
	var chord chordVoices
	turn, frequency := 0.0, 25.0
	for k := range chord.bands {
		width := 11 + 0.019*frequency
		r := math.Exp(-2 * math.Pi * width / bandRate)
		w := 2 * math.Pi * frequency / bandRate
		g := (1 - r) * (1 - r)
		chord.bands[k].pole = [2]float32{float32(r * math.Cos(w)), float32(r * math.Sin(w))}
		chord.bands[k].gain = [2]float32{float32(2 * g * math.Cos(turn)), float32(2 * g * math.Sin(turn))}
		voice := &chord.voices[k]
		voice.frequency, voice.real, voice.half[0] = float32(frequency), 1, 1
		for i := range voice.below {
			voice.below[i] = -1
			for j := range k {
				if best := voice.below[i]; best < 0 || math.Abs(float64(chord.voices[j].frequency)-frequency/float64(i+2)) <
					math.Abs(float64(chord.voices[best].frequency)-frequency/float64(i+2)) {
					voice.below[i] = j
				}
			}
			if at := voice.below[i]; at >= 0 && math.Abs(float64(chord.voices[at].frequency)*float64(i+2)/frequency-1) > 0.15 {
				voice.below[i] = -1 // lower than any band
			}
		}
		next := frequency + width
		// turned so that neighbors agree on the phase of a wave between them
		turn -= 2 * (next - frequency) / width
		frequency = next
	}
	return chord
}

// singer makes a sound of the voices, a frame at a time.
type singer interface {
	sing(chord *chordVoices) (left, right float32)
}

// chordTouch is how the voices follow the strings: the parts of the way that they
// rise and fall in a tick, and how much of what is loud and quiet is evened out.
type chordTouch struct{ rise, fall, even float32 }

func newChordTouch(attack, release, even float32) chordTouch {
	return chordTouch{settle(3000/(attack*chordRate), chordTick), settle(3000/(release*chordRate), chordTick), even}
}

// next takes a frame and gives two of what the voices sang a moment ago; the singer
// is asked at half the rate, and returns what both sides hear of them.
func (c *chordVoices) next(sample float32, touch *chordTouch, singer singer) (left, right float32) {
	c.pair[c.frame] = sample
	left, right = c.out[0][c.frame], c.out[1][c.frame]
	if c.frame++; c.frame == 2 {
		c.frame = 0
		var in, a, b [1]float32
		c.down.Down(in[:], c.pair[:])
		c.hear(in[0], touch)
		a[0], b[0] = singer.sing(c)
		c.up[0].Up(c.out[0][:], a[:])
		c.up[1].Up(c.out[1][:], b[:])
	}
	return left, right
}

// ring sends a frame through the bands, which only need half as many again.
func (c *chordVoices) ring(sample float32) {
	for k := range c.bands {
		band := &c.bands[k]
		a, b := band.pole[0], band.pole[1]
		first, second := band.first, band.second
		x, y := a*first[0]-b*first[1]+sample*band.gain[0], a*first[1]+b*first[0]+sample*band.gain[1]
		band.first = [2]float32{x, y}
		band.second = [2]float32{x + a*second[0] - b*second[1], y + a*second[1] + b*second[0]}
	}
}

func (c *chordVoices) hear(sample float32, touch *chordTouch) {
	c.tick++
	fresh := c.tick&1 == 0
	if c.waiting += 0.5 * sample; fresh {
		c.ring(c.waiting)
		c.waiting = 0
	}
	if c.tick == chordTick {
		c.tick = 0
		c.listen(touch)
	}
	c.lift += c.step
	for _, k := range c.playing[:c.count] {
		voice, band := &c.voices[k], &c.bands[k]
		// on by a frame, and a little towards the phase of the band
		real, sine := voice.real*voice.turn[0]-voice.sine*voice.turn[1], voice.real*voice.turn[1]+voice.sine*voice.turn[0]
		if voice.heard && fresh {
			x, y := band.second[0], band.second[1]
			size := 1 / float32(math.Sqrt(float64(x*x+y*y+1e-18)))
			x, y = x*size, y*size
			// how far it is off, as the sine of the angle
			off := y*real - x*sine
			if x*real+y*sine < 0 {
				off = float32(math.Copysign(1, float64(off)))
			}
			// quickly at first, and then too slowly for the strings beside it
			pace := 0.012 + 0.2/(1+float32(voice.age)*float32(voice.age)*(1.0/200/200))
			real, sine = real-pace*off*sine, sine+pace*off*real
			pace *= 0.15 * pace
			voice.turn[0], voice.turn[1] = voice.turn[0]-pace*off*voice.turn[1], voice.turn[1]+pace*off*voice.turn[0]
			size = 1.5 - 0.5*(voice.turn[0]*voice.turn[0]+voice.turn[1]*voice.turn[1])
			voice.turn[0], voice.turn[1] = voice.turn[0]*size, voice.turn[1]*size
		}
		size := 1.5 - 0.5*(real*real+sine*sine)
		voice.real, voice.sine = real*size, sine*size
		// half the angle lies in the middle of the last half and what it leaves of the whole
		x, y := voice.half[0], voice.half[1]
		x, y = 0.5*(x+voice.real*x+voice.sine*y), 0.5*(y+voice.sine*x-voice.real*y)
		size = 1.5 - 0.5*(x*x+y*y)
		voice.half = [2]float32{x * size, y * size}
		voice.gain += voice.slope
		voice.age++
	}
}

// listen finds the notes, a tick at a time.
func (c *chordVoices) listen(touch *chordTouch) {
	var most float32
	for k := range c.bands {
		x, y := c.bands[k].second[0], c.bands[k].second[1]
		c.voices[k].level = float32(math.Sqrt(float64(x*x + y*y)))
		most = max(most, c.voices[k].level)
	}
	before := c.loud
	c.count, c.loud = 0, 0
	for k := 1; k < chordBands-1; k++ {
		voice := &c.voices[k]
		level := voice.level
		heard := level > chordLeast && level > 0.05*most && level >= c.voices[k-1].level && level > c.voices[k+1].level
		var target float32
		if heard {
			var under float32
			for _, j := range voice.below {
				if j >= 0 {
					under = max(under, c.voices[j].level, c.voices[j+1].level)
					if j > 0 {
						under = max(under, c.voices[j-1].level)
					}
				}
			}
			target = level * level / (level + 1.4*under)
		}
		if heard && !voice.heard && voice.gain < 1e-4 { // a new note begins where its band is
			x, y := c.bands[k].second[0]/level, c.bands[k].second[1]/level
			sine, cosine := math.Sincos(2 * math.Pi * float64(voice.frequency) / chordRate)
			voice.real, voice.sine, voice.turn, voice.age = x, y, [2]float32{float32(cosine), float32(sine)}, 0
		}
		voice.heard = heard
		now := max(voice.gain, 0)
		pace := touch.fall
		if target > now {
			pace = touch.rise
		}
		now += pace * (target - now)
		if now < max(2e-5, 0.01*before) && !heard {
			now = 0
		}
		voice.slope = (now - voice.gain) / chordTick
		if now > 0 || voice.gain > 1e-7 {
			c.playing[c.count] = k
			c.count++
			c.loud += now
		} else {
			voice.gain, voice.slope = 0, 0
		}
	}
	// a guitar is played at some 0.05
	lift := signal.Exp2(-touch.even * signal.Log2((c.loud+0.004)/0.05))
	c.step = (lift - c.lift) / chordTick
}

// sing adds up the first overtones of a voice, each as loud as its number says.
func (v *chordVoice) sing(levels *[8]float32) float32 {
	real, sine := v.real, v.sine
	var x, y float32
	for i := min(len(levels), int(0.42*chordRate/v.frequency)) - 1; i >= 0; i-- {
		x, y = levels[i]+x*real-y*sine, x*sine+y*real
	}
	return x*sine + y*real
}

// buzz is a wave with every overtone, each quieter than the last by a part, as the
// sum of a geometric series: a throat, a reed or a saw behind a soft filter. The
// first is as loud as a sine.
func buzz(real, sine, part float32) float32 { return sine / (1 - part*(2*real-part)) }

// buzzing returns the part for overtones that fall by 20 dB up to a frequency.
func buzzing(own, bright float32) float32 { return signal.Exp2(-3.3219 * own / bright) }
