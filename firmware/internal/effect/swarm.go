package effect

import "github.com/jeonghyeon-net/stompi/firmware/internal/signal"

func init() {
	registerSpace("swarm", "Swarm", "Tape heads that pile up into a haze", newSwarm,
		Param{Name: "time", Title: "Time", Unit: "ms", Min: 80, Max: 1500, Default: 700, Log: true},
		sweepSync,
		switchKnob("heads", "Heads", 0, "even", "uneven", "near", "far"),
		Param{Name: "feedback", Title: "Repeats", Unit: "%", Max: 95, Default: 50},
		percentKnob("smear", "Smear", 0, 45),
		percentKnob("wobble", "Wobble", 0, 30),
		lowKnob(120), highKnob(5000), mixKnob(50))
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
	swirl swirl
	dull  [2]float32
}

// swarmHeads are the places of the heads, as parts of the time.
var swarmHeads = [][4]float32{{0.25, 0.5, 0.75, 1}, {0.146, 0.382, 0.618, 1}, {0.09, 0.17, 0.29, 1}, {0.67, 0.78, 0.89, 1}}

func newSwarm() space {
	return &swarm{tape: [2]*signal.Ring{signal.NewRing(1.6 * Rate), signal.NewRing(1.6 * Rate)}, smear: newDiffuser(83)}
}

func (s *swarm) play(l, r, p []float32, c *Context) {
	n := len(l)
	seconds := p[0] / 1000
	if note := Seconds(p[1], c); note > 0 {
		for seconds = note; seconds > 1.5; {
			seconds /= 2
		}
	}
	if s.time == 0 {
		s.time = seconds * Rate
	}
	fastest := 0.4 * float32(n)
	s.time += min(max(0.01*(seconds*Rate-s.time), -fastest), fastest)
	s.sweep[0] = cycle(s.sweep[0], 0.6*float32(n)/Rate)
	s.sweep[1] = cycle(s.sweep[1], 5.3*float32(n)/Rate)
	deep := p[5] * p[5] / 10000 * Rate

	var a, b, back, sharp [slab]float32
	out := [2][]float32{a[:n], b[:n]}
	k := smoothing(4500)
	for side, x := range [2][]float32{l, r} {
		loop := back[:n]
		for h, part := range swarmHeads[choice(p[2], 4)] {
			move := 0.008*(1+signal.Sine(s.sweep[0]+0.21*float32(h)+0.4*float32(side))) + 0.0003*(1+signal.Sine(s.sweep[1]+0.3*float32(h)))
			to := part*s.time + deep*move
			from := s.at[side][h]
			// a switched head glides to its place too
			if from == 0 {
				from = to
			}
			to = from + min(max(to-from, -fastest), fastest)
			s.at[side][h] = to
			s.tape[side].Read(loop, from-float32(n), to-float32(n))
			// the heads take sides in turns
			gain := float32(1.3)
			if (h+side)&1 == 1 {
				gain = 0.4
			}
			for i, v := range loop {
				out[side][i] += gain * v
			}
		}
		again := min(p[3]/100, pass(s.time, 15))
		dull := s.dull[side]
		for i, v := range loop {
			dull += k * (v - dull)
			x[i] = signal.Tanh(x[i] + again*dull)
		}
		s.dull[side] = dull
	}
	// the echoes themselves stay on time, whatever comes behind them
	copy(back[:n], l)
	copy(sharp[:n], r)
	s.smear.play(l, r, 0.7)
	smear := p[4] / 100
	for i := range l {
		l[i] = blend(back[i], l[i], smear)
		r[i] = blend(sharp[i], r[i], smear)
	}
	s.tape[0].Write(l)
	s.tape[1].Write(r)
	copy(l, out[0])
	copy(r, out[1])
	s.swirl.play(l, r, p[5]*p[5]/10000, 0.8)
}
