package effect

import (
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "bowed-strings", Title: "Bowed Strings", Group: "filter",
		About: "Draws a bow over your strings, like a cello",
		New:   func() Block { return newBowedStrings() },
		Parameters: []Parameter{
			timeKnob("attack", "Attack", 40, 3000, 110),
			percentKnob("sustain", "Sustain", 0, 75),
			percentKnob("pressure", "Pressure", 0, 50),
			percentKnob("vibrato", "Vibrato", 0, 40),
			{Name: "size", Title: "Size", Unit: "%", Min: 50, Max: 200, Default: 100, Log: true},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// bowedStrings hears which strings ring and draws a bow over each: a saw, as a bow makes
// a string jump back once in every wave, for as long as the string lasts. What a pick
// leaves of a string would be a mere sine by then. Until it knows which strings a stroke
// struck, it plays them as they are, but dull and as loud as the bows will be. Strings
// that ring on keep their bows, which only turn. The player's hand starts to shake a
// while later, and the hair of the bow hisses. The body has the air and wood resonances,
// the dip and the hill of a violin, J. Woodhouse, "The acoustics of the violin: a review"
// (2014), some way down to a cello.
type bowedStrings struct {
	struck                       struck
	falling                      bool    // from the stroke before
	begun                        float32 // how far a bow is that started with the last stroke
	starting                     float32 // how much of the strings themselves sounds
	known                        bool    // which strings the last stroke struck
	some                         bool    // one of them
	beside, besideNow            float32 // how loud the strings themselves are beside the bows that sound
	turning                      bool    // the bows of the other strings
	turned                       float32 // how loud those are
	raised                       float32 // by how much the strings are, as they are soft
	loud                         float32 // how loud they were of late, as a power
	phase, shaking               float32
	partials                     *signal.Partials
	heard                        [signal.Stretch]float32
	at                           int
	found                        []signal.Partial
	bows                         [6]bow
	hair                         drift
	dull, hiss                   signal.StateVariable
	pressure, shake, level, wet  ease
	air, wood, bright, dip, hill section
	bottom, top                  section
	bowed                        [MaxFrames]float32
}

// bow is one that plays a string.
type bow struct {
	frequency, step float32
	phase           float32
	power           float32 // of the string
	least           float32 // of its power since the last stroke
	overtones       [2]heardTone
	again           bool    // it was struck again, and the bow starts anew
	fresh           bool    // it started with the last stroke
	drawn           float32 // how far the bow is
	loud            float32 // what the bow goes to
	now             float32
	heard           int  // for how many stretches its string rang
	there           bool // in this one
	stopped         bool // by a finger
}

// heardTone is one overtone of a string, which tells within 30 ms that a finger stopped
// it. The partials know only much later, and an old note would sound into the next.
type heardTone struct {
	spin        signal.Spin
	first, tone [2]float32
	most        float32 // its power of late, falling no faster than a string that rings
}

// listen returns its power now.
func (h *heardTone) listen(samples []float32, frequency, pace float32) float32 {
	h.spin.Tune(2 * frequency) // every other frame is enough
	for at := 1; at < len(samples); at += 2 {
		v := 0.5 * (samples[at-1] + samples[at])
		h.spin.Next()
		for i, turn := range [2]float32{h.spin.Cosine, h.spin.Sine} {
			h.first[i] += pace * (v*turn - h.first[i])
			h.tone[i] += pace * (h.first[i] - h.tone[i])
		}
	}
	return h.tone[0]*h.tone[0] + h.tone[1]*h.tone[1]
}

// rings returns how much of a string goes on, by two of its overtones: a new note may have
// one of them, but hardly both.
func (b *bow) rings(samples []float32) float32 {
	least, pace := float32(1), min(max(b.frequency, 100), 250)*2e-5 // 20 to 8 ms, as low ones lie closer
	number := max(int(600/b.frequency+0.99), 2)
	for i := range b.overtones {
		tone := &b.overtones[i]
		power := tone.listen(samples, b.frequency*float32(number+i), pace)
		if tone.most = max(0.99*tone.most, power); b.fresh { // a pick dies fast itself
			tone.most = power
		}
		little := 1e-4*b.power + 1e-9 // as much as a dull guitar has
		least = min(least, (power+little)/(tone.most+little))
	}
	return min(6*least, 1)
}

// sure reports whether a string has rung long enough for its bow to sound, 28 ms, or 50
// for low ones, as a pick has partials of all kinds.
func (b *bow) sure() bool { return b.heard > 75 || b.heard > 42 && b.frequency > 150 }

func newBowedStrings() *bowedStrings {
	strings := &bowedStrings{struck: newStruck(), known: true, turned: 1, partials: signal.NewPartials(), found: make([]signal.Partial, 0, 1000), hair: drift{seed: 3}}
	strings.hiss.Tune(2500, 0.7)
	strings.dull.Tune(900, 0.6)
	return strings
}

func (b *bowedStrings) Process(samples, knobs []float32, _ *Context) {
	bowed := b.bowed[:len(samples)]
	rise, fall, smooth, leave := 1000/(knobs[0]*Rate), pace(0.5), pace(8), pace(50)
	turn, back, fade := pace(5), pace(0.6*knobs[0]), pace(20)
	size := knobs[4] / 100
	for i, sample := range samples {
		since := b.struck.next(sample)
		if since == 0 {
			b.falling, b.turning, b.known, b.some = true, true, false, false
			for j := range b.bows {
				b.bows[j].least, b.bows[j].fresh = b.bows[j].power, false
			}
		}
		if b.falling {
			if b.begun -= fall * b.begun; b.begun < 0.001 {
				b.falling, b.starting = false, 1
			}
		} else {
			b.begun = min(b.begun+rise, 1)
			if b.known || since > Rate/8 {
				b.starting -= fade * b.starting
			}
		}
		if b.turning {
			b.turned -= turn * (b.turned - 0.6)
			b.turning = b.turned > 0.65 // by 4 dB
		} else {
			b.turned += back * (1 - b.turned)
		}
		b.heard[b.at] = sample
		if b.at++; b.at == len(b.heard) {
			b.at = 0
			b.partials.Listen(&b.heard)
			b.choose(knobs[1]/100, since < Rate/8)
		}
		// a hand shakes about 5.5 times a second, and not at once
		if b.phase += 5.5 / Rate; b.phase >= 1 {
			b.phase--
		}
		later := min(max(float32(since)/Rate-0.15, 0)/0.4, 1)
		b.shaking += smooth * (later - b.shaking)
		b.besideNow += turn * (b.beside - b.besideNow)
		bent := 1 + 0.029*b.shake.next(knobs[3]/100)*b.shaking*signal.Sine(b.phase) // half a semitone at most
		var sum, loud float32
		for j := range b.bows {
			bow := &b.bows[j]
			pace := smooth
			if bow.loud < bow.now {
				if pace = leave; bow.stopped {
					pace = turn
				}
			}
			if bow.again {
				bow.drawn -= turn * (bow.drawn - b.begun)
				bow.again = bow.drawn > b.begun+0.01
			} else {
				bow.drawn = min(bow.drawn+rise, 1)
			}
			if bow.now += pace * (bow.loud - bow.now); bow.now < 1e-5 {
				continue
			}
			step := bow.step * bent
			if bow.phase += step; bow.phase >= 1 {
				bow.phase--
			}
			now := b.turned * curve(bow.drawn) * bow.now
			sum += now * saw(bow.phase, step)
			loud = max(loud, now)
		}
		_, hiss, _ := b.hiss.Process(2*b.hair.random() - 1)
		dull, _, _ := b.dull.Process(sample)
		bowed[i] = 0.8*curve(b.begun)*b.starting*b.besideNow*b.raised*dull + sum + 0.14*b.pressure.next(knobs[2]/100)*loud*hiss
	}
	b.bottom.aim(signal.HighPass, 95/size, 0.8, 0)
	b.air.aim(signal.Bell, 220/size, 2.5, 5)
	b.wood.aim(signal.Bell, 480/size, 1.8, 5)
	b.bright.aim(signal.HighShelf, 900, 0.6, 14*knobs[2]/100-7)
	b.dip.aim(signal.Bell, 1200/size, 1.4, -6)
	b.hill.aim(signal.Bell, 2100/size, 1.3, 9)
	b.top.aim(signal.LowPass, 4200/size, 0.7, 0)
	filtered(bowed, &b.bottom, &b.air, &b.wood, &b.bright, &b.dip, &b.hill, &b.top)
	loud := signal.Gain(4.5 - 3*knobs[2]/100)
	for i, sample := range samples {
		wet, dry := even(b.wet.next(knobs[5]))
		samples[i] = dry*sample + wet*soft(b.level.next(loud)*bowed[i])
	}
}

func inDecibels(power float32) float32 { return 3.0103 * signal.Log2(power+1e-12) }

// raise returns how loud strings are to be bowed, in dB: a bow keeps them up.
func raise(decibels, sustain float32) float32 { return decibels + sustain*max(-24-decibels, 0) }

// choose gives every string that rings a bow. The partials of a string are those that no
// lower one has as an overtone.
func (b *bowedStrings) choose(sustain float32, struck bool) {
	var power float32
	for _, v := range b.heard {
		power += v * v / (signal.Stretch / 2)
	}
	if power > b.loud {
		b.loud += 0.3 * (power - b.loud)
	} else {
		b.loud += 0.05 * (power - b.loud)
	}
	own := inDecibels(b.loud)
	b.raised = fromDecibels(raise(own, sustain) - own)
	b.found = b.partials.Found(b.found[:0])
	most := float32(1e-6)
	for _, partial := range b.found {
		if partial.Frequency > 65 && partial.Frequency < 1500 {
			most = max(most, 0.01*partial.Power)
		}
	}
	for i := range b.bows {
		b.bows[i].there = false
	}
	var before, after float32 // the power of the strings and of their bows
	var ready, waiting bool
	for _, partial := range b.found {
		if partial.Power < 0.05*most || partial.Frequency < 65 || partial.Frequency > 1500 || b.overtone(partial) {
			continue
		}
		bow := b.bowFor(partial.Frequency)
		if bow == nil || partial.Power < most && !bow.sure() { // one that is there may go on softly
			continue
		}
		bow.there, bow.power = true, partial.Power
		if bow.least = min(bow.least, bow.power); struck && bow.sure() && bow.power > 1.8*bow.least {
			bow.least, bow.again, bow.fresh, ready = bow.power, true, true, true
		}
		was := bow.sure()
		if bow.heard++; !bow.sure() {
			bow.least, waiting = bow.power, true
		} else if !was {
			bow.drawn, bow.again, bow.fresh, ready = max(bow.drawn, b.begun), true, true, true
		}
		bow.frequency += max(0.01, 0.5/float32(bow.heard)) * (partial.Frequency - bow.frequency)
		bow.step = bow.frequency / Rate
		if bow.sure() {
			own := inDecibels(partial.Power)
			// the bow leaves a string that is hardly heard
			bow.loud = fromDecibels(raise(own, sustain) + 3*min(own+62, 0))
			before += partial.Power
			after += bow.loud * bow.loud
		}
	}
	b.some = b.some || ready
	b.known = b.known || b.some && !waiting
	all := fromDecibels(raise(inDecibels(before), sustain) - inDecibels(after)) // as loud as one string would be
	b.beside = 1
	for i := range b.bows {
		bow := &b.bows[i]
		if !bow.there {
			bow.heard, bow.loud = 0, 0
			continue
		}
		rings := bow.rings(b.heard[:])
		if bow.stopped = rings < 0.5; bow.sure() {
			bow.loud *= min(all, 1) * rings
			b.beside = max(b.beside-0.35*rings, 0.2)
		}
	}
}

// overtone reports whether a partial is one of a string that has a bow. One much louder
// is of another string.
func (b *bowedStrings) overtone(partial signal.Partial) bool {
	for i := range b.bows {
		if bow := &b.bows[i]; bow.there && partial.Power < 4*bow.power {
			ratio := partial.Frequency / bow.frequency
			if whole := float32(int(ratio + 0.5)); whole > 1 && near(ratio, whole, 0.015) {
				return true
			}
		}
	}
	return false
}

// bowFor returns the bow of a string, or one that is free.
func (b *bowedStrings) bowFor(frequency float32) *bow {
	for i := range b.bows {
		if bow := &b.bows[i]; !bow.there && (bow.heard > 0 || bow.now > 1e-3) && near(frequency, bow.frequency, 0.02) {
			return bow
		}
	}
	for i := range b.bows {
		if bow := &b.bows[i]; bow.heard == 0 && bow.now < 1e-3 {
			bow.frequency = frequency
			return bow
		}
	}
	return nil
}
