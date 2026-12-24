package circuit

import (
	"math"
	"slices"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// Machine is a tape with the head that records on it, at the bias where the third harmonic is least.
type Machine struct {
	Full  float32 // volts that would fill the tape; the third harmonic is 3 % at 0.6 of them
	Noise float32 // volts, 0 for none
	// Losses are the depths in meters that make short waves quiet, each as a pole at the speed
	// over the depth: that of the coating, then that of the gaps and of the way to the head.
	Losses [2]float32
}

// losses are those of a particle model of a coating of 11 micrometers, which agrees with a
// maker's data sheet, for waves of 14 to 600 micrometers.
var losses = [2]float32{28.1e-6, 2.79e-6}

// Tape is a machine whose heads stand along the tape. A block begins with Roll, and then it is
// recorded and played in either order, as signal.Track says.
type Tape struct {
	machine Machine
	track   *signal.Track
	heads   []head
	twice   signal.Twice
	loss    [2]loss
	noise   noise
	apart   [2 * 64]float32
}

type head struct {
	signal.Head
	lift loss
}

// NewTape makes a tape that runs at a speed in meters a second and never slower than another,
// with heads so many meters behind the one that records.
func NewTape(machine Machine, slowest, speed float32, meters ...float32) *Tape {
	if machine.Losses == [2]float32{} {
		machine.Losses = losses
	}
	tape := &Tape{machine: machine, heads: make([]head, len(meters)), noise: 1}
	far := float32(0)
	for i, distance := range meters {
		tape.heads[i].Distance = distance
		far = max(far, distance)
	}
	tape.track = signal.NewClocked(far/slowest, speed)
	return tape
}

// Roll begins a block with the speed of each frame.
func (t *Tape) Roll(speed []float32) { t.track.Roll(speed) }

// Play leaves what a head hears that dirt or a crease lifts so many meters off the tape.
func (t *Tape) Play(out []float32, which int, lifted float32) {
	head := &t.heads[which]
	head.Play(t.track, out)
	if lifted > 0 { // a wave loses 8.7 decibels where it is 6.3 times as long as the way
		head.lift.tune(t.track.Speed(0), lifted*(1/0.35))
		head.lift.pass(out)
	}
}

// Record puts the block on the tape, and leaves in it what Magnetize does.
func (t *Tape) Record(samples []float32) {
	t.Magnetize(samples)
	t.track.Write(samples, late)
}

// Magnetize makes of a block what stays of it on the tape, for a sound that needs no delay. The
// losses of playing are in it too: they follow the length of a wave on the tape, which stays when
// the tape is played at another speed.
func (t *Tape) Magnetize(samples []float32) {
	heal(samples)
	t.noise.add(samples, t.machine.Noise)
	part := 1 / (t.machine.Full * t.machine.Full)
	for block := range blocks(samples) {
		apart := t.apart[:2*len(block)]
		t.twice.Up(apart, block)
		for i, v := range apart {
			u := v * v * part
			root := float32(math.Sqrt(float64(1 + u*(1.489+u*1.803))))
			apart[i] = v / float32(math.Sqrt(float64(root)))
		}
		t.twice.Down(block, apart)
	}
	at := 0
	for block := range slices.Chunk(samples, stride) {
		for i := range t.loss {
			t.loss[i].tune(t.track.Speed(at), t.machine.Losses[i])
			t.loss[i].pass(block)
		}
		at += len(block)
	}
}

// loss is a low pass of one pole. A zero makes it right at a quarter of the rate as well.
type loss struct{ gain, past, before, state float32 }

func (l *loss) tune(speed, depth float32) {
	corner := float64(speed / (depth * signal.Rate))
	gain := -math.Expm1(-corner)
	quarter := corner / math.Hypot(corner, math.Pi/2) / gain
	l.gain = float32(gain)
	l.past = float32(0.5 - 0.5*math.Sqrt(max(0, 2*quarter*quarter*(1+(1-gain)*(1-gain))-1)))
}

func (l *loss) pass(samples []float32) {
	before, state := l.before, l.state
	for i, v := range samples {
		state += l.gain * (v + l.past*(before-v) - state)
		before = v
		samples[i] = state
	}
	l.before, l.state = before, state
}

// Turn is a part of a machine that turns so many times a second and moves the speed by a part of it.
type Turn struct{ Hertz, Part float32 }

// Reel are the turning parts of a measured machine for the living room, half a century old.
var Reel = []Turn{{0.54, 3.8e-4}, {2.59, 5.2e-4}, {4.59, 2.9e-4}, {7.76, 1.36e-3}, {10.7, 2.6e-4}}

// Drift is what a machine does to its speed.
type Drift struct {
	turns  []Turn
	phases []signal.Oscillator
	chance float32
	noise  noise
	wander [2]float32
	now    float32
	step   float32
	left   int
}

// NewDrift makes the drift of turning parts and of chance, which moves the speed by a part of it
// about once a second. Two drifts with different seeds wander apart.
func NewDrift(turns []Turn, chance float32, seed uint32) *Drift {
	drift := &Drift{turns: turns, phases: make([]signal.Oscillator, len(turns)), chance: chance, noise: noise(seed)}
	for i := range drift.phases {
		drift.phases[i].Phase = 0.5 * (1 + drift.noise.next())
	}
	return drift
}

const (
	slow   = 4  // hertz below which a movement is heard as wow and not as flutter
	stride = 16 // frames between two values of the drift and of the losses
)

// Process moves the speeds by so many times what the machine does.
func (d *Drift) Process(speed []float32, wow, flutter float32) {
	for i := range speed {
		if d.left == 0 {
			// Noise below half a hertz has the size of chance after this gain.
			const pace, gain = 2 * math.Pi * 0.5 * stride / signal.Rate, 62
			d.wander[0] += pace * (d.noise.next() - d.wander[0])
			d.wander[1] += pace * (d.wander[0] - d.wander[1])
			to := wow * d.chance * gain * d.wander[1]
			for j, turn := range d.turns {
				much := flutter
				if turn.Hertz < slow {
					much = wow
				}
				to += much * turn.Part * signal.Sine(d.phases[j].Next(turn.Hertz*stride))
			}
			d.step, d.left = (to-d.now)/stride, stride
		}
		d.now += d.step
		d.left--
		speed[i] *= max(0.1, 1+d.now)
	}
}
