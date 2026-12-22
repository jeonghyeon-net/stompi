package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "rotary", Title: "Rotary Speaker", Group: "modulation",
		About: "A horn and a drum turning in a cabinet",
		New:   func() Block { return wide(newRotary()) },
		Params: []Param{
			switchKnob("speed", "Speed", 1, "slow", "fast", "brake"),
			{Name: "slow", Title: "Slow", Unit: "Hz", Min: 0.2, Max: 3, Default: 0.8, Log: true},
			{Name: "fast", Title: "Fast", Unit: "Hz", Min: 3, Max: 12, Default: 6.7, Log: true},
			{Name: "ramp", Title: "Ramp", Unit: "s", Min: 0.1, Max: 8, Default: 1, Log: true},
			{Name: "balance", Title: "Drum / horn", Unit: "%", Min: -100, Max: 100},
			{Name: "distance", Title: "Distance", Unit: "cm", Min: 25, Max: 100, Default: 40, Log: true},
			spreadKnob(50),
			percentKnob("drive", "Drive", 0, 30),
		}})
}

// rotary is a cabinet with a horn for the highs and a drum for the lows,
// which turn in front of two microphones. What faces a microphone is near,
// loud and bright; what turns away is far, late, quiet and dark, and what
// comes nearer is sharp. The drum is heavier, and takes four times as long to
// gain and to lose speed. After J. O. Smith and others, on simulating the
// Doppler effect, DAFx-02.
type rotary struct {
	knobs  eased
	drive  [2]signal.Twice
	gain   [2]mixer // before and after the drive
	split  [2]signal.StateVariable
	rotors [2]struct { // the horn and the drum
		signal.Oscillator
		hz    float32
		sides [2]struct {
			line           *signal.Delay
			low            signal.Allpass
			at, tone, gain slide
		}
	}
}

// arms are how far the mouths of the horn and the drum are from the middle, in cm.
var arms = [2]float32{19, 15}

func newRotary() *rotary {
	t := &rotary{}
	for i := range t.rotors {
		for s := range t.rotors[i].sides {
			t.rotors[i].sides[s].line = signal.NewDelay(64)
		}
	}
	for s := range t.split {
		t.split[s].Tune(800, 0.5)
	}
	return t
}

func (t *rotary) ProcessStereo(l, r, p []float32, _ *Context) {
	for len(l) > 0 {
		n := min(len(l), span)
		k := t.knobs.span(p)
		hz := [3]float32{k[1], k[2], 0}[choice(p[0], 3)]
		drive := signal.Exp2(k[7] / 16)
		level := 0.8 / float32(math.Sqrt(float64(drive)))
		for i := range t.rotors {
			o := &t.rotors[i]
			o.hz += min(1, float32(n)/(Rate*0.4*k[3])*[2]float32{1, 0.25}[i]) * (hz*[2]float32{1, 0.86}[i] - o.hz)
			phase := o.Next(o.hz * float32(n))
			if i == 1 {
				phase = 1 - phase // the drum turns the other way
			}
			loud := min(1, 1+k[4]/100*[2]float32{1, -1}[i])
			arm, far := arms[i], k[5]
			for s := range o.sides {
				side := &o.sides[s]
				facing := signal.Sine(phase + 0.25 + float32(s)*k[6]/200)
				away := float32(math.Sqrt(float64(far*far + arm*arm - 2*far*arm*facing)))
				side.at.to(1+(away-far+arm)*Rate/34300, n)
				side.gain.to(loud*(0.65+(0.2+6/far)*facing)*far/away, n)
				side.tone.to(signal.AllpassGain([2]float32{4500, 1500}[i]*signal.Exp2((0.8+32/far)*facing)), n)
			}
		}
		for s, x := range [2][]float32{l[:n], r[:n]} {
			horn, drum := &t.rotors[0].sides[s], &t.rotors[1].sides[s]
			gain := &t.gain[s]
			gain.to(drive, level, n)
			var doubled [2 * span]float32
			for i := range x {
				x[i] *= gain.dry.next()
			}
			t.drive[s].Up(doubled[:], x)
			for i, v := range doubled[:2*n] {
				doubled[i] = signal.Tanh(v)
			}
			t.drive[s].Down(x, doubled[:])
			for i, v := range x {
				v *= gain.wet.next()
				low, _, high := t.split[s].Process(v)
				horn.line.Write(-high)
				drum.line.Write(low)
				h, d := horn.line.Read(horn.at.next()), drum.line.Read(drum.at.next())
				h = 0.5 * (h + horn.low.Process(h, horn.tone.next()))
				d = 0.5 * (d + drum.low.Process(d, drum.tone.next()))
				x[i] = 1.6*h*horn.gain.next() + d*drum.gain.next()
			}
		}
		l, r = l[n:], r[n:]
	}
}
