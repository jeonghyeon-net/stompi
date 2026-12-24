package circuit

import (
	"math"
	"sync"
)

// A device is a part that bends. It has ports: exact gives what flows through each, and how that rises with each
// voltage, a row for each port.
type device interface {
	exact(volts, flows, slopes []float64)
}

// How far a port may go in one turn of Newton's method, and how small the last move has to be: volts, and a share of the
// port's own. What bends sharply near 0 is almost straight further out, and there each turn more would be for nothing.
type kind struct {
	limit         string
	enough, share float64
}

var (
	gridPort  = kind{"limitGrid", 0.02, 0.015}
	platePort = kind{"limitPlate", 1, 0.02}
	kneePort  = kind{"limitKnee", 1, 0.12}
	freePort  = kind{enough: 0.04}
)

// limitGrid lets a grid go down at will, but up only little by little: there its flow and that of the plate rise steeply.
func limitGrid(volts, move precise) precise { return min(move, max(2, -volts/2)) }

// limitPlate keeps a plate from leaping through the bend near its cathode.
func limitPlate(volts, move precise) precise { return max(move, min(-20, -.75*volts)) }

// limitKnee has the plate of a pentode, which below its cathode conducts nothing, come to its knee from there: that is
// a bend from under which the steps always end. A coil brings it there each time that the other tube takes all.
func limitKnee(volts, move precise) precise {
	if next := volts + move; volts <= 0 && next > 1 || volts > 1 && next < 1 {
		return 1 - volts
	}
	return move
}

func soft(x float64) float64 {
	if x > 40 {
		return x
	}
	return math.Log1p(math.Exp(x))
}

func rise(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// A curve is a function of one variable as parabolas; outside it goes on straight.
type curve struct {
	low, scale precise
	pieces     [512][3]precise
}

// curves are there once for all circuits, so that the pedal's first memory holds those of a big amplifier.
var curves sync.Map

// curveOf is newCurve for a function that what tells from others.
func curveOf(what [3]float64, low, high float64, f func(float64) float64) *curve {
	key := [5]float64{what[0], what[1], what[2], low, high}
	if known, ok := curves.Load(key); ok {
		return known.(*curve)
	}
	known, _ := curves.LoadOrStore(key, newCurve(low, high, f))
	return known.(*curve)
}

func newCurve(low, high float64, f func(float64) float64) *curve {
	c := &curve{low: precise(low), scale: precise(float64(len(curve{}.pieces)) / (high - low))}
	step := (high - low) / float64(len(c.pieces))
	for i := range c.pieces {
		x := low + step*float64(i)
		a, middle, b := f(x), f(x+step/2), f(x+step)
		c.pieces[i] = [3]precise{precise(a), precise(4*middle - 3*a - b), precise(2*a + 2*b - 4*middle)}
	}
	return c
}

func (c *curve) at(x precise) (value, slope precise) {
	x = (x - c.low) * c.scale
	i := max(0, min(int32(x), int32(len(c.pieces)-1)))
	p := &c.pieces[i]
	x -= precise(i)
	inside := max(0, min(x, 1))
	slope = p[1] + 2*inside*p[2]
	return p[0] + inside*(p[1]+inside*p[2]) + (x-inside)*slope, slope * c.scale
}

var softCurve = newCurve(-24, 40, soft)

func root(x precise) precise { return precise(math.Sqrt(float64(x))) }

// exponential is e to the x, within 3e-10 and without a leap anywhere.
func exponential(x precise) precise {
	x = max(-120, min(x*math.Log2E, 120))
	i := int32(x + 200.5)
	f := x - precise(i-200)
	p := 1 + f*(.693147180560+f*(.240226506959+f*(.0555041086648+f*(.00961812910763+f*(.00133335581464+f*(.000154035303934+f*(.0000152527338040+f*.00000132154867901)))))))
	return p * precise(math.Float64frombits(uint64(i-200+1023)<<52))
}

// powers is a power of the square of a root.
func powers(power float64) *curve {
	return curveOf([3]float64{power}, 0, 1, func(root float64) float64 { return math.Pow(root, 2*power) })
}

// grid is what flows into a grid above its cathode.
type grid struct{ ohms, bend, offset float64 }

func (g grid) exact(volts float64) (flow, slope float64) {
	x := (volts - g.offset) / g.bend
	return g.bend * soft(x) / g.ohms, rise(x) / g.ohms
}

func (g grid) curve() *curve {
	return curveOf([3]float64{g.ohms, g.bend, g.offset}, -1, 7, func(volts float64) float64 { flow, _ := g.exact(volts); return flow })
}

// A triode after Koren. Its ports are grid and plate, both to the cathode.
type triode struct {
	mu, power, divide, bend, knee float64
	grid
	single        [6]precise
	powers, grids *curve
}

func newTriode(p *part) *triode {
	v := p.values
	t := &triode{mu: v[0], power: v[1], divide: v[2], bend: v[3], knee: v[4], grid: grid{p.value(5, 2000), p.value(6, .05), p.value(7, 0)}}
	t.single = [6]precise{precise(t.knee), precise(t.bend), precise(1 / t.mu), precise(1 / (24 * t.bend)), precise(t.power), precise(2 * math.Pow(24, t.power) / t.divide)}
	t.powers = powers(t.power)
	t.grids = t.curve()
	return t
}

func (t *triode) exact(volts, flows, slopes []float64) {
	g, p := volts[0], max(volts[1], 1e-3)
	flows[0], slopes[0] = t.grid.exact(g)
	d := 1 / math.Sqrt(t.knee+p*p)
	x := t.bend * (1/t.mu + g*d)
	s, r := soft(x), rise(x)
	e := p / t.bend * s
	flow := 2 * math.Pow(e, t.power) / t.divide
	by := t.power * flow / max(e, 1e-12)
	flows[1], slopes[1], slopes[2], slopes[3] = flow, 0, by*p*r*d, by*(s/t.bend-p*p*r*g*d*d*d)+1e-10
}

func (t *triode) fast(g, p precise) (gridFlow, flow, byGrid, throughGrid, through precise) {
	if g > -1 {
		gridFlow, byGrid = t.grids.at(g)
	}
	k := &t.single
	p = max(p, 1e-3)
	d := 1 / root(k[0]+p*p)
	s, r := softCurve.at(k[1] * (k[2] + g*d))
	s = max(s, 1e-12)
	flow, _ = t.powers.at(root(p * s * k[3]))
	flow = max(flow*k[5], 0)
	by := k[4] * flow / max(p*s, 1e-9)
	x := p * r * d * k[1]
	return gridFlow, flow, byGrid, by * x, by*(s-x*g*p*d*d) + 1e-10
}

// A pentode after Koren. Its ports are grid, screen and plate, all to the cathode.
type pentode struct {
	mu, power, divide, divideScreen, bend, knee float64
	grid
	single               [8]precise
	powers, knees, grids *curve
}

func newPentode(p *part) *pentode {
	v := p.values
	t := &pentode{mu: v[0], power: v[1], divide: v[2], divideScreen: v[3], bend: v[4], knee: v[5], grid: grid{p.value(6, 1000), p.value(7, .05), p.value(8, 0)}}
	t.single = [8]precise{precise(t.bend), precise(1 / t.mu), precise(1 / (100 * t.bend)), precise(t.power), precise(t.knee / t.divide), precise(t.knee * t.knee), precise(2 * math.Pow(100, t.power)), precise(math.Pow(100, t.power) / t.divideScreen)}
	t.powers = powers(t.power)
	t.knees = curveOf([3]float64{t.knee, t.divide}, 0, 1, func(root float64) float64 { return math.Atan(root*root*1000/t.knee) / t.divide })
	t.grids = t.curve()
	return t
}

func (t *pentode) exact(volts, flows, slopes []float64) {
	g, s, p := volts[0], max(volts[1], 1e-3), volts[2]
	clear(slopes)
	flows[0], slopes[0] = t.grid.exact(g)
	x := t.bend * (1/t.mu + g/s)
	e := s / t.bend * soft(x)
	c := 2 * math.Pow(e, t.power) / t.divide
	by := t.power * c / max(e, 1e-12)
	k, kneeSlope := 0.0, 0.0
	if p > 0 {
		k, kneeSlope = math.Atan(p/t.knee), t.knee/(t.knee*t.knee+p*p)
	}
	flows[2], slopes[6], slopes[7], slopes[8] = c*k, by*rise(x)*k, by*(soft(x)/t.bend-rise(x)*g/s)*k, c*kneeSlope+1e-10
	flows[1], slopes[4] = 0, 1e-10
	if o := g + s/t.mu; o > 0 {
		flows[1] = math.Pow(o, t.power) / t.divideScreen
		slopes[3] = t.power * flows[1] / o
		slopes[4] += slopes[3] / t.mu
	}
}

func (t *pentode) fast(g, s, p precise) (gridFlow, screenFlow, flow, byGrid, screenByGrid, screenByScreen, throughGrid, throughScreen, through precise) {
	if g > -1 {
		gridFlow, byGrid = t.grids.at(g)
	}
	k := &t.single
	s = max(s, 1)
	d := 1 / s
	x, r := softCurve.at(k[0] * (k[1] + g*d))
	x = max(x, 1e-12)
	c, _ := t.powers.at(root(s * x * k[2]))
	c = max(c*k[6], 0)
	by := k[3] * c / max(s*x, 1e-9)
	knee, _ := t.knees.at(root(max(p, 0) * 1e-3))
	kneeSlope := precise(0)
	if p > 0 {
		kneeSlope = k[4] / (k[5] + p*p)
	}
	o := max(g+s*k[1], 0)
	screenFlow, _ = t.powers.at(root(o * 1e-2))
	screenFlow = max(screenFlow*k[7], 0)
	screenByGrid = k[3] * screenFlow / max(o, 1e-6)
	return gridFlow, screenFlow, c * knee, byGrid, screenByGrid, screenByGrid*k[1] + 1e-10,
		by * r * k[0] * knee, by * (x - r*k[0]*g*d) * knee, c*kneeSlope + 1e-10
}

// A diode has one port, which another diode may share the other way round.
type diode struct {
	flow, volts, back, backVolts float64
	single                       [4]precise
}

func newDiode(p *part) *diode {
	d := &diode{flow: p.values[0], volts: p.values[1] * thermal, backVolts: 1}
	d.single = [4]precise{precise(d.flow), precise(1 / d.volts)}
	return d
}

func (d *diode) join(back *diode) {
	d.back, d.backVolts = back.flow, back.volts
	d.single[2], d.single[3] = back.single[0], back.single[1]
}

func (d *diode) exact(volts, flows, slopes []float64) {
	e, back := d.flow*math.Exp(min(volts[0]/d.volts, 80)), d.back*math.Exp(min(-volts[0]/d.backVolts, 80))
	flows[0], slopes[0] = e-d.flow-back+d.back, e/d.volts+back/d.backVolts+1e-12
}

func (d *diode) fast(volts precise) (flow, slope precise) {
	k := &d.single
	e := k[0] * exponential(volts*k[1])
	flow, slope = e-k[0], e*k[1]+1e-12
	if k[2] > 0 {
		e = k[2] * exponential(-volts*k[3])
		flow, slope = flow-e+k[2], slope+e*k[3]
	}
	return flow, slope
}

// A transistor after Ebers and Moll. Its ports go from the base to the emitter and to the collector.
type transistor struct {
	sign, flow, forward, backward, early, leak float64 // the gains and Early's voltage as one over them
	single                                     [7]precise
}

func newTransistor(p *part) *transistor {
	t := &transistor{sign: p.values[0], flow: p.values[1], forward: 1 / p.values[2], backward: 1 / p.value(3, 1), leak: p.value(5, 0)}
	if early := p.value(4, 0); early > 0 {
		t.early = 1 / early
	}
	t.single = [7]precise{precise(t.sign), 1 / thermal, precise(t.flow), precise(t.leak), precise(t.early), precise(t.forward), precise(t.backward)}
	return t
}

func (t *transistor) exact(volts, flows, slopes []float64) {
	emitter, collector := t.sign*volts[0], t.sign*volts[1]
	e, c := math.Exp(min(emitter/thermal, 80)), math.Exp(min(collector/thermal, 80))
	f, r, fSlope, rSlope := t.flow*(e-1), t.flow*(c-1), t.flow*e/thermal, t.flow*c/thermal
	wide := 1 - collector*t.early
	through := (f - r) * wide
	flows[0], flows[1] = t.sign*(through+f*t.forward), t.sign*(r*t.backward-through+t.leak*(c-1))
	slopes[0], slopes[1] = fSlope*wide+fSlope*t.forward+1e-12, -rSlope*wide-(f-r)*t.early
	slopes[2], slopes[3] = -fSlope*wide, rSlope*t.backward-slopes[1]+t.leak*c/thermal+1e-12
}

func (t *transistor) fast(x, y precise) (flowE, flowC, ee, ec, ce, cc precise) {
	k := &t.single
	be, bc := k[0]*x, k[0]*y
	e, c := k[2]*exponential(be*k[1]), exponential(bc*k[1])
	leak := k[3] * c
	c *= k[2]
	f, r, fSlope, rSlope := e-k[2], c-k[2], e*k[1], c*k[1]
	wide := 1 - bc*k[4]
	through := (f - r) * wide
	by, back := fSlope*wide, -rSlope*wide-(f-r)*k[4]
	return k[0] * (through + f*k[5]), k[0] * (r*k[6] - through + leak - k[3]), by + fSlope*k[5] + 1e-12, back, -by, rSlope*k[6] - back + leak*k[1] + 1e-12
}

// A charge is a transistor after Gummel and Poon, for those that were measured. Its ports are a transistor's. What may
// follow in its line: the factors of both junctions; leak and factor of the emitter, then of the collector; for each
// direction the Early voltage, then the current at which the amplification falls.
type charge struct {
	sign   float64
	double [15]float64
	single [15]precise
}

func newCharge(p *part) *charge {
	t := &charge{sign: p.values[0]}
	forward, backward := p.value(4, 1)*thermal, p.value(5, 1)*thermal
	emitter, collector := p.value(7, 2)*thermal, p.value(9, 2)*thermal
	t.double = [15]float64{p.values[1], 1 / forward, 1 / backward, p.value(6, 0), 1 / emitter, p.value(8, 0), 1 / collector,
		1 / p.values[2], 1 / p.values[3], 1 / p.value(10, 1e9), 1 / p.value(11, 1e9), 1 / p.value(12, 1e9), 1 / p.value(13, 1e9), t.sign}
	for i, v := range t.double {
		t.single[i] = precise(v)
	}
	return t
}

func (t *charge) exact(volts, flows, slopes []float64) {
	k := &t.double
	x, y := t.sign*volts[0], t.sign*volts[1]
	e := func(x float64) float64 { return math.Exp(min(x, 80)) }
	flows[0], flows[1], slopes[0], slopes[1], slopes[2], slopes[3] = flowOf(k, x, y, e(x*k[1]), e(y*k[2]), e(x*k[4]), e(y*k[6]))
}

func (t *charge) fast(x, y precise) (flowE, flowC, ee, ec, ce, cc precise) {
	k := &t.single
	x, y = k[13]*x, k[13]*y
	return flowOf(k, x, y, exponential(x*k[1]), exponential(y*k[2]), exponential(x*k[4]), exponential(y*k[6]))
}

// flowOf takes the volts of both junctions and the exponentials of their two currents each.
func flowOf[T precise](k *[15]T, x, y, forward, backward, emitter, collector T) (flowE, flowC, ee, ec, ce, cc T) {
	f, r := k[0]*(forward-1), k[0]*(backward-1)
	fSlope, rSlope := k[0]*forward*k[1], k[0]*backward*k[2]
	early, earlyX, earlyY := 1-y*k[9]-x*k[10], k[10], k[9]
	if early < .05 {
		early, earlyX, earlyY = .05, 0, 0
	}
	many, manyX, manyY := T(1), T(0), T(0) // carriers: high currents
	if q := 1 + 4*(f*k[11]+r*k[12]); q > 0 {
		root := T(math.Sqrt(float64(q)))
		many, manyX, manyY = (1+root)/2, fSlope*k[11]/root, rSlope*k[12]/root
	}
	share := early / many
	c := (f - r) * share
	cX := fSlope*share - (f-r)*earlyX/many - c*manyX/many
	cY := -rSlope*share - (f-r)*earlyY/many - c*manyY/many
	leakE, leakC := k[3]*(emitter-1), k[5]*(collector-1)
	leakESlope, leakCSlope := k[3]*emitter*k[4], k[5]*collector*k[6]
	c, cY = c-r*k[8]-leakC, cY-rSlope*k[8]-leakCSlope
	b, bX, bY := f*k[7]+r*k[8]+leakE+leakC, fSlope*k[7]+leakESlope+1e-12, rSlope*k[8]+leakCSlope
	return k[13] * (b + c), -k[13] * c, bX + cX, bY + cY, -cX, 1e-12 - cY
}

// A field is a transistor that a gate opens, for J with a gate that conducts above .6 V, for M with a diode from source
// to drain. Its ports are gate and drain, both to the source; source and drain may change places.
type field struct {
	sign, slope, threshold, rise float64
	junction                     bool
	single                       [4]precise
}

const open = 1e-14 // amperes, of the gate's junction and the body's diode

func newField(p *part) *field {
	v := p.values
	t := &field{v[0], v[1], v[2], p.value(3, .01), p.kind == 'J', [4]precise{}}
	if t.junction {
		t.slope /= t.threshold * t.threshold
	}
	t.single = [4]precise{precise(t.sign), precise(t.slope), precise(t.threshold), precise(t.rise)}
	return t
}

func (t *field) exact(volts, flows, slopes []float64) {
	k := [4]float64{t.sign, t.slope, t.threshold, t.rise}
	flows[0], flows[1], slopes[0], slopes[1], slopes[2], slopes[3] = fieldOf(&k, t.junction, volts[0], volts[1], func(x float64) (float64, float64) {
		e := open * math.Exp(min(x/thermal, 40))
		return e - open + e*max(x/thermal-40, 0), e / thermal
	})
}

func (t *field) fast(gate, drain precise) (flowG, flowD, gg, gd, dg, dd precise) {
	return fieldOf(&t.single, t.junction, gate, drain, func(x precise) (precise, precise) {
		e := open * exponential(min(x*(1/thermal), 40))
		return e - open + e*max(x*(1/thermal)-40, 0), e * (1 / thermal)
	})
}

func fieldOf[T float32 | float64](k *[4]T, junction bool, gate, drain T, diode func(T) (T, T)) (flowG, flowD, gg, gd, dg, dd T) {
	gate, drain = k[0]*gate, k[0]*drain
	over, along, turned := gate-k[2], drain, drain < 0
	if turned {
		over, along = over-drain, -drain
	}
	var flow, byGate, through T
	if over > 0 {
		long := 1 + k[3]*along
		if along < over {
			flow, byGate = k[1]*along*(2*over-along), 2*k[1]*along*long
			through = 2*k[1]*(over-along)*long + flow*k[3]
		} else {
			flow, byGate = k[1]*over*over, 2*k[1]*over*long
			through = flow * k[3]
		}
		flow *= long
	}
	if turned {
		flow, byGate, through = -flow, -byGate, byGate+through
	}
	flowD, dg, dd = flow, byGate, through+1e-12
	if junction {
		source, bySource := diode(gate)
		far, byFar := diode(gate - drain)
		flowG, gg, gd = source+far, bySource+byFar+1e-12, -byFar
		flowD, dg, dd = flowD-far, dg-byFar, dd+byFar
	} else {
		body, byBody := diode(-drain)
		flowD, dd, gg = flowD-body, dd+byBody, 1e-12
	}
	return k[0] * flowG, k[0] * flowD, gg, gd, dg, dd
}

// The amplifier is linear in the network, and its ports add what bends it: how the slew rate holds the inner
// voltage, how that stays near the rails, and how the output bends into them.
type slew struct {
	rate, bandwidth float64
	single          precise
}

func (s *slew) exact(volts, flows, slopes []float64) {
	x := s.bandwidth * volts[0] / s.rate
	t := math.Tanh(x)
	flows[0], slopes[0] = s.rate*(t-x)/s.bandwidth, -t*t
}

func (s *slew) fast(volts precise) (flow, slope precise) {
	k := s.single
	x := volts * k
	if x > -.02 && x < .02 {
		return 0, 0
	}
	e := exponential(2 * x)
	t := 1 - 2/(e+1)
	return (t - x) / k, -t * t
}

type beyond struct {
	half   float64
	single precise
}

func (b *beyond) exact(volts, flows, slopes []float64) {
	flows[0], slopes[0] = 0, 0
	if far := 1.3 * b.half; math.Abs(volts[0]) > far {
		flows[0], slopes[0] = math.Copysign(far, volts[0])-volts[0], -1
	}
}

func (b *beyond) fast(volts precise) (flow, slope precise) {
	far := b.single
	if volts > far {
		return far - volts, -1
	} else if volts < -far {
		return -far - volts, -1
	}
	return 0, 0
}

type rails struct {
	half   float64
	single precise
}

func (r *rails) exact(volts, flows, slopes []float64) {
	m := 1 + math.Pow(volts[0]/r.half, 8)
	flows[0], slopes[0] = volts[0]*(math.Pow(m, -1./8)-1), math.Pow(m, -9./8)-1
}

func (r *rails) fast(volts precise) (flow, slope precise) {
	x := volts * r.single
	x = max(-1e4, min(x, 1e4))
	x *= x
	x *= x
	if x < 1e-4 {
		return 0, 0
	}
	m := 1 + x*x
	k := 1 / root(root(root(m)))
	return volts * (k - 1), k/m - 1
}

// A mover is what a resistor that moves conducts more than at the start, which is in the network: an amplifier may
// need it to hold its rest.
type mover struct{ start, more float64 }

func (m *mover) exact(volts, flows, slopes []float64) {
	flows[0], slopes[0] = m.more*volts[0], m.more
}
