package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "bowed-strings", Title: "Bowed Strings", Group: "filter",
		About: "Draws a bow over your strings, like a cello",
		New:   func() Block { return newBowedStrings() },
		Parameters: []Parameter{
			timeKnob("attack", "Attack", 20, 1500, 110),
			percentKnob("sustain", "Sustain", 0, 75),
			percentKnob("pressure", "Pressure", 0, 50),
			percentKnob("vibrato", "Vibrato", 0, 40),
			{Name: "size", Title: "Size", Unit: "%", Min: 50, Max: 200, Default: 100, Log: true},
			percentKnob("mix", "Mix", 0, 100),
		}})
}

// bowedStrings hides the pick behind the slow start of a bow, holds what follows at
// one level, and bends it towards the saw that a bow makes of a string, which jumps
// back once in every wave. The player's hand starts to shake a while later. The body
// has the air and wood resonances, the dip and the hill of a violin, J. Woodhouse,
// "The acoustics of the violin: a review" (2014), some way down to a cello.
type bowedStrings struct {
	struck                       struck
	peak                         float32 // dB
	falling                      bool    // from the bow before
	drawn, held                  float32 // how far the bow is, and the gain in dB
	phase, shaking               float32
	line                         *signal.Delay
	pressure, shake, level, wet  ease
	oversampled                  signal.Twice
	air, wood, bright, dip, hill section
	bottom, top                  section
	bowed                        [MaxFrames]float32
	doubled                      [2 * MaxFrames]float32
}

func newBowedStrings() *bowedStrings {
	return &bowedStrings{struck: newStruck(), line: signal.NewDelay(Rate / 50), peak: -120}
}

func (b *bowedStrings) Process(samples, knobs []float32, _ *Context) {
	bowed := b.bowed[:len(samples)]
	rise, fall, release, smooth := 1000/(knobs[0]*Rate), pace(0.5), pace(60), pace(8)
	size := knobs[4] / 100
	for i, sample := range samples {
		since := b.struck.next(sample)
		if since == 0 {
			b.falling = true
		}
		if b.falling {
			if b.drawn -= fall * b.drawn; b.drawn < 0.001 {
				b.falling = false
			}
		} else {
			b.drawn = min(b.drawn+rise, 1)
		}
		now := ride(&b.peak, max(sample, -sample), release)
		// all as loud as a note that is played hard, but for the noise
		b.held += smooth * (min(knobs[1]/100*(-16-now), 30)*awake(now) - b.held)
		// a hand shakes about 5.5 times a second, and not at once
		if b.phase += 5.5 / Rate; b.phase >= 1 {
			b.phase--
		}
		later := min(max(float32(since)/Rate-0.15, 0)/0.4, 1)
		b.shaking += smooth * (later - b.shaking)
		depth := b.shake.next(knobs[3]/100) * b.shaking * 0.0009 * Rate // half a semitone at most
		b.line.Write(sample)
		bowed[i] = curve(b.drawn) * fromDecibels(b.held) * b.line.Read(Rate/500+depth*(1+signal.Sine(b.phase)))
	}
	doubled := b.doubled[:2*len(samples)]
	b.oversampled.Up(doubled, bowed)
	for i, sample := range doubled {
		drive := signal.Exp2(3.5*b.pressure.next(knobs[2]/100) - 1)
		doubled[i] = glow(drive*sample) / (0.3 + 1.1*drive)
	}
	b.oversampled.Down(bowed, doubled)
	b.bottom.aim(signal.HighPass, 95/size, 0.8, 0)
	b.air.aim(signal.Bell, 220/size, 2.5, 5)
	b.wood.aim(signal.Bell, 480/size, 1.8, 5)
	b.bright.aim(signal.HighShelf, 900, 0.6, 14*knobs[2]/100-2)
	b.dip.aim(signal.Bell, 1200/size, 1.4, -6)
	b.hill.aim(signal.Bell, 2100/size, 1.3, 9)
	b.top.aim(signal.LowPass, 4200/size, 0.7, 0)
	filtered(bowed, &b.bottom, &b.air, &b.wood, &b.bright, &b.dip, &b.hill, &b.top)
	loud := 0.6 * signal.Gain(3-6*knobs[2]/100)
	for i, sample := range samples {
		wet, dry := even(b.wet.next(knobs[5]))
		samples[i] = dry*sample + wet*soft(b.level.next(loud)*bowed[i])
	}
}
