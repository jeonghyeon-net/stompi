package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

// sweeping is a phaser whose notches anything may move: see
// phaser.
type sweeping struct {
	gain, feedback slide
	mix            mixer
	chain          [8]signal.Allpass
	stages         crossfade
	block          signal.OffsetBlocker
	last           float32
}

func newSweeping(stages int) sweeping { return sweeping{stages: newCrossfade(float32(stages))} }

// aim moves the notches around a frequency, in octaves above 1 Hz, with a
// feedback from -1 to 1 and a mix from 0 to 0.5.
func (n *sweeping) aim(octave, feedback, mix float32, count int) {
	n.gain.to(signal.AllpassGain(min(signal.Exp2(octave), 20000)), count)
	n.feedback.to(feedback, count)
	level := 1.1 * combLevel(mix, 0.8*feedback)
	if feedback < 0 { // the peaks lie where a guitar is loudest
		level *= 1 - 0.3*feedback*feedback*feedback*feedback
	}
	level = blend(1, level, min(2*mix, 1)) // the guitar itself without a mix
	n.mix.to(level*(1-mix), level*mix, count)
}

func (n *sweeping) process(samples []float32) {
	from, to := n.stages.from-1, n.stages.to-1
	chain := n.chain[:max(from, to)+1]
	gains, feedback := n.gain, n.feedback // copies are quicker
	for i, v := range samples {
		gain := gains.next()
		output := v + feedback.next()*signal.Tanh(n.block.Process(n.last))
		if from == to {
			for j := range chain {
				output = chain[j].Process(output, gain)
			}
			n.last = output
			samples[i] = n.mix.next(v, output)
			continue
		}
		var first, second float32
		for j := range chain {
			output = chain[j].Process(output, gain)
			if j == from {
				first = output
			}
			if j == to {
				second = output
			}
		}
		n.last = blend(first, second, n.stages.next())
		samples[i] = n.mix.next(v, n.last)
	}
	n.gain, n.feedback = gains, feedback
}
