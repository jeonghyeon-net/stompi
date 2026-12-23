package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("swarm", "Swarm", "Tape heads that pile up into a haze", -1.7, newSwarm,
		Parameter{Name: "time", Title: "Time", Unit: "ms", Min: 80, Max: 1500, Default: 600, Log: true},
		sweepSync,
		switchKnob("heads", "Heads", 1, "even", "uneven", "near", "far"),
		Parameter{Name: "feedback", Title: "Repeats", Unit: "%", Max: 95, Default: 65},
		percentKnob("smear", "Smear", 0, 25),
		percentKnob("wobble", "Wobble", 0, 45),
		lowKnob(200), highKnob(12000, 3200), mixKnob(60))
}

// swarm is a tape with four playing heads, spread over both sides, whose
// repeats go through a diffuser: from single echoes that dance to a wash that
// thickens each time round.
type swarm struct {
	tape  [2]*signal.Ring
	smear *diffuser
	time  float32 // frames, gliding as a tape does
	at    [2][4]float32
	sweep [2]float32
	dull  [2]float32
}

// swarmHeads are the places of the heads, as parts of the time.
var swarmHeads = [][4]float32{{0.25, 0.5, 0.75, 1}, {0.146, 0.382, 0.618, 1}, {0.09, 0.17, 0.29, 1}, {0.67, 0.78, 0.89, 1}}

func newSwarm() space {
	return &swarm{tape: [2]*signal.Ring{signal.NewRing(1.6 * Rate), signal.NewRing(1.6 * Rate)}, smear: newDiffuser(83)}
}

// color is that of worn tape.
func (s *swarm) color() [2]signal.Curve {
	return [2]signal.Curve{signal.LowShelf.At(350, 0.7, -5), signal.Bell.At(900, 1, 6)}
}

func (s *swarm) play(left, right, knobs []float32, context *Context) {
	count := len(left)
	seconds := knobs[0] / 1000
	if note := Seconds(knobs[1], context); note > 0 {
		for seconds = note; seconds > 1.5; {
			seconds /= 2
		}
	}
	if s.time == 0 {
		s.time = seconds * Rate
	}
	fastest := 0.4 * float32(count)
	s.time += min(max(0.01*(seconds*Rate-s.time), -fastest), fastest)
	s.sweep[0] = cycle(s.sweep[0], 0.6*float32(count)/Rate)
	s.sweep[1] = cycle(s.sweep[1], 5.3*float32(count)/Rate)
	deep := knobs[5] * knobs[5] / 10000 * 1.6 * Rate

	var first, second, back, sharp [slab]float32
	out := [2][]float32{first[:count], second[:count]}
	pace := smoothing(4500)
	for side, samples := range [2][]float32{left, right} {
		loop := back[:count]
		for index, part := range swarmHeads[choice(knobs[2], 4)] {
			move := 0.008*(1+signal.Sine(s.sweep[0]+0.21*float32(index)+0.4*float32(side))) + 0.0003*(1+signal.Sine(s.sweep[1]+0.3*float32(index)))
			to := part*s.time + deep*move
			from := s.at[side][index]
			// a switched head glides to its place too
			if from == 0 {
				from = to
			}
			to = from + min(max(to-from, -fastest), fastest)
			s.at[side][index] = to
			s.tape[side].Read(loop, from-float32(count), to-float32(count))
			// the heads take sides in turns
			gain := float32(1.3)
			if (index+side)&1 == 1 {
				gain = 0.4
			}
			for i, v := range loop {
				out[side][i] += gain * v
			}
		}
		more := again(knobs[3]/95, s.time, 15)
		dull := s.dull[side]
		for i, v := range loop {
			dull += pace * (v - dull)
			samples[i] = signal.Tanh(samples[i] + more*dull)
		}
		s.dull[side] = dull
	}
	// the echoes themselves stay on time, whatever comes behind them
	copy(back[:count], left)
	copy(sharp[:count], right)
	s.smear.play(left, right, 0.7, 15)
	smear := knobs[4] / 100
	for i := range left {
		left[i] = blend(back[i], left[i], smear)
		right[i] = blend(sharp[i], right[i], smear)
	}
	s.tape[0].Write(left)
	s.tape[1].Write(right)
	copy(left, out[0])
	copy(right, out[1])
}
