package effect

import (
	"math"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "rotary", Title: "Rotary Speaker", Group: "modulation",
		About: "A horn and a drum turning in a cabinet",
		New:   func() Block { return wide(newRotary()) },
		Parameters: []Parameter{
			switchKnob("speed", "Speed", 1, "slow", "fast", "brake"),
			Parameter{Name: "slow", Title: "Slow", Unit: "Hz", Min: 0.2, Max: 3, Default: 0.8, Log: true}.with("speed", 0),
			Parameter{Name: "fast", Title: "Fast", Unit: "Hz", Min: 3, Max: 12, Default: 6.7, Log: true}.with("speed", 1),
			Parameter{Name: "ramp", Title: "Ramp", Unit: "s", Min: 0.1, Max: 8, Default: 1, Log: true}.with("speed", 0, 1),
			{Name: "balance", Title: "Drum / horn", Unit: "%", Min: -100, Max: 100},
			{Name: "distance", Title: "Distance", Unit: "cm", Min: 25, Max: 100, Default: 30, Log: true},
			spreadKnob(35),
			percentKnob("drive", "Drive", 0, 15),
		}})
}

// rotary is a cabinet with a horn for the highs and a drum for the lows,
// which turn in front of two microphones. What faces a microphone is near,
// loud and bright; what turns away is far, late, quiet and dark, and what
// comes nearer is sharp. The farther apart the microphones are, the more each hears of
// what turns away, by way of the wall. The drum is heavier, and takes four times as long to
// gain and to lose speed. The brake lets both come to rest partly turned away, where one
// hears much of the horn by way of the wall. After J. O. Smith and others, on simulating the
// Doppler effect, DAFx-02.
type rotary struct {
	knobs  eased
	drive  [2]signal.Quad
	gain   [2]mixer   // before and after the drive
	power  [2]float32 // there, too
	four   [4 * span]float32
	split  [2]signal.StateVariable
	rotors [2]struct { // the horn and the drum
		signal.Oscillator
		frequency float32
		parked    float32 // from 0 to 1, as the brake holds it
		sides     [2]struct {
			line           *signal.Delay
			low            signal.Allpass
			at, tone, gain slide
			wall, back     slide // the way by the wall, and how loud it is
		}
	}
}

// arms are how far the mouths of the horn and the drum are from the middle, in cm.
var arms = [2]float32{19, 10}

// fronts are how much more of them is heard from the front than from the side at
// 1 cm: from afar one hears the room, too.
var fronts = [2]float32{14, 10}

func newRotary() *rotary {
	rotary := &rotary{}
	rotary.rotors[0].Phase, rotary.rotors[1].Phase = 0.2, 0.2
	for i := range rotary.rotors {
		for s := range rotary.rotors[i].sides {
			rotary.rotors[i].sides[s].line = signal.NewDelay(300)
		}
	}
	for s := range rotary.split {
		rotary.split[s].Tune(800, 0.5)
	}
	return rotary
}

func (t *rotary) ProcessStereo(left, right, knobs []float32, _ *Context) {
	for len(left) > 0 {
		count := min(len(left), span)
		smoothed := t.knobs.span(knobs)
		frequency := [3]float32{smoothed[1], smoothed[2], 0}[choice(knobs[0], 3)]
		push := smoothed[7] / 100
		drive := signal.Gain(36 * float32(math.Pow(float64(push), 0.4)))
		// as loud as it came, however hard one plays
		level := 1.18 * float32(math.Sqrt(float64((t.power[0]+1e-9)/(t.power[1]+1e-9*drive*drive))))
		t.power[0] *= 1 - float32(count)/(0.4*Rate)
		t.power[1] *= 1 - float32(count)/(0.4*Rate)
		for i := range t.rotors {
			rotor := &t.rotors[i]
			to, pace := frequency*[2]float32{1, 0.86}[i], [2]float32{1, 0.25}[i]/(0.4*smoothed[3])
			if choice(knobs[0], 3) == 2 {
				// it comes to rest partly turned away
				pace = [2]float32{2.5, 1.5}[i]
				to = 0.25 * pace * signal.Sine(0.3-rotor.Phase) / 6.2831853
			}
			rotor.parked += min(1, float32(count)/Rate*pace) * (float32(choice(knobs[0], 3)/2) - rotor.parked)
			loud := min(1, 1+smoothed[4]/100*[2]float32{1, -1}[i])
			rotor.frequency += min(1, float32(count)/Rate*pace) * (to - rotor.frequency)
			phase := rotor.Next(rotor.frequency * float32(count))
			if i == 1 {
				phase = 1 - phase // the drum turns the other way
			}
			arm, far := arms[i], smoothed[5]
			var late float32
			for s := range rotor.sides {
				side := &rotor.sides[s]
				facing := signal.Sine(phase + 0.25 + float32(s)*smoothed[6]/200)
				away := float32(math.Sqrt(float64(far*far + arm*arm - 2*far*arm*facing)))
				// as late on both sides, or they would cancel through one amp
				if s == 0 {
					late = 1 + (away-far+arms[0])*Rate/34300
				}
				side.at.to(late, count)
				side.wall.to(230+arm*facing*Rate/34300, count)
				behind := 0.5 - 0.5*facing
				still := behind * rotor.parked // is as loud as what turns
				side.back.to(loud*(0.0073*smoothed[6]*(1+0.011*smoothed[6])*behind+1.5*still), count)
				side.gain.to(loud*(1+1.07*still)*min(far/25-0.2, 1)*max(1-fronts[i]/far*(1-facing), 0.04)*far/away, count)
				side.tone.to(signal.AllpassGain([2]float32{5000, 2500}[i]*signal.Exp2((0.8+32/far)*facing)), count)
			}
		}
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			horn, drum := &t.rotors[0].sides[s], &t.rotors[1].sides[s]
			gain := &t.gain[s]
			gain.to(drive, level, count)
			for i, v := range samples {
				t.power[0] += v * v
				samples[i] = v * gain.dry.next()
			}
			four := t.four[:4*count]
			t.drive[s].Up(four, samples)
			for i, v := range four {
				four[i] = signal.Tanh(v)
			}
			t.drive[s].Down(samples, four)
			for i, v := range samples {
				t.power[1] += v * v
				v *= gain.wet.next()
				low, _, high := t.split[s].Process(v)
				horn.line.Write(-high)
				drum.line.Write(low)
				h, d := horn.line.Read(horn.at.next()), drum.line.Read(drum.at.next())
				h = 0.5 * (h + horn.low.Process(h, horn.tone.next()))
				d = 0.5 * (d + drum.low.Process(d, drum.tone.next()))
				samples[i] = 1.2*(h*horn.gain.next()+horn.back.next()*horn.line.Read(horn.wall.next())) + d*drum.gain.next()
			}
		}
		left, right = left[count:], right[count:]
	}
}
