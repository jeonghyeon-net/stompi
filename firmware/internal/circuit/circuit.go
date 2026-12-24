package circuit

import (
	"embed"
	"math"
	"sync/atomic"
)

const (
	// Volts is what a sample of 1 is at the jack.
	Volts = 1.25
	// Line is how much louder devices for a studio get a guitar, and how much quieter it comes back.
	Line = 7.943

	rate    = 48000
	turns   = 8  // of Newton's method in a step, at most
	brisk   = 5  // turns after which it was no leap
	patient = 16 // in a piece
	calm    = 2  // steps in pieces after a leap
	finer   = 4  // steps in place of one that did not settle, or in which a diode leaps
	stretch = 64 // steps between two pieces of the way to new numbers
	pieces  = 16 // of that way
)

//go:embed *.net
var designs embed.FS

// written is the code of a step, and where in the cells its numbers are.
type written struct {
	step   func(c *Circuit, in float32) float32
	places []uint16
}

var code = map[string]*written{}

// A Circuit is one voice of a design, a netlist: the exact physics of an amplifier or a pedal, in volts.
//
// Whatever is linear is worked out beforehand, for each place of the knobs, into the numbers of a step: the voltage
// at each port of a tube, a transistor or a diode is a sum over the states of capacitors and coils and the flows of
// all ports. A step finds the voltages at which the devices agree with that, by Newton's method, all as distances
// from the state of rest, so that small ones keep their digits. The code of the step is written from the netlist, see
// generate_test.go; without it a circuit plays all the same, but far too slowly for the pedal.
type Circuit struct {
	Late uint64 // steps that did not settle, not even in pieces

	states, past       [64]precise // then those of the small capacitors
	volts, last, flows [32]precise // the flows are of the last step that settled
	moves              [8]precise
	numbers            []precise
	sets               [3][]precise // of a step, of a piece of one, and of a piece of that
	depth, calm        int
	from, heard        float32 // the sample before, as it came and as it went
	area               float32 // that the sound had in the pieces of a step, above a straight line

	triodes     []*triode
	pentodes    []*pentode
	diodes      []*diode
	transistors []*transistor
	charges     []*charge
	fields      []*field
	slews       []*slew
	beyonds     []*beyond
	rails       []*rails

	*network
	*written
	times       int
	rests       [3]*stillness
	slow        *exact
	next, way   []precise
	left, steps int
	turned      atomic.Pointer[[3][]precise]
}

// New returns a circuit at rest. times is how often it steps for each frame.
func New(name string, times int, knobs []float32) *Circuit {
	return build(design(name), code[name], times, knobs)
}

func design(name string) *network {
	text, err := designs.ReadFile(name + ".net")
	if err != nil {
		panic(err)
	}
	return newNetwork(parse(string(text)))
}

func build(network *network, written *written, times int, knobs []float32) *Circuit {
	c := &Circuit{network: network, written: written, times: times}
	for _, unit := range c.units {
		switch d := unit.device.(type) {
		case *triode:
			c.triodes = append(c.triodes, d)
		case *pentode:
			c.pentodes = append(c.pentodes, d)
		case *diode:
			c.diodes = append(c.diodes, d)
		case *transistor:
			c.transistors = append(c.transistors, d)
		case *charge:
			c.charges = append(c.charges, d)
		case *field:
			c.fields = append(c.fields, d)
		case *slew:
			c.slews = append(c.slews, d)
		case *beyond:
			c.beyonds = append(c.beyonds, d)
		case *rails:
			c.rails = append(c.rails, d)
		}
	}
	where := double(knobs)
	if written == nil {
		c.slow = newExact(c.network, float64(rate*times), where)
		return c
	}
	for i := range c.rests {
		c.rests[i] = c.rest(c.pace(i), where)
	}
	c.sets = c.gather(where)
	c.numbers, c.way = c.sets[0], make([]precise, len(c.sets[0]))
	return c
}

func double(values []float32) []float64 {
	out := make([]float64, len(values))
	for i, v := range values {
		out[i] = float64(v)
	}
	return out
}

// pace is how many steps, or pieces of that depth, come in a second.
func (c *Circuit) pace(depth int) float64 {
	return float64(rate*c.times) * math.Pow(finer, float64(depth))
}

func (c *Circuit) gather(knobs []float64) (sets [3][]precise) {
	for i := range sets {
		sets[i] = c.set(c.pace(i), c.rests[i], knobs)
	}
	return sets
}

// set works out the numbers of the step: the voltages and flows at rest, the small capacitors, and the cells that
// the code asks for. The column of ones becomes what keeps the circuit from staying at the rest where it began.
func (c *Circuit) set(rate float64, r *stillness, knobs []float64) []precise {
	n := c.solve(rate, knobs)
	states, ports := len(c.network.states), len(c.ports)
	own := append(append(append([]float64(nil), r.states...), r.volts...), r.output)
	for i, value := range own {
		row := n.row(i)
		for s, v := range r.states {
			row[n.columns-1] += row[s] * v
		}
		for p, v := range r.flows {
			row[n.columns-1] += row[states+p] * v
		}
		row[n.columns-1] -= value
	}
	numbers := make([]precise, 0, 2*ports+len(c.smalls)+len(c.places))
	for _, v := range r.volts {
		numbers = append(numbers, precise(v))
	}
	for _, unit := range c.units {
		var v [3]precise
		copy(v[:], numbers[unit.first:][:unit.ports])
		q := fast(unit.device, v)
		numbers = append(numbers, q[:unit.ports]...)
	}
	for _, small := range c.smalls {
		numbers = append(numbers, precise(2*rate*small.farads))
	}
	for _, place := range c.places {
		numbers = append(numbers, precise(n.cells[place]))
	}
	return numbers
}

// fast is what the code takes for the flows of a device.
func fast(device device, v [3]precise) (q [3]precise) {
	switch d := device.(type) {
	case *triode:
		q[0], q[1], _, _, _ = d.fast(v[0], v[1])
	case *pentode:
		q[0], q[1], q[2], _, _, _, _, _, _ = d.fast(v[0], v[1], v[2])
	case *diode:
		q[0], _ = d.fast(v[0])
	case *transistor:
		q[0], q[1], _, _, _, _ = d.fast(v[0], v[1])
	case *charge:
		q[0], q[1], _, _, _, _ = d.fast(v[0], v[1])
	case *field:
		q[0], q[1], _, _, _, _ = d.fast(v[0], v[1])
	case *slew:
		q[0], _ = d.fast(v[0])
	case *beyond:
		q[0], _ = d.fast(v[0])
	case *rails:
		q[0], _ = d.fast(v[0])
	}
	return q
}

// Turn works out the numbers for another place of the knobs. That takes up to some milliseconds, so it is not for the
// audio loop. Process goes there within 1024 steps.
func (c *Circuit) Turn(knobs []float32) {
	if c.written == nil {
		c.slow.numbers = c.solve(c.slow.rate, double(knobs))
		return
	}
	sets := c.gather(double(knobs))
	c.turned.Store(&sets)
}

// Move sets the conductance of the resistor that moves with this number.
func (c *Circuit) Move(number int, conductance float32) {
	mover := c.movers[number]
	mover.more = float64(conductance) - mover.start
	c.moves[number] = precise(mover.more)
}

// Process plays samples in volts, at times the rate of the pedal.
func (c *Circuit) Process(samples []float32) {
	if c.slow != nil {
		for i, v := range samples {
			samples[i] = float32(c.slow.step(float64(v)))
		}
		return
	}
	for len(samples) > 0 {
		if c.steps == 0 {
			c.glide()
			c.steps = stretch
		}
		some := samples[:min(c.steps, len(samples))]
		for i, v := range some {
			if c.calm > 0 {
				c.calm--
				some[i] = c.again(v)
			} else {
				some[i] = c.step(c, v)
			}
			c.from, c.heard = v, some[i]
			some[i] += c.area
			c.area = 0
		}
		c.steps -= len(some)
		samples = samples[len(some):]
		if last := some[len(some)-1]; last-last != 0 {
			clear(some)
			c.Settle()
		}
	}
}

// again takes a step in pieces, and a piece in smaller ones. It is for one that does not settle, as when a circuit
// leaps from one state to another faster than a step, and for some steps after it, as a long one would overshoot. It is
// also for a step in which a diode or the limit of an amplifier leaps: a corner that falls between two steps comes too
// early or too late, and that folds high notes back into the sound.
func (c *Circuit) again(to float32) (out float32) {
	from, area := c.from, -c.heard*(1-1./finer)/2
	c.depth++
	c.numbers = c.sets[c.depth]
	c.hasten(finer)
	for i := range finer {
		next := from + (to-from)*float32(i+1)/finer
		out = c.step(c, next)
		c.from = next
		if i < finer-1 {
			area += out / finer
		}
	}
	c.hasten(1. / finer)
	c.depth--
	c.numbers = c.sets[c.depth]
	if c.depth == 0 {
		c.area = area - out*(1-1./finer)/2
	}
	return out
}

// bend is how far a voltage is on its way through what bends, both ways. Outside it all is almost straight.
func bend(volts, from, to, back precise) precise {
	return min(max(volts, from), to) + max(min(volts, -back), -to)
}

// hasten takes the states to steps that come so many times as often. A state is what a capacitor conducts in a step
// times its voltage, which grows with the pace, plus its flow, which does not; in the state before the flow was less.
func (c *Circuit) hasten(times precise) {
	for i, now := range c.states {
		volts, flow := (now+c.past[i])/2*times, (now-c.past[i])/2
		c.states[i], c.past[i] = volts+flow, volts-flow
	}
}

// glide goes a piece of the way to new numbers.
func (c *Circuit) glide() {
	if c.left == 0 {
		next := c.turned.Swap(nil)
		if next == nil {
			return
		}
		c.next, c.sets[1], c.sets[2], c.left = next[0], next[1], next[2], pieces
		for i, v := range c.next {
			c.way[i] = (v - c.numbers[i]) / pieces
		}
	}
	if c.left--; c.left == 0 {
		copy(c.numbers, c.next)
		return
	}
	for i, v := range c.way {
		c.numbers[i] += v
	}
}

// Settle takes the circuit back to rest.
func (c *Circuit) Settle() {
	c.states, c.past, c.volts, c.last, c.flows, c.from = [64]precise{}, [64]precise{}, [32]precise{}, [32]precise{}, [32]precise{}, 0
	c.heard, c.area = 0, 0
}

// precise is the number of the step: with 32 bits the noise of an amplification of 100 000 in one loop can be heard, and
// one number at a time 64 bits take no longer.
type precise = float64

func size(x precise) precise { return max(x, -x) }

// limit keeps the junction of a port from leaping.
func (c *Circuit) limit(port int, volts, move precise) precise {
	return c.ports[port].junction.limit(volts, move)
}
