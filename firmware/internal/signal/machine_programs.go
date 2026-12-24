package signal

import "math"

// The programs here are our own, for a machine of that kind. Their delays come from rules
// and seeds, chosen so that the length, the rise, the end and the evenness are those that
// others recorded from such devices.

// writer writes a program.
type writer struct {
	operations []Operation
	lines      int
	state      uint32
}

func (w *writer) do(do Do, line, delay int, moves bool) {
	w.operations = append(w.operations, Operation{do, line, delay, moves})
}

// line returns a new one. The first is that of what comes in.
func (w *writer) line() int {
	w.lines++
	return w.lines
}

// random returns a number from 0 to 1.
func (w *writer) random() float64 {
	w.state = w.state*1664525 + 1013904223
	return float64(w.state) / (1 << 32)
}

// whole loads all that is in a line.
func (w *writer) whole(line, delay int, moves bool) {
	w.do(Load, line, delay, moves)
	w.do(Add, line, delay, moves)
}

// smear sends the sum through allpasses that get longer by equal ratios. All delays are
// primes, so that they have no rhythm in common.
func (w *writer) smear(count int, shortest, longest float64, moves bool) {
	for i := range count {
		w.do(Smear, w.line(), prime(shortest*math.Pow(longest/shortest, float64(i)/float64(count-1))), moves)
	}
}

func prime(from float64) int {
	n := int(from)
	for divisor := 2; divisor*divisor <= n; divisor++ {
		if n%divisor == 0 {
			n, divisor = n+1, 1
		}
	}
	return n
}

// program sends what is in a line to both sides, smeared by some milliseconds, each side
// by others, and with it what is not to be smeared.
func (w *writer) program(line int, around float32, plain ...Operation) *Program {
	var sides [2]int
	for side := range sides {
		w.whole(line, 0, false)
		w.smear(3, 17+6*float64(side), 170-34*float64(side), false)
		w.operations = append(w.operations, plain...)
		sides[side] = w.line()
		w.do(Store, sides[side], 0, false)
	}
	return &Program{w.operations, sides[0], sides[1], around}
}

// GatedProgram repeats a sound evenly for 550 ms and stops at once. Turns.Longest and
// Turns.Stretch make that shorter and longer.
func GatedProgram() *Program { return burst(0.58, 0, false, 28) }

// ReversedProgram swells for 450 ms and stops at once.
func ReversedProgram() *Program { return burst(0.45, 5, false, 55) }

// ReturningProgram swells for 355 ms, again and again.
func ReturningProgram() *Program { return burst(0.355, 6, true, 107) }

// burst repeats a sound evenly dense for some seconds and stops at once. It gets twice as
// loud so many times on its way, and with again all that comes back after it.
func burst(seconds float32, doublings int, again bool, seed uint32) *Program {
	const count = 84
	w := &writer{state: seed}
	source, end, around := 0, int(seconds*Rate/2), float32(0)
	if again {
		source, around = w.line(), seconds
		w.whole(source, end, true)
		w.do(Keep, 0, 0, false)
		w.do(Add, 0, 0, false)
		w.do(Add, 0, 0, false)
		w.do(Store, source, 0, false)
	}
	groups := make([][]int, doublings+1)
	for i := range count {
		at := (float64(i) + w.random()) / count
		group := int(at*float64(doublings) + w.random()) // neighbors are in two groups, so that there are no steps
		groups[group] = append(groups[group], int(at*0.95*float64(end)))
	}
	sum, do := w.line(), Load
	for i, group := range groups {
		if i > 0 {
			w.do(Store, sum, 0, false)
			w.do(Load, sum, 0, false)
		}
		for _, delay := range group {
			w.do(do, source, max(delay, run), true)
			do = Add
		}
	}
	w.do(Store, sum, 0, false)
	if doublings == 0 {
		return w.program(sum, around)
	}
	itself := Operation{Add, source, end, true} // a swell ends in the sound itself
	return w.program(sum, around, itself, itself, itself)
}

// BloomingProgram sends a sound around through allpasses, in which it opens for 400 ms.
func BloomingProgram() *Program {
	w := &writer{}
	loop, soft := w.line(), w.line()
	w.whole(loop, run, false)
	w.do(Keep, 0, 0, false)
	w.do(Store, soft, 0, false)
	w.do(Load, soft, 0, false)
	w.do(Add, soft, 1, false) // a little less of the highs each time
	w.do(Add, 0, 0, false)
	w.do(Add, 0, 0, false)
	w.smear(13, 100, 2900, true)
	w.do(Store, loop, 0, false)
	length := 0
	for _, o := range w.operations {
		length += o.Delay
	}
	return w.program(loop, 1.25*float32(length)/(Rate/2)) // as measured: the tail outlives the mean way
}
