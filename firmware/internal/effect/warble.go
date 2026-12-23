package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "warble", Title: "Worn Tape", Group: "modulation",
		About: "A tired tape machine that drops out",
		New:   func() Block { return wide(newWarble()) },
		Parameters: []Parameter{
			sweepRate(0.1, 4, 1.3),
			sweepSync,
			percentKnob("wow", "Wow", 0, 50),
			percentKnob("flutter", "Flutter", 0, 40),
			percentKnob("drops", "Dropouts", 0, 60),
			percentKnob("age", "Age", 0, 70),
			spreadKnob(0),
		}})
}

// warble is a tape or a record that has been played too often: the hole is off
// its middle, which makes a slow wow; the capstan flutters; now and then the
// sound drops out for a moment; and age has taken the highs and the lows. It
// adds no hiss. Spread turns the head askew: the tracks part, and the highs of each go
// hollow.
type warble struct {
	oscillator oscillator
	flutter    [2]signal.Oscillator
	knobs      eased
	dice       dice
	sides      [2]struct {
		line              *signal.Delay
		wander, drop, dip float32
		calm              float32 // the wander without its grain
		at, level         slide
		skew              slide // of the head, in frames
		wait              int   // frames to the next change of a drop
		tint              tint
	}
}

func newWarble() *warble {
	warble := &warble{oscillator: newOscillator(1.3)}
	for s := range warble.sides {
		warble.sides[s].line = signal.NewDelay(Rate / 20)
	}
	return warble
}

func (w *warble) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		phase, smoothed := w.oscillator.span(frequency, count), w.knobs.span(knobs)
		first, second := w.flutter[0].Next(6.3*float32(count)), w.flutter[1].Next(9.7*float32(count))
		// at most a semitone, whatever the rate
		wow := (smoothed[2]/100 + beyond(smoothed[2]/100, 0.3)) * min(0.007, 0.0065/w.oscillator.frequency.Value) * Rate
		flutter := smoothed[3] / 100 * 0.0012 * Rate
		age := smoothed[5] / 100
		slack := Rate * float32(math.Sqrt(float64(1.3/w.oscillator.frequency.Value))) // a slow tape drops out for longer
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &w.sides[s]
			turn := float32(s) * smoothed[6] / 200
			side.wander += 0.004 * (w.dice.next() - side.wander)
			side.calm += 0.02 * (side.wander - side.calm)
			wander, dip := side.calm, side.dip
			if s == 1 {
				wander = blend(w.sides[0].calm, wander, smoothed[6]/100)
				dip = blend(w.sides[0].dip, dip, smoothed[6]/100)
			}
			side.at.to(2+wow*(1+signal.Sine(phase+turn))+
				flutter*(1.8+signal.Sine(first+turn)+0.6*signal.Sine(second-turn)+7*wander), count)
			side.skew.to((smoothed[6]/100)*(30+15*wander), count)
			if side.wait -= count; side.wait <= 0 {
				// a while of sound, then a shorter one of less
				v := 0.5 + 0.5*w.dice.next()
				if side.drop == 0 {
					side.drop, side.wait = 0.7+0.3*v, int((0.05+0.2*v)*slack)
				} else {
					side.drop, side.wait = 0, int((0.05+0.35*v)*slack)
				}
			}
			side.dip += 0.025 * (side.drop*smoothed[4]/100 - side.dip)
			side.level.to((1.2+0.8*age+0.003*smoothed[4])*(1-dip)*(1-0.003*smoothed[3]*(1+signal.Sine(first+turn+0.25))), count)
			side.tint.tune(20*signal.Exp2(3.8*age), 18000*signal.Exp2(-3.9*age-4*dip-0.01*smoothed[2]*(1+signal.Sine(phase+turn+0.25))))
			for i, v := range samples {
				side.line.Write(v)
				at, skew := side.at.next(), side.skew.next()
				v = side.line.Read(at)
				if skew > 0.01 {
					v = 0.5 * (v + side.line.Read(at+skew))
				}
				samples[i] = side.tint.process(v) * side.level.next()
			}
		}
		left, right = left[count:], right[count:]
	}
}
