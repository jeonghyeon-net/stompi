package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	register(&Kind{Name: "bucket-chorus", Title: "Analog Chorus", Group: "modulation",
		About: "One dark, seasick voice behind a warm preamp",
		New:   func() Block { return wide(newBucketChorus()) },
		Parameters: []Parameter{
			sweepRate(0.1, 8, 1.3),
			sweepSync,
			percentKnob("depth", "Depth", 0, 70),
			switchKnob("mode", "Mode", 0, "chorus", "vibrato"),
			{Name: "drive", Title: "Preamp", Unit: "dB", Max: 30, Default: 11},
			{Name: "tone", Title: "Tone", Unit: "Hz", Min: 800, Max: 12000, Default: 1800, Log: true},
			spreadKnob(15).with("mode", 0),
		}})
}

// bucketChorus is the chorus of the first pedals: a preamp that colors everything, the
// brighter the harder it is driven,
// and one delay made of a chain of capacitors, which a triangle sweeps with
// nothing left out, so that the lows sway too. The slower its clock, the later
// and the darker the voice: "Practical Modeling of Bucket-Brigade
// Device Circuits", DAFx-10. The more they spread, the more of the
// voice is on the left and the less on the right, down to none and then upside down. As a chorus it leaves
// the lowest notes to the guitar, which would come and go with it.
type bucketChorus struct {
	oscillator oscillator
	knobs      eased
	swing      creep
	even       *steadier
	sides      [2]struct {
		line    *signal.Delay
		over    signal.Twice
		clip    signal.SoftClip
		at      slide
		dark    signal.OnePole
		cut     signal.OnePole
		lows    slide // of the voice that are cut
		in, out signal.StateVariable
		preamp  mixer
		mix     mixer
	}
}

const bucketDelay = 0.0055 * Rate // frames

func newBucketChorus() *bucketChorus {
	chorus := &bucketChorus{oscillator: newOscillator(1.3), even: newSteadier(0.8, 1.35)}
	for s := range chorus.sides {
		chorus.sides[s].line = signal.NewDelay(Rate / 50)
		chorus.sides[s].clip = signal.SoftClip{Up: 1, Down: 0.7}
		chorus.sides[s].cut.Tune(60)
	}
	return chorus
}

func (c *bucketChorus) ProcessStereo(left, right, knobs []float32, context *Context) {
	frequency := sweepTarget(knobs[0], knobs[1], context)
	for len(left) > 0 {
		count := min(len(left), span)
		in := power(left[:count], right[:count])
		phase, smoothed := c.oscillator.span(frequency, count), c.knobs.span(knobs)
		// at most a semitone each way, however fast
		depth := knobs[2] / 100
		swing := c.swing.span(1 + depth*(0.3+0.7*depth)*min(0.0052, 0.014/c.oscillator.frequency.Value)*Rate)
		wave := signal.Triangle(phase)
		wave *= 1.2 - 0.2*wave*wave // a little round at the top
		delay := bucketDelay + swing*wave
		tone := smoothed[5] * bucketDelay / delay
		drive := 1.35 * signal.Exp2(smoothed[4]/6.0206)
		for s, samples := range [2][]float32{left[:count], right[:count]} {
			side := &c.sides[s]
			spread := smoothed[6] / 100 * (1 - smoothed[3])
			side.at.to(delay*(1+spread*(1.2*float32(s)-0.35)), count)
			side.in.Tune(tone, 0.6)
			side.out.Tune(1.3*tone, 0.8)
			side.preamp.to(drive, makeup(drive), count)
			voice, level := 1+spread*(1-3.4*float32(s)), 1.12-0.3*spread
			side.mix.to((1-smoothed[3])*(0.7+spread*(0.9*float32(s)-0.5)), (0.95+0.4*smoothed[3])*voice, count)
			side.lows.to(1-smoothed[3], count)
			side.dark.Tune(min(0.7*smoothed[5]*signal.Exp2(smoothed[4]/9), 20000))
			var doubled [2 * span]float32
			for i, v := range samples {
				samples[i] = v * side.preamp.dry.next()
			}
			side.over.Up(doubled[:], samples)
			for i, v := range doubled[:2*count] {
				doubled[i] = side.clip.Process(v)
			}
			side.over.Down(samples, doubled[:])
			for i, v := range samples {
				v *= side.preamp.wet.next()
				low, _, _ := side.in.Process(v)
				side.line.Write(low)
				low, _, _ = side.out.Process(side.line.Read(side.at.next()))
				lows, _ := side.cut.Process(low)
				v, _ = side.dark.Process(v)
				samples[i] = level * side.mix.next(v, low-side.lows.next()*lows)
			}
		}
		c.even.play(in, left[:count], right[:count])
		left, right = left[count:], right[count:]
	}
}
