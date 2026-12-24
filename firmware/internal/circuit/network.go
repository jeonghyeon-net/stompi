package circuit

import (
	"math"
	"math/cmplx"
	"slices"
)

// A term is a share of an unknown of the network.
type term struct {
	at    int
	share float64
}

// A port is where a device meets the network: sense is its voltage, inject where its flow goes.
type port struct {
	kind
	sense, inject []term
	junction      *junction
}

// A junction is a port whose flow rises exponentially, with a sign of 0 both ways.
type junction struct{ sign, volts, critical, flow precise }

// unit is a device in its place.
type unit struct {
	device
	first, ports int
}

// A small capacitor between terminals of one device belongs to it, so that it does not join the stages before and
// behind: farads, and the shares of the device's ports in its voltage.
type small struct {
	farads float64
	shares []term
}

// The network is all of a circuit that does not bend.
type network struct {
	*netlist
	unknowns int // the nodes, then the currents of sources and coils
	units    []unit
	ports    []port
	movers   []*mover
	smalls   []small
	states   []int // the capacitors and coils: parts, or -1 minus the unknown of an amplifier's inner voltage
	rows     map[int]int
	input    int
	slopes   []float64 // of newton
}

func ends(plus, minus int, share float64) []term {
	return []term{{plus, share}, {minus, -share}}
}

func newNetwork(n *netlist) *network {
	c := &network{netlist: n, unknowns: n.nodes, rows: map[int]int{}}
	for i := range n.parts {
		p := &n.parts[i]
		if p.kind == 'N' || p.kind == 'V' || p.kind == 'L' || p.kind == 'E' {
			c.rows[i] = c.unknowns
			c.unknowns++
		}
		between := func(kind kind, plus, minus int) port {
			return port{kind: kind, sense: ends(plus, minus, 1), inject: ends(plus, minus, -1)}
		}
		add := func(device device, ports ...port) {
			c.units = append(c.units, unit{device, len(c.ports), len(ports)})
			c.ports = append(c.ports, ports...)
		}
		joined := func(sign, volts, flow float64, plus, minus int) port {
			port := between(kind{"", volts / 10, 0.05}, plus, minus)
			port.junction = &junction{precise(sign), precise(volts), precise(volts * math.Log(volts/(math.Sqrt2*flow))), precise(flow)}
			return port
		}
		switch v := p.nodes; p.kind {
		case 'R':
			if p.moves {
				m := &mover{start: 1 / p.values[0]}
				c.movers = append(c.movers, m)
				add(m, between(freePort, v[0], v[1]))
			}
		case 'T':
			add(newTriode(p), between(gridPort, v[1], v[2]), between(platePort, v[0], v[2]))
		case 'P':
			add(newPentode(p), between(gridPort, v[2], v[3]), between(platePort, v[1], v[3]), between(kneePort, v[0], v[3]))
		case 'D':
			d := newDiode(p)
			if slices.ContainsFunc(c.units, func(unit unit) bool {
				other, ok := unit.device.(*diode)
				port := c.ports[unit.first]
				if ok = ok && other.back == 0 && port.sense[0].at == v[1] && port.sense[1].at == v[0]; ok {
					other.join(d)
					port.junction.sign = 0
				}
				return ok
			}) {
				continue
			}
			add(d, joined(1, d.volts, d.flow, v[0], v[1]))
		case 'Q':
			t := newTransistor(p)
			add(t, joined(t.sign, thermal, t.flow, v[1], v[2]), joined(t.sign, thermal, t.flow, v[1], v[0]))
		case 'G':
			t := newCharge(p)
			add(t, joined(t.sign, 1/t.double[1], p.values[1], v[1], v[2]), joined(t.sign, 1/t.double[2], p.values[1], v[1], v[0]))
		case 'J', 'M':
			t := newField(p)
			gate := between(kind{enough: .002}, v[1], v[2])
			if t.junction {
				gate = joined(t.sign, thermal, open, v[1], v[2])
			}
			add(t, gate, between(kind{enough: .01}, v[0], v[2]))
		case 'O':
			output, inner := c.unknowns, c.unknowns+1
			c.unknowns += 2
			c.rows[i] = output
			half, bandwidth := (p.values[1]-p.values[0])/2, 2*math.Pi*p.value(3, 3e6)
			c.states = append(c.states, -1-inner)
			if rate := p.value(4, 0) * 1e6; rate > 0 {
				differ := append(ends(v[1], v[2], 1), term{inner, -1 / p.values[2]})
				add(&slew{rate, bandwidth, precise(bandwidth / rate)}, port{kind: kind{enough: rate / bandwidth / 10}, sense: differ, inject: []term{{inner, bandwidth}}})
			}
			add(&beyond{half, precise(1.3 * half)}, port{kind: freePort, sense: []term{{inner, 1}}, inject: []term{{inner, bandwidth}}})
			add(&rails{half, precise(1 / half)}, port{kind: freePort, sense: []term{{inner, 1}}, inject: []term{{output, 1}}})
		}
	}
	for i := range n.parts {
		if p := &n.parts[i]; p.kind == 'N' {
			c.input = c.rows[i]
		} else if p.kind == 'L' {
			c.states = append(c.states, i)
		} else if p.kind == 'C' {
			if shares := c.within(p); shares != nil {
				c.smalls = append(c.smalls, small{p.values[0], shares})
			} else {
				c.states = append(c.states, i)
			}
		}
	}
	c.slopes = make([]float64, len(c.ports)*len(c.ports))
	return c
}

// within returns a small capacitor's voltage as a sum of those at the ports of one device.
func (c *network) within(p *part) []term {
	if p.values[0] > 1e-9 || p.places != nil {
		return nil
	}
	for _, unit := range c.units {
		if unit.ports < 2 {
			continue
		}
		for a := unit.first; a < unit.first+unit.ports; a++ {
			for b := unit.first; b < unit.first+unit.ports; b++ {
				for _, sign := range []float64{1, -1} {
					one, other := c.ports[a].sense, c.ports[b].sense
					switch {
					case a == b && p.nodes[0] == one[0].at && p.nodes[1] == one[1].at,
						a == b && p.nodes[1] == one[0].at && p.nodes[0] == one[1].at:
						return []term{{a, 1}}
					case sign > 0 && a != b && p.nodes[0] == one[0].at && p.nodes[1] == other[0].at:
						return []term{{a, 1}, {b, -1}}
					}
				}
			}
		}
	}
	return nil
}

// numbers is what a step does with a circuit that does not bend, in volts and amperes: every row a sum over the
// columns. The rows are the next states, the voltages at the ports, the output, and after them the unknowns. The columns are the states, the
// flows of the ports, the input and a one.
type numbers struct {
	rows, columns int
	cells         []float64
}

func (n *numbers) row(at int) []float64 { return n.cells[at*n.columns:][:n.columns] }

// solve works out the numbers for a rate, 0 for the state of rest, and a place of all knobs.
func (c *network) solve(rate float64, knobs []float64) *numbers {
	states, ports := len(c.states), len(c.ports)
	columns := states + ports + 2
	width := c.unknowns + columns
	cells := make([]float64, c.unknowns*width)
	add := func(row, column int, value float64) {
		if row >= 0 && column >= 0 {
			cells[row*width+column] += value
		}
	}
	conduct := func(a, b int, value float64) {
		add(a, a, value)
		add(b, b, value)
		add(a, b, -value)
		add(b, a, -value)
	}
	drive := func(plus, minus, row int) {
		add(plus, row, 1)
		add(minus, row, -1)
		add(row, plus, 1)
		add(row, minus, -1)
	}
	for node := range c.nodes {
		add(node, node, 1e-12)
	}
	for i := range c.parts {
		p := &c.parts[i]
		v := p.nodes
		switch p.kind {
		case 'R':
			conduct(v[0], v[1], 1/p.size(knobs))
		case 'W':
			low := p.fraction(knobs)
			conduct(v[0], v[1], 1/max(p.values[0]*(1-low), 1))
			conduct(v[1], v[2], 1/max(p.values[0]*low, 1))
		case 'I':
			add(v[0], width-1, -p.values[0])
			add(v[1], width-1, p.values[0])
		case 'N':
			drive(v[0], -1, c.rows[i])
			add(c.rows[i], width-2, 1)
		case 'V':
			drive(v[0], v[1], c.rows[i])
			add(c.rows[i], width-1, p.values[0])
		case 'E':
			drive(v[0], v[1], c.rows[i])
			add(c.rows[i], v[2], -p.values[0])
			add(c.rows[i], v[3], p.values[0])
		case 'O':
			output, inner, bandwidth := c.rows[i], c.rows[i]+1, 2*math.Pi*p.value(3, 3e6)
			add(v[0], output, 1)
			add(output, v[0], 1)
			add(output, inner, -1)
			add(output, width-1, (p.values[0]+p.values[1])/2)
			add(inner, v[1], -bandwidth)
			add(inner, v[2], bandwidth)
			add(inner, inner, bandwidth/p.values[2])
		}
	}
	for _, k := range c.couplings {
		add(c.rows[k.first], c.rows[k.second], -2*rate*k.mutual)
		add(c.rows[k.second], c.rows[k.first], -2*rate*k.mutual)
	}
	for s, i := range c.states {
		switch {
		case i < 0: // of one farad
			add(-1-i, -1-i, 2*rate)
			add(-1-i, c.unknowns+s, 1)
		case c.parts[i].kind == 'C':
			p := &c.parts[i]
			conduct(p.nodes[0], p.nodes[1], 2*rate*p.size(knobs))
			add(p.nodes[0], c.unknowns+s, 1)
			add(p.nodes[1], c.unknowns+s, -1)
		default:
			p := &c.parts[i]
			drive(p.nodes[0], p.nodes[1], c.rows[i])
			add(c.rows[i], c.rows[i], -2*rate*p.values[0])
			add(c.rows[i], c.unknowns+s, -1)
		}
	}
	for i, port := range c.ports {
		for _, t := range port.inject {
			add(t.at, c.unknowns+states+i, t.share)
		}
	}
	eliminate(cells, c.unknowns, width)
	n := &numbers{states + ports + 1 + c.unknowns, columns, nil}
	n.cells = make([]float64, n.rows*columns)
	sum := func(row int, terms ...term) {
		to := n.row(row)
		for _, t := range terms {
			if t.at >= 0 {
				for column, value := range cells[t.at*width+c.unknowns:][:columns] {
					to[column] += t.share * value
				}
			}
		}
	}
	for s, i := range c.states {
		switch {
		case i < 0:
			sum(s, term{-1 - i, 4 * rate})
		case c.parts[i].kind == 'C':
			sum(s, ends(c.parts[i].nodes[0], c.parts[i].nodes[1], 4*rate*c.parts[i].size(knobs))...)
		default:
			sum(s, term{c.rows[i], 4 * rate * c.parts[i].size(knobs)})
			for _, k := range c.couplings {
				if k.first == i {
					sum(s, term{c.rows[k.second], 4 * rate * k.mutual})
				} else if k.second == i {
					sum(s, term{c.rows[k.first], 4 * rate * k.mutual})
				}
			}
		}
		n.row(s)[s]--
	}
	for i, port := range c.ports {
		sum(states+i, port.sense...)
	}
	sum(states+ports, ends(c.out[0], c.out[1], 1)...)
	for i := range c.unknowns {
		sum(states+ports+1+i, term{i, 1})
	}
	return n
}

// eliminate solves count equations, whose right sides stand in the columns behind.
func eliminate[number float64 | complex128](cells []number, count, width int) {
	for c := range count {
		best := c
		for r := c + 1; r < count; r++ {
			if much(cells[r*width+c]) > much(cells[best*width+c]) {
				best = r
			}
		}
		pivot := cells[c*width:][:width]
		if best != c {
			for i, value := range cells[best*width:][:width] {
				cells[best*width+i], pivot[i] = pivot[i], value
			}
		}
		scale := 1 / pivot[c]
		for i := c; i < width; i++ {
			pivot[i] *= scale
		}
		for r := range count {
			if factor := cells[r*width+c]; r != c && factor != 0 {
				row := cells[r*width:][:width]
				for i := c + 1; i < width; i++ {
					row[i] -= factor * pivot[i]
				}
				row[c] = 0
			}
		}
	}
}

func much[number float64 | complex128](x number) float64 {
	if turning, ok := any(x).(complex128); ok {
		return cmplx.Abs(turning)
	}
	return math.Abs(any(x).(float64))
}

// newton finds the voltages and flows at the ports for what comes from elsewhere, exactly. It starts at volts, which
// it changes, and returns how many turns it took.
func (c *network) newton(n *numbers, from []float64, conductance float64, volts, flows []float64) int {
	count, states := len(c.ports), len(c.states)
	width := count + 1
	cells, slopes := make([]float64, count*width), c.slopes
	for turn := 1; ; turn++ {
		clear(slopes)
		var some [9]float64
		for _, unit := range c.units {
			unit.exact(volts[unit.first:], flows[unit.first:], some[:unit.ports*unit.ports])
			for a := range unit.ports {
				for b := range unit.ports {
					slopes[(unit.first+a)*count+unit.first+b] = some[a*unit.ports+b]
				}
			}
		}
		for i, small := range c.smalls {
			g := conductance * small.farads
			flow := -from[len(from)-len(c.smalls)+i]
			for _, t := range small.shares {
				flow += g * t.share * volts[t.at]
			}
			for _, a := range small.shares {
				flows[a.at] += a.share * flow
				for _, b := range small.shares {
					slopes[a.at*count+b.at] += g * a.share * b.share
				}
			}
		}
		clear(cells)
		for i := range count {
			reach := n.row(states + i)[states:][:count]
			row := cells[i*width:][:width]
			row[count] = from[i] - volts[i]
			row[i] = 1
			for j, share := range reach {
				if share == 0 {
					continue
				}
				row[count] += share * flows[j]
				for k := range count {
					row[k] -= share * slopes[j*count+k]
				}
			}
		}
		eliminate(cells, count, width)
		still := true
		for i := range count {
			move := cells[i*width+count]
			if j := c.ports[i].junction; j != nil {
				move = float64(j.limit(precise(volts[i]), precise(move)))
				still = still && math.Abs(move) < 1e-7
			} else {
				switch c.ports[i].limit {
				case "limitGrid":
					move = float64(limitGrid(precise(volts[i]), precise(move)))
				case "limitPlate":
					move = float64(limitPlate(precise(volts[i]), precise(move)))
				case "limitKnee":
					move = float64(limitKnee(precise(volts[i]), precise(move)))
				}
				still = still && math.Abs(move) < 1e-7*max(1, c.ports[i].enough)
			}
			if turn > 30 {
				move /= 2
			}
			volts[i] += move
		}
		if still || turn == 200 {
			return turn
		}
	}
}

// limit keeps a junction from leaping up its exponential, as SPICE does.
func (j *junction) limit(volts, move precise) precise {
	sign := j.sign
	if sign == 0 {
		sign = 1
		if volts+move < 0 {
			sign = -1
		}
	}
	was := sign * volts
	now := was + sign*move
	if now <= j.critical || max(now-was, was-now) <= 2*j.volts {
		return move
	}
	if was <= 0 {
		now = j.volts * precise(math.Log(float64(max(now, j.volts)/j.volts)))
	} else if share := 1 + (now-was)/j.volts; share > 0 {
		now = was + j.volts*precise(math.Log(float64(share)))
	} else {
		now = j.critical
	}
	return sign * (now - was)
}

// A stillness is the state of rest: all states at a rate, the ports' voltages and flows, and the output.
type stillness struct {
	states, volts, flows, smalls []float64
	output                       float64
}

func (c *network) rest(rate float64, knobs []float64) *stillness {
	n := c.solve(0, knobs)
	states, ports := len(c.states), len(c.ports)
	r := &stillness{make([]float64, states), make([]float64, ports), make([]float64, ports), make([]float64, len(c.smalls)), 0}
	from := make([]float64, ports+len(c.smalls))
	const steps = 50
	for step := range steps {
		for i := range ports {
			from[i] = n.row(states + i)[n.columns-1] * float64(step+1) / steps
		}
		c.newton(n, from, 0, r.volts, r.flows)
	}
	unknown := func(row int) float64 {
		if row < 0 {
			return 0
		}
		cells := n.row(row)
		sum := cells[n.columns-1]
		for i, flow := range r.flows {
			sum += cells[states+i] * flow
		}
		return sum
	}
	at := func(i int) float64 {
		if i < 0 {
			return 0
		}
		return unknown(states + ports + 1 + i)
	}
	for s, i := range c.states {
		switch {
		case i < 0:
			r.states[s] = 2 * rate * at(-1-i)
		case c.parts[i].kind == 'C':
			r.states[s] = 2 * rate * c.parts[i].size(knobs) * (at(c.parts[i].nodes[0]) - at(c.parts[i].nodes[1]))
		default:
			r.states[s] = 2 * rate * c.parts[i].values[0] * at(c.rows[i])
			for _, k := range c.couplings {
				if k.first == i {
					r.states[s] += 2 * rate * k.mutual * at(c.rows[k.second])
				} else if k.second == i {
					r.states[s] += 2 * rate * k.mutual * at(c.rows[k.first])
				}
			}
		}
	}
	for i, small := range c.smalls {
		for _, t := range small.shares {
			r.smalls[i] += 2 * rate * small.farads * t.share * r.volts[t.at]
		}
	}
	r.output = unknown(states + ports)
	return r
}

// exact steps through a circuit without regard to time. It is what the written code is measured by, and plays where
// that is missing.
type exact struct {
	*network
	*numbers
	rate                          float64
	states, smalls, volts, before []float64
	flows, from                   []float64
	output                        float64 // at rest
	turns                         int
}

func newExact(c *network, rate float64, knobs []float64) *exact {
	r := c.rest(rate, knobs)
	return &exact{network: c, numbers: c.solve(rate, knobs), rate: rate, states: r.states, smalls: r.smalls, volts: r.volts,
		before: append([]float64(nil), r.volts...), flows: r.flows, from: make([]float64, len(r.volts)+len(r.smalls)), output: r.output}
}

func (e *exact) step(in float64) float64 {
	states, ports := len(e.states), len(e.volts)
	for i := range ports {
		row := e.row(states + i)
		sum := row[e.columns-1] + row[e.columns-2]*in
		for s, v := range e.states {
			sum += row[s] * v
		}
		e.from[i] = sum
	}
	copy(e.from[ports:], e.smalls)
	for i := range e.volts {
		now := e.volts[i]
		if e.ports[i].junction == nil {
			e.volts[i] += now - e.before[i]
		}
		e.before[i] = now
	}
	e.turns = e.newton(e.numbers, e.from, 2*e.rate, e.volts, e.flows)
	next := make([]float64, states+1)
	for r := range next {
		at := r
		if r == states {
			at += ports
		}
		row := e.row(at)
		sum := row[e.columns-1] + row[e.columns-2]*in
		for s, v := range e.states {
			sum += row[s] * v
		}
		for i, v := range e.flows {
			sum += row[states+i] * v
		}
		next[r] = sum
	}
	copy(e.states, next)
	for i, small := range e.network.smalls {
		sum := 0.0
		for _, t := range small.shares {
			sum += 4 * e.rate * small.farads * t.share * e.volts[t.at]
		}
		e.smalls[i] = sum - e.smalls[i]
	}
	return next[states] - e.output
}
