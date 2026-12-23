package effect

import (
	"math"
	"slices"
	"sync"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	parameters := func(wood, size, twang, ring, short float32) []Parameter {
		return []Parameter{
			percentKnob("body", "Body", 0, wood),
			{Name: "size", Title: "Size", Unit: "%", Min: 50, Max: 200, Default: size, Log: true},
			percentKnob("twang", "Twang", 0, twang),
			percentKnob("ring", "Ring", 10, ring),
			percentKnob("short", "Short notes", 0, short),
			percentKnob("mix", "Mix", 0, 100),
		}
	}
	register(&Kind{Name: "resonator-guitar", Title: "Resonator Guitar", Group: "filter",
		About: "A steel guitar with a metal cone, for slide and blues",
		New:   func() Block { return newBody(&resonatorGuitar) }, Parameters: parameters(100, 100, 90, 70, 25)})
	register(&Kind{Name: "banjo", Title: "Banjo", Group: "filter",
		About: "Strings over a drum: a bright pluck that is gone at once",
		New:   func() Block { return newBody(&banjo) }, Parameters: parameters(75, 100, 45, 60, 60)})
}

// body is what an instrument makes of its strings: its sound against that of a flat
// guitar, and how long its parts ring by themselves. Both follow the recordings
// that D. Politzer made of a banjo, a resonator guitar and a flat guitar played
// alike, "An Investigation of Resonator Guitar Sound" (2023).
type body struct {
	seed        uint32  // of its resonances, for one that has no dull notes
	lowest      float64 // Hz of the first of them
	low, corner float32 // Hz below which it is thin, and how sharp that is
	bells       [2]bell
	twang       bell
	high        bell       // what the highs lack
	dying       [6]float32 // seconds to fall by 60 dB, at 200 Hz and at each octave above
	hard        float64    // milliseconds in which all of them fall besides, as metal gives a hard hit
	tones       []tone     // that ring on after it
	sooner      float64    // how much sooner all of it dies with the ring knob down
	rasp        float32    // how unevenly it moves, which adds the octave of all it plays
	even        float32    // in dB, how much louder than low notes high ones would be
	loud        float32    // in dB
	recipe      *recipe
	sound       func() []float32 // the response, worked out once
}

type bell struct{ frequency, quality, decibels float32 }

// tone is a resonance that stands out: how long it takes to fall by 60 dB, in seconds,
// and how much of the energy it has against all others, in dB.
type tone struct{ frequency, dying, decibels float64 }

var (
	resonatorGuitar = body{
		seed: 263, lowest: 70, low: 110, corner: 0.8, bells: [2]bell{{290, 1.2, 6}, {640, 0.9, 4}}, twang: bell{1650, 1.1, 17}, high: bell{5000, 0.7071, -6}, rasp: 1.2, even: 9, loud: -3.6,
		dying: [6]float32{0.5, 1, 0.25, 0.15, 0.1, 0.07}, hard: 2.5, sooner: 40,
		tones: []tone{{290, 0.5, -12}, {330, 0.45, -14}, {380, 0.45, -13}, {540, 0.35, -17}, {1320, 0.3, -13}, {1530, 0.3, -14}, {2000, 0.25, -13}},
	}
	banjo = body{
		seed: 54, lowest: 150, low: 290, corner: 1.1, bells: [2]bell{{520, 0.9, 3}, {750, 0.7, 8}}, twang: bell{1700, 0.9, 16}, high: bell{2800, 0.7071, -6}, loud: -4.8,
		dying: [6]float32{0.36, 0.4, 0.33, 0.24, 0.11, 0.08}, sooner: 12,
	}
)

func init() {
	for _, body := range []*body{&resonatorGuitar, &banjo} {
		body.sound = sync.OnceValue(body.response)
		body.recipe = &recipe{
			sides: 2,
			knobs: []int{1, 3},
			room:  func(taps int) (least, most int) { return taps, taps },
			taps:  func(taps int, _ shape) int { return taps },
			make: func(response []float32, knobs shape, _ *impulse) []float32 {
				// all are as long, so that one goes over to the next without a click
				resized := make([]float32, len(response))
				copy(resized, signal.Resample(response, float64(100/knobs[0])))
				end(resized)
				// the less it rings, the sooner all of it dies
				fall, power := math.Exp(-float64(100/knobs[1]-1)*body.sooner/Rate/float64(knobs[0]/100)), 1.0
				for i := range resized {
					resized[i] *= float32(power)
					power *= fall
				}
				return unit(resized)
			},
		}
	}
}

// response is the sound of a body that is hit: hundreds of resonances, as loud in
// every part of the spectrum. It rings for longer than the real one, which is where
// the ring knob is at first.
func (b *body) response() []float32 {
	const taps = Rate * 2 / 5
	octaves := math.Log2(9600 / b.lowest)
	count := int(80 * octaves)
	chance, response := drift{seed: b.seed}, make([]float32, taps)
	for n := range count {
		frequency := b.lowest * math.Exp2((float64(n)+float64(chance.random()))/float64(count)*octaves)
		at := min(max(math.Log2(frequency/200), 0), 4.999)
		part := at - math.Floor(at)
		dying := math.Exp((1-part)*math.Log(float64(b.dying[int(at)])) + part*math.Log(float64(b.dying[int(at)+1])))
		size, turn := math.Exp(-6.9078/(1.7*dying*Rate)), 2*math.Pi*frequency/Rate
		level := math.Sqrt(frequency / dying)
		sine, last := 0.0, -level*math.Sin(turn)/size
		if chance.random() < 0.5 {
			last = -last
		}
		first, second := 2*size*math.Cos(turn), -size*size
		for i := range min(taps, int(2.2*dying*Rate)) { // until it is 78 dB softer
			sine, last = first*sine+second*last, sine
			response[i] += float32(sine)
		}
	}
	if b.hard > 0 {
		power := 0.0
		for i := range response {
			response[i] *= float32(math.Exp(-float64(i) / Rate * 1000 / b.hard))
			power += float64(response[i] * response[i])
		}
		response[0] += float32(math.Sqrt(power)) // the hit itself
		for _, tone := range b.tones {
			fall := 6.9078 / (tone.dying * Rate) // a frame
			level := math.Sqrt(4 * fall * power * math.Pow(10, tone.decibels/10))
			for i := range response {
				response[i] += float32(level * math.Exp(-fall*float64(i)) * math.Sin(2*math.Pi*tone.frequency*float64(i)/Rate))
			}
		}
	}
	end(response)
	return response
}

// end fades the last quarter of a response out.
func end(response []float32) {
	quarter := len(response) / 4
	for i := range quarter {
		response[len(response)-1-i] *= curve(float32(i) / float32(quarter))
	}
}

// unit makes a response as loud as every other, as strings hear it, which have most of
// what they have down low.
func unit(response []float32) []float32 {
	var strings signal.OnePole
	strings.Tune(500)
	var power float64
	for _, v := range response {
		low, _ := strings.Process(v)
		power += float64(low * low)
	}
	scale := 0.25 / float32(math.Sqrt(power))
	for i := range response {
		response[i] *= scale
	}
	return response
}

// strungBody plays the strings of an electric guitar on such a body. Short notes
// let them die sooner, as strings do that give all they have to a light top.
type strungBody struct {
	responses
	*body
	struck      struck
	gone        float32 // how far a note is turned down since, in dB
	amount, wet ease
	level       ease
	split       signal.OnePole
	lows, highs float32 // the power of either half of the strings
	woods       [2][MaxFrames]float32
	gains, wets [MaxFrames]float32
	sides       [2]struct {
		low, first, second, twang, high section
		bright                          signal.OnePole
		loud                            intensity
		over                            signal.Twice
		doubled                         [2 * MaxFrames]float32
		octave, levels                  [MaxFrames]float32
	}
}

func newBody(body *body) *strungBody {
	strung := &strungBody{body: body, struck: newStruck()}
	strung.split.Tune(350)
	for i := range strung.sides {
		strung.sides[i].bright.Tune(400)
	}
	strung.hold(&impulse{channels: [][]float32{slices.Clone(body.sound())}}, body.recipe)
	return strung
}

func (s *strungBody) Process(samples, knobs []float32, context *Context) {
	s.process(knobs, context, samples)
}

func (s *strungBody) ProcessStereo(left, right, knobs []float32, context *Context) {
	s.process(knobs, context, left, right)
}

func (s *strungBody) process(knobs []float32, context *Context, sides ...[]float32) {
	s.struck.deaf = context.New
	count, size := len(sides[0]), knobs[1]/100
	s.turn(knobs, count)
	var woods [2][]float32
	for j, samples := range sides {
		woods[j] = s.woods[j][:count]
		copy(woods[j], samples)
		if s.rasp > 0 {
			side, steady := &s.sides[j], pace(6)
			octave, doubled := side.octave[:count], side.doubled[:2*count]
			for i, v := range samples {
				_, v = side.bright.Process(v)
				side.levels[i] = side.loud.next(v, steady) + 0.003
				octave[i] = v / side.levels[i]
			}
			side.over.Up(doubled, octave)
			for i, v := range doubled {
				doubled[i] = min(v*v, 2)
			}
			side.over.Down(octave, doubled)
			for i, v := range octave {
				woods[j][i] += s.rasp * side.levels[i] * v
			}
		}
	}
	s.convolve(woods[:len(sides)]...)
	down, up := pace(5), pace(0.3)
	steady := pace(20)
	// about as loud with any size and body and with short notes
	loud := signal.Gain(s.loud - 2*signal.Log2(size) + 0.09*(knobs[4]-40) + 0.08*(75-knobs[0]))
	for i := range count {
		heard := center(sides, i)
		// up to 60 dB a second
		gone := min(knobs[4]*knobs[4]*0.006/Rate*float32(s.struck.next(heard)), 30)
		pace := down
		if gone < s.gone {
			pace = up
		}
		s.gone += pace * (gone - s.gone)
		low, high := s.split.Process(heard)
		s.lows += steady * (low*low - s.lows)
		s.highs += steady * (high*high - s.highs)
		s.gains[i], s.wets[i] = fromDecibels(-s.gone-s.even*s.highs/(s.lows+s.highs+1e-9)), s.wet.next(knobs[5])
		amount := s.amount.next(knobs[0] / 100)
		dry, wood := 1-amount*amount, 2.2*amount
		level := s.level.next(loud) * s.gains[i] / float32(math.Sqrt(float64(dry*dry+wood*wood)))
		for j, samples := range sides {
			woods[j][i] = level * (dry*samples[i] + wood*woods[j][i])
		}
	}
	for j, samples := range sides {
		side := &s.sides[j]
		side.low.aim(signal.HighPass, s.low/size, s.corner, 0)
		side.first.aim(signal.Bell, s.bells[0].frequency/size, s.bells[0].quality, s.bells[0].decibels*knobs[0]/75)
		side.second.aim(signal.Bell, s.bells[1].frequency/size, s.bells[1].quality, s.bells[1].decibels*knobs[0]/75)
		side.twang.aim(signal.Bell, s.twang.frequency/size, s.twang.quality, s.twang.decibels*(1.5*knobs[2]/100-0.5))
		side.high.aim(signal.HighShelf, s.high.frequency, s.high.quality, s.high.decibels)
		filtered(woods[j], &side.low, &side.first, &side.second, &side.twang, &side.high)
		for i := range samples {
			wet, dry := even(s.wets[i])
			samples[i] = dry*samples[i] + wet*soft(woods[j][i])
		}
	}
}
