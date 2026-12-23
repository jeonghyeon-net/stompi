package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	registerSpace("open-piano", "Open Piano", "The strings of a grand piano ring along, with the pedal down", -3, newOpenPiano,
		secondsKnob("decay", "Decay", 0.5, 14, 10),
		percentKnob("bright", "Bright", 0, 70),
		Parameter{Name: "detune", Title: "Detune", Unit: "cents", Max: 60, Default: 7},
		percentKnob("board", "Soundboard", 0, 15),
		preDelayKnob(0), lowKnob(170), highKnob(12000, 9000), mixKnob(66))
}

const (
	pianoStrings = 66 // from the A below a guitar's lowest string on, a semitone apart
	pianoModes   = 26 // sixteens
)

// openPiano is a grand piano with its lid open and no damper on any string.
// Whatever is played into it, the strings that have a part of it in their tone
// go on swinging, so the tail is made of notes. Each partial of a string is a
// mode, as those of the spring are. The lows last longer than the highs, and
// the soundboard answers at once.
type openPiano struct {
	slowed
	modes  [pianoModes]signal.Modes
	swings [16 * pianoModes]swing
	knobs  [3]float32
	next   int
	behind int // sixteens of modes that do not follow the knobs yet
	board  *diffuser
	tank   *tank
	level  float32 // of the board and of the strings behind it
	rings  float32
	wood   [2][2]signal.StateVariable
}

// swing is a partial of a string.
type swing struct {
	frequency float32
	number    float32 // of the partial, from 1
	off       float32 // how far the string is out of tune, from -1 to 1
}

func newOpenPiano() space {
	piano := &openPiano{board: newDiffuser(19), tank: newTank(23, 97)}
	chance := drift{seed: 17}
	count := 0
	// first the keynotes of all, then the next partials of those that have them in reach
	for number := 1; count < len(piano.swings); number++ {
		for key := 0; key < pianoStrings && count < len(piano.swings); key++ {
			keynote := 55 * hertz(float32(key)/12)
			// a stiff string is sharper the higher the partial
			stiff := float32(0.0001) * hertz(float32(key)/20)
			frequency := keynote * float32(number) * root(sqrt(stiff)*float32(number))
			if frequency < 4800 {
				piano.swings[count] = swing{frequency, float32(number), 2*chance.random() - 1}
				count++
			}
		}
	}
	return piano
}

func sqrt(value float32) float32 { return float32(math.Sqrt(float64(value))) }

// tune gives the next modes what the knobs say.
func (p *openPiano) tune(decay, bright, detune float32) {
	if knobs := [3]float32{decay, bright, detune}; p.knobs != knobs {
		p.knobs, p.behind = knobs, pianoModes
	}
	if p.behind == 0 {
		return
	}
	p.behind--
	modes, swings := &p.modes[p.next], p.swings[16*p.next:][:16]
	p.next = (p.next + 1) % pianoModes
	for i, swing := range swings {
		frequency := swing.frequency * signal.Exp2(swing.off*detune/1200)
		seconds := 1.6 * decay * signal.Exp2(-0.55*signal.Log2(1+frequency/300))
		fall := math.Exp(-6.9078 / float64(seconds*springRate))
		sine, cosine := math.Sincos(2 * math.Pi * float64(frequency) / springRate)
		modes.Turn[i], modes.Fall[i] = float32(2*fall*cosine), float32(-fall*fall)
		// a longer swing gathers more
		gain := sine / math.Sqrt(float64(seconds)) * math.Pow(float64(frequency)/400, float64(bright)/50-0.6)
		if i>>1&1 == 1 {
			gain = -gain
		}
		modes.Gain[i] = float32(gain)
	}
}

func (p *openPiano) play(left, right, knobs []float32, _ *Context) {
	first := p.knobs[0] == 0
	p.tune(knobs[0], knobs[1], knobs[2])
	for first && p.behind > 0 {
		p.tune(knobs[0], knobs[1], knobs[2])
	}
	p.board.play(left, right, 0.6, 1)
	var middle [slab]float32
	for i := range left {
		middle[i] = 0.5 * (left[i] + right[i])
	}
	// the bigger the board, the longer and the woodier it knocks, and the more
	// it stands in front of the strings
	big := knobs[3] / 100
	p.tank.play(left, right, tuning{size: 0.4 + 0.6*big, decay: 0.35 + 0.9*big, bass: 1.3, damp: 3500 - 2000*big, depth: 0.0002 * Rate, rate: 0.5, blur: 0.6})
	for side, samples := range [2][]float32{left, right} {
		wood := &p.wood[side]
		wood[0].Tune(190-70*big, 3)
		wood[1].Tune(520-190*big, 3)
		for i, v := range samples {
			_, low, _ := wood[0].Process(v)
			_, high, _ := wood[1].Process(v)
			samples[i] = v + big*(0.8*low+0.5*high)
		}
	}
	board, strings := 3*big/root(3.2*big), 1/root(1.4*big)
	ramp(left, right, p.level, board)
	p.level = board

	var slow [slab/4 + 1]float32
	in := p.down(&slow, middle[:len(left)])
	var heard [slab/4 + 1][4]float32
	signal.Swing(p.modes[:], heard[:len(in)], in)
	for i, four := range heard[:len(in)] {
		// neighbors stand apart, and each is heard from both sides
		p.out[0][slowedOld+i] = 0.0025 * (four[0] + four[2] + 0.4*(four[1]+four[3]))
		p.out[1][slowedOld+i] = 0.0025 * (four[1] - four[3] + 0.4*(four[2]-four[0]))
	}
	var ringing [2][slab]float32
	p.up(ringing[0][:len(left)], ringing[1][:len(left)], len(in))
	if p.rings == 0 {
		p.rings = strings
	}
	ramp(ringing[0][:len(left)], ringing[1][:len(left)], p.rings, strings)
	p.rings = strings
	for i := range left {
		left[i] += ringing[0][i]
		right[i] += ringing[1][i]
	}
}
