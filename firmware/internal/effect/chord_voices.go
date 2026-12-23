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

// circle is a point that turns around the middle: a wave with its cosine and its sine.
type circle struct{ cosine, sine float32 }

// times returns the product of two waves, whose angles add up.
func (c circle) times(other circle) circle {
	return circle{c.cosine*other.cosine - c.sine*other.sine, c.cosine*other.sine + c.sine*other.cosine}
}

func (c circle) scaled(by float32) circle { return circle{c.cosine * by, c.sine * by} }

// round brings a point that is a little off back to a distance of 1.
func (c circle) round() circle { return c.scaled(1.5 - 0.5*(c.cosine*c.cosine+c.sine*c.sine)) }

func (c circle) size() float32 { return float32(math.Sqrt(float64(c.cosine*c.cosine + c.sine*c.sine))) }

// circled is the point at an angle.
func circled(angle float64) circle {
	sine, cosine := math.Sincos(angle)
	return circle{float32(cosine), float32(sine)}
}

// chordBand is a complex resonator, twice over.
type chordBand struct {
	pole, gain, first, second circle
}

type chordVoice struct {
	frequency   float32
	below       [4]int // the bands of notes that it may be a harmonic of
	level       float32
	heard       bool
	own         float32 // how much of it no lower note explains, from 0 to 1
	wave        circle  // where in its period it is
	turn        circle  // how far it goes in a frame
	half        circle  // the wave an octave lower
	under       circle  // that, turned over where it would silence a string that plays it
	side, over  float32 // 1 or -1 for that, eased, and where it goes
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
		chord.bands[k].pole, chord.bands[k].gain = circled(w).scaled(float32(r)), circled(turn).scaled(float32(2*g))
		voice := &chord.voices[k]
		voice.frequency, voice.wave, voice.half = float32(frequency), circled(0), circled(0)
		voice.side, voice.over = 1, 1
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

// breath is how far the voices have come in since the last stroke, which takes them away,
// the more the slower they come.
type breath struct {
	level, heard float32
	onsets       int
}

func (s *breath) next(onsets int, attack float32) float32 {
	if s.onsets != onsets {
		s.onsets = onsets
		s.level *= max(1-attack/250, 0.15)
	}
	s.level += min(3000/(attack*Rate), 1) * (1 - s.level)
	s.heard += 0.004 * (s.level - s.heard)
	return s.heard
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
		first, second := band.pole.times(band.first), band.pole.times(band.second)
		band.first = circle{first.cosine + sample*band.gain.cosine, first.sine + sample*band.gain.sine}
		band.second = circle{second.cosine + band.first.cosine, second.sine + band.first.sine}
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
		wave := voice.wave.times(voice.turn)
		if voice.heard && fresh {
			own := band.second.scaled(1 / (band.second.size() + 1e-9))
			// how far it is off, as the sine of the angle
			off := own.sine*wave.cosine - own.cosine*wave.sine
			if own.cosine*wave.cosine+own.sine*wave.sine < 0 {
				off = float32(math.Copysign(1, float64(off)))
			}
			// quickly at first, and then too slowly for the strings beside it
			age := float32(voice.age) * (1.0 / 200)
			pace := 0.012 + 0.2/(1+age*age)
			wave = wave.times(circle{1, pace * off})
			voice.turn = voice.turn.times(circle{1, 0.15 * pace * pace * off}).round()
		}
		voice.wave = wave.round()
		// half the angle lies in the middle of the last half and what it leaves of the whole
		rest := voice.wave.times(circle{voice.half.cosine, -voice.half.sine})
		voice.half = circle{0.5 * (voice.half.cosine + rest.cosine), 0.5 * (voice.half.sine + rest.sine)}.round()
		voice.side += 0.004 * (voice.over - voice.side)
		voice.under = voice.half.scaled(voice.side)
		voice.gain += voice.slope
		voice.age++
	}
}

// listen finds the notes, a tick at a time.
func (c *chordVoices) listen(touch *chordTouch) {
	var most float32
	for k := range c.bands {
		c.voices[k].level = c.bands[k].second.size()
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
			own := level / (level + 1.4*under)
			target = level * own
			voice.own += 0.2 * (own - voice.own)
		}
		if heard && !voice.heard && voice.gain < 1e-4 { // a new note begins where its band is
			voice.wave, voice.age = c.bands[k].second.scaled(1/level), 0
			voice.turn = circled(2 * math.Pi * float64(voice.frequency) / chordRate)
		}
		voice.heard = heard
		if octave := voice.below[0]; heard && octave > 0 {
			low := &c.voices[octave]
			for _, beside := range [2]int{octave - 1, octave + 1} {
				if c.voices[beside].level > low.level {
					low = &c.voices[beside]
				}
			}
			if low.heard && voice.over*(low.wave.cosine*voice.half.cosine+low.wave.sine*voice.half.sine) < -0.2 {
				voice.over = -voice.over
			}
		}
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
	var sum circle
	for i := min(len(levels), int(0.42*chordRate/v.frequency)) - 1; i >= 0; i-- {
		sum = sum.times(v.wave)
		sum.cosine += levels[i]
	}
	return sum.times(v.wave).sine
}

// buzz is a wave with every overtone, each quieter than the last by a part, as the
// sum of a geometric series: a throat, a reed or a saw behind a soft filter. The
// first is as loud as a sine.
func (c circle) buzz(part float32) float32 { return c.sine / (1 - part*(2*c.cosine-part)) }

// buzzing returns the part for overtones that fall by 20 dB up to a frequency.
func buzzing(own, bright float32) float32 { return signal.Exp2(-3.3219 * own / bright) }
