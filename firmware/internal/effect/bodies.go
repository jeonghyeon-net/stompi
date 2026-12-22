package effect

import (
	"math"
	"slices"
	"sync"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	parameters := func(size, twang, ring, short float32) []Parameter {
		return []Parameter{
			percentKnob("body", "Body", 0, 75),
			{Name: "size", Title: "Size", Unit: "%", Min: 50, Max: 200, Default: size, Log: true},
			percentKnob("twang", "Twang", 0, twang),
			percentKnob("ring", "Ring", 10, ring),
			percentKnob("short", "Short notes", 0, short),
			percentKnob("mix", "Mix", 0, 100),
		}
	}
	register(&Kind{Name: "resonator-guitar", Title: "Resonator Guitar", Group: "filter",
		About: "A steel guitar with a metal cone, for slide and blues",
		New:   func() Block { return newBody(&resonatorGuitar) }, Parameters: parameters(100, 70, 80, 15)})
	register(&Kind{Name: "banjo", Title: "Banjo", Group: "filter",
		About: "Strings over a drum: a bright pluck that is gone at once",
		New:   func() Block { return newBody(&banjo) }, Parameters: parameters(100, 40, 60, 60)})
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
	high        float32    // what the highs lack, in dB
	dying       [6]float32 // seconds to fall by 60 dB, at 200 Hz and at each octave above
	loud        float32    // in dB
	recipe      *recipe
	sound       func() []float32 // the response, worked out once
}

type bell struct{ frequency, quality, decibels float32 }

var (
	resonatorGuitar = body{
		seed: 1114, lowest: 70, low: 135, corner: 0.7, bells: [2]bell{{290, 1.2, 6}, {620, 1, 2}}, twang: bell{1650, 1.6, 14}, high: -3, loud: -3.5,
		dying: [6]float32{0.5, 1, 0.25, 0.15, 0.1, 0.07},
	}
	banjo = body{
		seed: 54, lowest: 150, low: 290, corner: 1.1, bells: [2]bell{{520, 0.9, 3}, {750, 0.7, 8}}, twang: bell{1700, 1.2, 12}, high: -6, loud: -4.8,
		dying: [6]float32{0.36, 0.4, 0.33, 0.24, 0.11, 0.08},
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
				fall, power := math.Exp(-float64(100/knobs[1]-1)*12/Rate/float64(knobs[0]/100)), 1.0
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
	woods       [2][MaxFrames]float32
	gains, wets [MaxFrames]float32
	sides       [2]struct {
		low, first, second, twang, high section
	}
}

func newBody(body *body) *strungBody {
	strung := &strungBody{body: body, struck: newStruck()}
	strung.hold(&impulse{channels: [][]float32{slices.Clone(body.sound())}}, body.recipe)
	return strung
}

func (s *strungBody) Process(samples, knobs []float32, _ *Context) { s.process(knobs, samples) }

func (s *strungBody) ProcessStereo(left, right, knobs []float32, _ *Context) {
	s.process(knobs, left, right)
}

func (s *strungBody) process(knobs []float32, sides ...[]float32) {
	count, size := len(sides[0]), knobs[1]/100
	s.turn(knobs, count)
	var woods [2][]float32
	for j, samples := range sides {
		woods[j] = s.woods[j][:count]
		copy(woods[j], samples)
	}
	s.convolve(woods[:len(sides)]...)
	down, up := pace(5), pace(0.3)
	// about as loud with any size and with short notes
	loud := signal.Gain(s.loud - 4*signal.Log2(size) + 0.09*(knobs[4]-40))
	for i := range count {
		heard := center(sides, i)
		// up to 60 dB a second
		gone := min(knobs[4]*knobs[4]*0.006/Rate*float32(s.struck.next(heard)), 30)
		pace := down
		if gone < s.gone {
			pace = up
		}
		s.gone += pace * (gone - s.gone)
		s.gains[i], s.wets[i] = fromDecibels(-s.gone), s.wet.next(knobs[5])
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
		side.first.aim(signal.Bell, s.bells[0].frequency/size, s.bells[0].quality, s.bells[0].decibels)
		side.second.aim(signal.Bell, s.bells[1].frequency/size, s.bells[1].quality, s.bells[1].decibels)
		side.twang.aim(signal.Bell, s.body.twang.frequency/size, s.body.twang.quality, s.body.twang.decibels*knobs[2]/100)
		side.high.aim(signal.HighShelf, 2800, 0.7071, s.high)
		filtered(woods[j], &side.low, &side.first, &side.second, &side.twang, &side.high)
		for i := range samples {
			wet, dry := even(s.wets[i])
			samples[i] = dry*samples[i] + wet*soft(woods[j][i])
		}
	}
}
