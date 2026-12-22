package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "tamer", Title: "Fizz Tamer", Group: "dynamics",
		About: "Holds back boom, harshness and fizz, only while they stick out",
		New:   func() Block { return &tamer{} },
		Parameters: []Parameter{
			percentKnob("boom", "Boom", 0, 15), frequencyKnob("boom-frequency", "Boom at", 60, 250, 110),
			percentKnob("harshness", "Harshness", 0, 20), frequencyKnob("harshness-frequency", "Harshness at", 1200, 5000, 2800),
			percentKnob("fizz", "Fizz", 0, 20), frequencyKnob("fizz-frequency", "Fizz from", 3000, 10000, 4500),
		}})
}

// tamer compares three parts of the sound with its body, and turns each down by
// what it has too much, however loud the playing is: the thump of muted low
// strings, the bite of the pick, and the fizz of an amp driven hard.
type tamer struct {
	body    unruly
	parts   [3]unruly
	sides   [2][3]signal.Section
	playing bool
}

// unruly is a part of the sound.
type unruly struct {
	filter signal.StateVariable
	power  float32
	cut    float32 // in dB
}

// tolerated is how loud each part may be against the body with its knob at 0, and
// how much less with every percent of it, in dB. Then comes how fast it is heard, in
// milliseconds: a thump at once, but bite and fizz only when they stay, as every pick
// has some.
var tolerated = [3][3]float32{{14, 0.12, 4}, {4, 0.11, 120}, {-2.7, 0.17, 120}}

func (t *tamer) Process(samples, knobs []float32, _ *Context) { t.process(knobs, samples) }

func (t *tamer) ProcessStereo(left, right, knobs []float32, _ *Context) {
	t.process(knobs, left, right)
}

func (t *tamer) process(knobs []float32, sides ...[]float32) {
	count := len(sides[0])
	t.body.filter.Tune(600, 0.5)
	t.parts[0].filter.Tune(knobs[1], 1.4)
	t.parts[1].filter.Tune(knobs[3], 1)
	t.parts[2].filter.Tune(knobs[5], 0.7071)
	var body float32
	var powers [3]float32
	for i := range count {
		heard := center(sides, i)
		_, band, _ := t.body.filter.Process(heard)
		body += band * band
		_, boom, _ := t.parts[0].filter.Process(heard)
		_, harsh, _ := t.parts[1].filter.Process(heard)
		_, _, fizz := t.parts[2].filter.Process(heard)
		powers[0] += boom * boom
		powers[1] += harsh * harsh
		powers[2] += fizz * fizz
	}
	rise, fall, slow := settle(pace(4), count), settle(pace(90), count), settle(pace(40), count)
	t.body.power += slow * (body/float32(count) - t.body.power)
	for i := range t.parts {
		part := &t.parts[i]
		part.power += settle(pace(tolerated[i][2]), count) * (powers[i]/float32(count) - part.power)
		over := 0.5*decibels((part.power+1e-12)/(t.body.power+1e-9)) - tolerated[i][0] + tolerated[i][1]*knobs[2*i]
		if i == 2 { // the bell of the harshness takes some of it already
			over -= 0.5 * t.parts[1].cut
		}
		speed, cut := rise, min(max(over, 0), 2+0.1*knobs[2*i])*min(knobs[2*i]/5, 1)
		if cut < part.cut {
			speed = fall
		}
		part.cut += speed * (cut - part.cut)
	}
	curves := [3]signal.Curve{
		signal.Bell.At(knobs[1], 1.2, -t.parts[0].cut), signal.Bell.At(knobs[3], 0.9, -t.parts[1].cut), signal.HighShelf.At(1.1*knobs[5], 0.7071, -t.parts[2].cut),
	}
	for s, samples := range sides {
		all := &t.sides[s]
		for i := range all {
			if !t.playing {
				all[i].Set(curves[i])
			}
			all[i].Move(curves[i], count)
		}
		signal.Filter(samples, &all[0], &all[1], &all[2])
	}
	t.playing = true
}
