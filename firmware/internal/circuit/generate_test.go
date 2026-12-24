package circuit

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"go/format"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

//go:generate go test -tags generate -run ^TestGenerate$ -generate .

var generate = flag.Bool("generate", false, "write the code of all netlists")

// TestGenerate writes NAME_generated.go for each NAME.net, unless it is there from the same netlist and package. The
// tag leaves out what was written before, which may not fit the package any more.
func TestGenerate(t *testing.T) {
	if !*generate {
		t.Skip("only for go generate")
	}
	hash := sha256.New()
	own, _ := filepath.Glob("*.go")
	for _, file := range own {
		if !strings.HasSuffix(file, "_generated.go") {
			hash.Write(read(t, file))
		}
	}
	old, _ := filepath.Glob("*_generated.go")
	for _, file := range old {
		if _, err := os.Stat(strings.TrimSuffix(file, "_generated.go") + ".net"); err != nil {
			os.Remove(file)
		}
	}
	files, _ := filepath.Glob("*.net")
	for _, file := range files {
		text := read(t, file)
		head := fmt.Sprintf("// Code generated from %s by go generate. DO NOT EDIT.\n// %x\n", file, sha256.Sum256(hash.Sum(text)))
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			name := strings.TrimSuffix(file, ".net")
			if old, _ := os.ReadFile(name + "_generated.go"); strings.HasPrefix(string(old), head) {
				return
			}
			source, err := format.Source([]byte(head + write(name, string(text))))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name+"_generated.go", source, 0o644); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func read(t *testing.T, file string) []byte {
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// strum is what circuits are looked at with: low and high strings, soft at first, then harder and harder.
func strum(rate float64, seconds float64) []float64 {
	out := make([]float64, int(rate*seconds))
	for i := range out {
		t := float64(i) / rate
		level := .02 * math.Pow(100, t/seconds)
		for n, hertz := range []float64{82.4, 207.7, 659.3, 2637} {
			out[i] += level * math.Sin(2*math.Pi*hertz*t) / float64(n+1)
		}
	}
	return out
}

// A look is what matters in a circuit, over the ways of its knobs: the largest states, flows, voltages, slopes, all
// from rest, and the largest cells.
type look struct {
	*network
	states, volts, flows, slopes []float64
	output                       float64
	cells                        []*numbers
}

// settings are places of the knobs: the middle, each at its ends, and all at their ends.
func settings(knobs int) [][]float64 {
	all := func(value float64) []float64 { return slices.Repeat([]float64{value}, knobs) }
	out := [][]float64{all(.5)}
	if knobs > 0 {
		out = append(out, all(0), all(1))
	}
	for i := range knobs {
		for _, value := range []float64{0, 1} {
			one := all(.5)
			one[i] = value
			out = append(out, one)
		}
	}
	return out
}

func study(text string) *look {
	c := newNetwork(parse(text))
	ports := len(c.ports)
	l := &look{network: c, states: make([]float64, len(c.states)), volts: make([]float64, ports), flows: make([]float64, ports), slopes: make([]float64, ports*ports)}
	raise := func(most, values, from []float64) {
		for i, v := range values {
			if from != nil {
				v -= from[i]
			}
			most[i] = max(most[i], math.Abs(v))
		}
	}
	try := func(knobs []float64, times int, move float64) {
		for _, m := range c.movers {
			m.more = m.start * (move - 1)
		}
		e := newExact(c, float64(rate*times), knobs)
		states, volts, flows := slices.Clone(e.states), slices.Clone(e.volts), slices.Clone(e.flows)
		for _, v := range strum(e.rate, .03) {
			l.output = max(l.output, math.Abs(e.step(v)))
			for i, v := range e.states {
				l.states[i] = max(l.states[i], math.Abs(v-states[i])*4/float64(times))
			}
			raise(l.volts, e.volts, volts)
			raise(l.flows, e.flows, flows)
			raise(l.slopes, c.slopes, nil)
		}
		// states grow with the pace of the steps: all paces are compared in the states of four times
		pace := float64(times) / 4
		for row := range len(states) + len(volts) + 1 {
			cells := e.row(row)
			for column := range states {
				cells[column] *= pace
			}
			if row < len(states) {
				for column := range cells {
					cells[column] /= pace
				}
			}
		}
		l.cells = append(l.cells, e.numbers)
	}
	for _, knobs := range settings(len(c.knobs)) {
		try(knobs, 4, 1)
	}
	try(settings(len(c.knobs))[0], 2, 1)
	try(settings(len(c.knobs))[0], 4*finer, 1)
	try(settings(len(c.knobs))[0], 4*finer*finer, 1)
	if len(c.movers) > 0 {
		try(settings(len(c.knobs))[0], 4, 10)
		try(settings(len(c.knobs))[0], 4, .1)
	}
	return l
}

const (
	least = 1e-8 // the share of a voltage that a term must have to be computed
	weak  = 3e-3 // and that a voltage must have in another to be in the matrix of Newton's method
)

// most is a cell at the setting where it is largest.
func (l *look) most(row, column int) float64 {
	most := 0.0
	for _, n := range l.cells {
		most = max(most, math.Abs(n.row(row)[column]))
	}
	return most
}

func write(name, text string) string {
	l := study(text)
	c, states, ports := l.network, len(l.network.states), len(l.ports)
	columns := l.cells[0].columns
	var out strings.Builder
	var places []string
	line := func(format string, values ...any) { fmt.Fprintf(&out, format+"\n", values...) }
	base := 2*ports + len(c.smalls)
	cell := func(row, column int) string {
		places = append(places, fmt.Sprint(row*columns+column))
		return fmt.Sprintf("k[%d]", base+len(places)-1)
	}
	// The terms of a row that count, for something that moves by up to span.
	sum := func(row int, span float64, flows bool) []string {
		var terms []string
		for s := range states {
			if l.most(row, s)*l.states[s] > least*span {
				terms = append(terms, cell(row, s)+fmt.Sprintf("*s[%d]", s))
			}
		}
		for p := range ports {
			if flows && l.most(row, states+p)*l.flows[p] > least*span {
				terms = append(terms, cell(row, states+p)+fmt.Sprintf("*q%d", p))
			}
		}
		if l.most(row, columns-2) > least*span {
			terms = append(terms, cell(row, columns-2)+"*in")
		}
		if moved(l, row) > least*span {
			terms = append(terms, cell(row, columns-1))
		}
		if terms == nil {
			terms = []string{"0"}
		}
		return terms
	}
	plus := func(terms []string) string { return strings.Join(terms, " + ") }

	line("k := (*[NUMBERS]real)(c.numbers)\ns := &c.states")
	for p := range ports {
		line("p%d := real(%s)", p, plus(sum(states+p, l.volts[p], false)))
		if c.ports[p].junction == nil {
			line("v%d := 2*c.volts[%d] - c.last[%d]\nc.last[%d] = c.volts[%d]", p, p, p, p, p)
		} else {
			line("v%d := c.volts[%d]", p, p)
		}
	}
	for i := range c.smalls {
		line("c%d := s[%d]", i, states+i)
	}
	order := l.eliminate()
	slope := func(a, b int) string { return fmt.Sprintf("j%dx%d", a, b) }
	var variables []string
	for p := range ports {
		variables = append(variables, fmt.Sprintf("q%d, d%d", p, p))
	}
	bent := map[string]bool{}
	for _, unit := range c.units {
		for _, name := range slopesOf(unit) {
			bent[name] = true
			variables = append(variables, name)
		}
	}
	for _, small := range c.smalls {
		for _, a := range small.shares {
			for _, b := range small.shares {
				if name := slope(a.at, b.at); !bent[name] {
					bent[name] = true
					variables = append(variables, name)
				}
			}
		}
	}
	line("var %s real", strings.Join(variables, ", "))
	line("for turn := 1; ; turn++ {")
	counts := map[string]int{}
	for _, unit := range c.units {
		f := unit.first
		var flows, volts []string
		for p := f; p < f+unit.ports; p++ {
			flows, volts = append(flows, fmt.Sprintf("q%d", p)), append(volts, fmt.Sprintf("v%d+k[%d]", p, p))
		}
		kind := strings.TrimPrefix(fmt.Sprintf("%T", unit.device), "*circuit.")
		number := counts[kind]
		counts[kind]++
		if kind == "mover" {
			line("q%d, %s = c.moves[%d]*(%s), c.moves[%d]", f, slope(f, f), number, volts[0], number)
		} else {
			line("%s = c.%s[%d].fast(%s)", strings.Join(append(flows, slopesOf(unit)...), ", "), strings.TrimSuffix(kind, "s")+"s", number, strings.Join(volts, ", "))
		}
		for p := f; p < f+unit.ports; p++ {
			line("q%d -= k[%d]", p, ports+p)
		}
	}
	for i, small := range c.smalls {
		g := fmt.Sprintf("k[%d]", 2*ports+i)
		a := small.shares[0].at
		if len(small.shares) == 1 {
			line("q%d += %s*v%d - c%d", a, g, a, i)
		} else {
			b := small.shares[1].at
			line("{\nx := %s*(v%d-v%d) - c%d\nq%d += x\nq%d -= x\n}", g, a, b, i, a, b)
		}
		for _, a := range small.shares {
			for _, b := range small.shares {
				sign := "+"
				if a.share*b.share < 0 {
					sign = "-"
				}
				if fixed := !slices.ContainsFunc(c.units, func(u unit) bool { return slices.Contains(slopesOf(u), slope(a.at, b.at)) }); fixed {
					line("%s = %s%s", slope(a.at, b.at), strings.TrimPrefix(sign, "+"), g)
				} else {
					line("%s %s= %s", slope(a.at, b.at), sign, g)
				}
			}
		}
	}
	reach := map[[2]int]string{}
	for p := range ports {
		terms := []string{fmt.Sprintf("p%d - v%d", p, p)}
		for q := range ports {
			if l.most(states+p, states+q)*l.flows[q] > least*l.volts[p] {
				reach[[2]int{p, q}] = cell(states+p, states+q)
				terms = append(terms, reach[[2]int{p, q}]+fmt.Sprintf("*q%d", q))
			}
		}
		line("d%d = %s", p, plus(terms))
	}
	for row := range ports {
		for column := range ports {
			if !order.full[row*ports+column] {
				continue
			}
			text := "0"
			if row == column {
				text = "1"
			}
			if order.keep[row*ports+column] {
				for q := range ports {
					if name := slope(q, column); bent[name] && reach[[2]int{row, q}] != "" {
						text += fmt.Sprintf(" - %s*%s", reach[[2]int{row, q}], name)
					}
				}
			}
			line("m%dx%d := real(%s)", row, column, text)
		}
	}
	for at, pivot := range order.pivots {
		line("m%dx%d = 1 / m%dx%d", pivot, pivot, pivot, pivot)
		for _, row := range order.rows[at] {
			line("m%dx%d *= m%dx%d\nd%d -= m%dx%d * d%d", row, pivot, pivot, pivot, row, row, pivot, pivot)
			for _, column := range order.columns[at] {
				line("m%dx%d -= m%dx%d * m%dx%d", row, column, row, pivot, pivot, column)
			}
		}
	}
	for at, pivot := range slices.Backward(order.pivots) {
		text := fmt.Sprintf("d%d", pivot)
		for _, column := range order.columns[at] {
			text += fmt.Sprintf(" - m%dx%d*d%d", pivot, column, column)
		}
		line("d%d = (%s) * m%dx%d", pivot, text, pivot, pivot)
		if j := c.ports[pivot].junction; j != nil {
			line("if size(d%d) > %g {\nd%d = c.limit(%d, v%d+k[%d], d%d)\n}", pivot, 2*j.volts, pivot, pivot, pivot, pivot, pivot)
		}
	}
	var still []string
	for p := range ports {
		if limit := c.ports[p].limit; limit != "" {
			line("d%d = %s(v%d+k[%d], d%d)", p, limit, p, p, p)
		}
		line("v%d += d%d", p, p)
		still = append(still, fmt.Sprintf("size(d%d) < %g", p, c.ports[p].enough))
	}
	line("if %s {\nif turn > brisk && c.depth == 0 {\nc.calm = calm\n}\nbreak\n}\nif turn >= turns && c.depth == 0 || turn == patient {\nif c.depth < len(c.sets)-1 {\nc.calm = calm\nreturn c.again(input)\n}\nc.Late++", strings.Join(still, " && "))
	for p := range ports {
		line("v%d, q%d, d%d = c.volts[%d], c.flows[%d], 0", p, p, p, p, p)
	}
	line("break\n}\n}")
	for _, a := range c.units {
		for p := a.first; p < a.first+a.ports; p++ {
			text := ""
			for q := a.first; q < a.first+a.ports; q++ {
				if bent[slope(p, q)] {
					text += fmt.Sprintf(" + %s*d%d", slope(p, q), q)
				}
			}
			line("q%d += %s", p, strings.TrimPrefix(text, " + "))
		}
	}
	line("out := real(%s)", plus(sum(states+ports, l.output, true)))
	for p := range ports {
		line("c.volts[%d], c.flows[%d] = v%d, q%d", p, p, p, p)
	}
	line("copy(c.past[:%d], s[:])", states+len(c.smalls))
	for i, small := range c.smalls {
		text := fmt.Sprintf("v%d", small.shares[0].at)
		if len(small.shares) > 1 {
			text = fmt.Sprintf("(v%d - v%d)", small.shares[0].at, small.shares[1].at)
		}
		line("s[%d] = 2*k[%d]*%s - c%d", states+i, 2*ports+i, text, i)
	}
	if states > 0 {
		var left, right []string
		for s := range states {
			left, right = append(left, fmt.Sprintf("s[%d]", s)), append(right, plus(sum(s, l.states[s], true)))
		}
		line("%s = %s", strings.Join(left, ", "), strings.Join(right, ", "))
	}
	line("return float32(out)\n}")
	head := fmt.Sprintf("\n//go:build !generate\n\npackage circuit\n\nfunc init() {\ncode[%q] = &written{step_%s, []uint16{%s}}\n}\n\nfunc step_%s(c *Circuit, input float32) float32 {\nin := real(input)\n",
		name, identifier(name), strings.Join(places, ", "), identifier(name))
	return head + strings.Replace(out.String(), "NUMBERS", fmt.Sprint(base+len(places)), 1)
}

func identifier(name string) string { return strings.ReplaceAll(name, "-", "_") }

// moved is how far the column of ones of a row goes when the knobs turn.
func moved(l *look, row int) float64 {
	states, ports := len(l.network.states), len(l.ports)
	least, most := math.Inf(1), math.Inf(-1)
	rest := l.network.rest(4*rate, settings(len(l.knobs))[0])
	for _, n := range l.cells[:len(settings(len(l.knobs)))] {
		cells := n.row(row)
		value := cells[n.columns-1]
		for s, v := range rest.states {
			value += cells[s] * v
		}
		for p, v := range rest.flows {
			value += cells[states+p] * v
		}
		least, most = min(least, value), max(most, value)
	}
	_ = ports
	return most - least
}

// slopesOf are the names of what a device's fast returns after the flows.
func slopesOf(u unit) []string {
	var places [][2]int
	switch u.device.(type) {
	case *triode:
		places = [][2]int{{0, 0}, {1, 0}, {1, 1}}
	case *pentode:
		places = [][2]int{{0, 0}, {1, 0}, {1, 1}, {2, 0}, {2, 1}, {2, 2}}
	case *transistor, *gummel, *field:
		places = [][2]int{{0, 0}, {0, 1}, {1, 0}, {1, 1}}
	default:
		places = [][2]int{{0, 0}}
	}
	var names []string
	for _, p := range places {
		names = append(names, fmt.Sprintf("j%dx%d", u.first+p[0], u.first+p[1]))
	}
	return names
}

// An order is in which way to solve the equations of a step, so that few cells fill.
type order struct {
	keep, full    []bool
	pivots        []int
	rows, columns [][]int
}

func (l *look) eliminate() *order {
	n, states := len(l.ports), len(l.network.states)
	o := &order{keep: make([]bool, n*n)}
	for i := range n {
		for k := range n {
			reach := 0.0
			for b := range n {
				reach += l.most(states+i, states+b) * l.slopes[b*n+k]
			}
			o.keep[i*n+k] = i == k || reach*l.ports[k].enough > weak*l.ports[i].enough
		}
	}
	o.full = slices.Clone(o.keep)
	left := make([]int, n)
	for i := range left {
		left[i] = i
	}
	for len(left) > 0 {
		var best, bestRows, bestColumns []int
		for _, i := range left {
			var rows, columns []int
			for _, k := range left {
				if k != i && o.full[k*n+i] {
					rows = append(rows, k)
				}
				if k != i && o.full[i*n+k] {
					columns = append(columns, k)
				}
			}
			if best == nil || len(rows)*len(columns) < len(bestRows)*len(bestColumns) {
				best, bestRows, bestColumns = []int{i}, rows, columns
			}
		}
		for _, r := range bestRows {
			for _, c := range bestColumns {
				o.full[r*n+c] = true
			}
		}
		left = slices.DeleteFunc(left, func(i int) bool { return i == best[0] })
		o.pivots, o.rows, o.columns = append(o.pivots, best[0]), append(o.rows, bestRows), append(o.columns, bestColumns)
	}
	return o
}
