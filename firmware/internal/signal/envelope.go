package signal

import (
	"math"
	"slices"
)

// Dynamics is what makes one compressor, gate or follower another than the
// next. All levels are decibels, all times seconds, and what is left out does
// nothing.
type Dynamics struct {
	Key        Edge    // stands before the detector
	Power      bool    // the detector takes the square, for the root of the mean square, not the size
	Rise, Fall float32 // of the level itself, to 63%
	Threshold  float32 // the Law counts from here

	// Law tells how much control a level wants, from 0 to Most.
	Law  func(level float32) float32
	Most float32
	Stay float32 // a sound that is above the Law's edge counts as so much louder, so that it does not flutter
	Hold float32 // how long the most that was wanted counts

	// A capacitor is charged through one resistor and drained through another.
	// A part Share of what flows in goes to a second one, drained in Slow, so that the control
	// comes back at once after a pick and slowly after a long loud sound.
	Attack, Release, Slow, Share float32
	Up, Down                     float32 // the most that the control moves in a second, for those that slide evenly

	// Gain gives the decibels of a control. Without it a control is the decibels that the sound is turned down.
	Gain func(control float32) float32
	Back bool // the detector hears the sound behind the gain, not before it
}

// Edge is a filter of first order with a gain below and one above its corner.
type Edge struct{ Corner, Low, High float32 }

// Detector follows a sound and tells the gain that Dynamics want for each of
// its frames, in decibels. Behind the gain it hears each frame as this very
// frame's gain leaves it, as in a circuit, not as the one before would have.
type Detector struct {
	law, gain table

	rate, threshold, most, stay                        float32
	corner, low, high                                  float32
	rise, fall, attack, release, slow, share, up, down float32
	power, back, even                                  bool
	open                                               bool
	hold, left                                         int32
	first, second, control, held                       float32
	level, below, nextLevel, nextBelow                 float32

	// calm holds, for each piece of the gain's table, the greatest square of a frame that asks for
	// no more control than there is, so that most frames need no answer of the Law.
	calm [256]float32
}

// NewDetector makes a detector for so many frames a second.
func NewDetector(rate float32, dynamics Dynamics) *Detector {
	d := &Detector{rate: rate}
	d.Set(dynamics)
	return d
}

// Set takes over other dynamics and goes on from where the control stands. It
// asks the Law some hundred times, so it is not for every block.
func (d *Detector) Set(dynamics Dynamics) {
	most := dynamics.Most
	d.law.fill(-64, 64, func(level float32) float32 { return min(max(dynamics.Law(level), 0), most) })
	gain := dynamics.Gain
	if gain == nil {
		gain = func(control float32) float32 { return -control }
	}
	d.gain.fill(0, most, gain)
	d.most, d.threshold, d.stay, d.back, d.power = most, dynamics.Threshold, dynamics.Stay, dynamics.Back, dynamics.Power
	d.rise, d.fall = d.part(dynamics.Rise), d.part(dynamics.Fall)
	d.even = dynamics.Rise == 0 && dynamics.Fall == 0 && dynamics.Key == Edge{}
	if dynamics.Key == (Edge{}) {
		dynamics.Key = Edge{0, 1, 1}
	}
	g := Tan(math.Pi * min(dynamics.Key.Corner/d.rate, 0.49))
	d.corner, d.low, d.high = g/(1+g), dynamics.Key.Low, dynamics.Key.High
	d.attack = d.part(dynamics.Attack / (1 + dynamics.Share))
	one := d.share == 0
	d.release, d.slow, d.share = d.part(dynamics.Release), d.part(dynamics.Slow), dynamics.Share/(1+dynamics.Share)
	if one != (d.share == 0) { // both go on with the whole charge, shared as under a sound that stays
		whole, first, second := d.first+d.second, (1-d.share)/d.release, d.share/d.slow
		d.second = whole * second / (first + second)
		d.first = whole - d.second
	}
	d.up, d.down = 2*most, 0
	if dynamics.Down > 0 {
		d.release, d.down = 0, dynamics.Down/d.rate
	}
	if dynamics.Up > 0 {
		d.up = dynamics.Up/d.rate + d.down
	}
	d.hold = int32(dynamics.Hold * d.rate)
	d.left = min(d.left, d.hold)
	d.settle()
}

// settle fills calm, unless something else than the size of a frame counts too.
func (d *Detector) settle() {
	d.calm = [256]float32{}
	if !d.even || d.hold > 0 || d.stay > 0 || d.down > 0 || !slices.IsSorted(d.law.values[:]) {
		return
	}
	// the gain at a control or at any greater one, the loudest that the detector can hear
	gain, piece := float32(math.Inf(-1)), 256
	for i := 255; i >= 0; i-- {
		gain = max(gain, d.gain.values[i], d.gain.values[i+1])
		if !d.back {
			gain = 0
		}
		control := float32(i) / d.gain.steps
		for piece >= 0 && d.law.values[piece] > control {
			piece--
		}
		if piece < 0 {
			return
		}
		place := float32(piece)
		if piece < 256 {
			place += (control - d.law.values[piece]) / (d.law.values[piece+1] - d.law.values[piece])
		}
		size := Gain(d.law.from + place/d.law.steps + d.threshold - gain - doubt)
		d.calm[i] = size * size
	}
}

// part is how much of a way is done in one frame.
func (d *Detector) part(seconds float32) float32 {
	return -float32(math.Expm1(-1 / float64(max(seconds*d.rate, 1e-3))))
}

// Process follows a block. Both sides of a stereo sound share a gain if the
// key is the louder of them.
func (d *Detector) Process(decibels, key []float32) {
	for i, sample := range key {
		if !(sample*sample < 1e12) { // nor is NaN
			sample = 0
		}
		first, second := d.first-d.first*d.release-d.down, d.second-d.second*d.slow
		drained := first + second
		if sample*sample < d.calm[min(max(int(drained*d.gain.steps), 0), 255)] {
			d.first, d.second, d.control = first, second, drained
			decibels[i], _ = d.gain.at(drained)
			continue
		}
		threshold, held := d.threshold, float32(0)
		if d.open {
			threshold -= d.stay
		}
		if d.left > 0 {
			held = d.held
		}
		loud := float32(0)
		if d.even {
			loud = decibelsOfTwo * Log2(sample*sample)
		}
		control, wanted := d.control, float32(0)
		for turn := 0; ; turn++ {
			gain, bend := float32(0), float32(0)
			if d.back {
				gain, bend = d.gain.at(control)
			}
			level := loud + gain
			if !d.even {
				level, bend = d.hear(sample, gain, bend)
			}
			law, steep := d.law.at(level - threshold)
			wanted = min(max(law, 0), d.most)
			flow := d.attack * (max(wanted, held) - drained)
			if flow <= 0 || flow >= d.up || wanted <= held || wanted == d.most {
				flow, steep = min(max(flow, 0), d.up), 0
			}
			wrong := drained + flow - control
			if flow == 0 {
				control = drained
			} else {
				control += wrong / (1 - d.attack*steep*bend)
			}
			if !d.back || turn == turns || max(wrong, -wrong) < closeEnough*d.most {
				break
			}
		}
		if wanted >= held {
			d.held, d.left = wanted, d.hold
		} else {
			d.left--
		}
		d.open = wanted > 0
		d.below, d.level = d.nextBelow, d.nextLevel
		flow := control - drained
		d.first = first + flow*(1-d.share)
		d.second = second + flow*d.share
		d.control = control
		decibels[i], _ = d.gain.at(control)
	}
}

const (
	turns         = 6
	closeEnough   = 1e-3 // before the last correction, which squares it
	decibelsOfTwo = 3.0103
	quiet         = 1e-20
	doubt         = 0.01 // decibels, more than Log2 and the tables are wrong by
)

// hear filters a frame behind a gain and takes it into the level. It returns the level in decibels,
// and by how much that moves with the control if the gain moves by bend.
func (d *Detector) hear(sample, gain, bend float32) (decibels, moves float32) {
	sample *= Gain(gain)
	low := d.below + d.corner*(sample-d.below)
	d.nextBelow = low + d.corner*(sample-d.below)
	heard := d.high*(sample-low) + d.low*low
	through := sample * (d.high + d.corner*(d.low-d.high))
	size, logarithm := max(heard, -heard), float32(2*decibelsOfTwo)
	if d.power {
		size, logarithm = heard*heard, decibelsOfTwo
	}
	part := d.fall
	if size > d.level {
		part = d.rise
	}
	d.nextLevel = d.level + part*(size-d.level)
	if size > quiet {
		moves = bend * part * size / d.nextLevel * through / heard
	}
	return logarithm * Log2(d.nextLevel), moves
}

// table is a curve in straight pieces, which goes on straight at both ends.
type table struct {
	from, steps float32
	values      [257]float32
}

func (t *table) fill(from, to float32, curve func(float32) float32) {
	t.from, t.steps = from, 256/(to-from)
	for i := range t.values {
		t.values[i] = curve(from + float32(i)/t.steps)
	}
}

func (t *table) at(x float32) (value, slope float32) {
	place := (x - t.from) * t.steps
	i := min(max(int(place), 0), 255)
	slope = t.values[i+1] - t.values[i]
	return t.values[i] + (place-float32(i))*slope, slope * t.steps
}
