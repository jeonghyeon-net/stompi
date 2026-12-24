package signal

import "math"

// Program is what a machine does with every frame. Of its lines, 0 holds what comes in,
// and the two others are heard.
type Program struct {
	Operations  []Operation
	Left, Right int
	Around      float32 // seconds in which a sound comes back to Keep, or 0
}

// Operation is one step of a program. A machine has one sum, and lines that hold what
// was stored in them some frames ago.
type Operation struct {
	Do          Do
	Line, Delay int  // what goes around has to stay for 8 frames at least
	Moves       bool // the delay does, with Turns
}

// Do is what an operation does. Halves are cut towards zero, so that a quiet tail dies
// sooner than a loud one.
type Do int

const (
	Load  Do = iota // half of what is in a line is the new sum
	Add             // half of it to the sum
	Smear           // sends the sum through an allpass with a gain of a half, Schroeder's
	Store           // the sum in a line
	Keep            // only a part of the sum
)

const (
	run      = 8       // frames of its clock that a machine does at a time
	room     = 1 << 16 // numbers in all lines
	loudest  = 4096    // of what comes in
	changing = 96      // runs in which it goes over to other delays
)

// operation is one with its places in the memory: of now, to come, and to write.
type operation struct{ do, at, to, into uint16 }

// Turns are what knobs may turn while a machine sounds.
type Turns struct {
	Longest float32 // seconds, before Stretch; moving delays beyond are silent, unless 0
	Stretch float32 // times the delays that move
	Decay   float32 // seconds to die by 60 dB, for programs that go around
}

// Machine is a reverb like the first small digital ones, which had no multiplier: it
// makes all from delays, sums and halves of whole numbers, at half the rate.
type Machine struct {
	program    *Program
	memory     []int16 // and the first ones once more, so that no run is torn
	operations []operation
	starts     []int   // of the lines
	silence    int     // where a line would be in which nothing is
	stretch    float32 // the most
	now        int
	turns, to  Turns
	keep       float32
	fade       int // runs since it began to go over, or 0
	rates      [2]Twice
	in         [2 * run]float32
	out        [2][2 * run]float32
	at         int // in both
}

// NewMachine makes one that has nothing in its memory.
func NewMachine(program *Program) *Machine {
	m := &Machine{
		program: program, memory: make([]int16, room+run), operations: make([]operation, len(program.Operations)),
		turns: Turns{Stretch: 1, Decay: 1}, to: Turns{Stretch: 1, Decay: 1}, keep: 1,
	}
	m.divide()
	m.aim()
	m.arrive()
	return m
}

// divide gives each line its place, and those that move all that is left.
func (m *Machine) divide() {
	lengths, moving := make([]int, len(m.program.Operations)+1), make([]bool, len(m.program.Operations)+1)
	fixed, free := 0, 0
	for _, o := range m.program.Operations {
		lengths[o.Line] = max(lengths[o.Line], o.Delay+1)
		moving[o.Line] = moving[o.Line] || o.Moves
	}
	for i, length := range lengths {
		if fixed += 2 * run; moving[i] {
			free += length
		} else {
			fixed += length
		}
	}
	m.stretch = float32(room-fixed) / float32(max(free, 1))
	end := 0
	m.starts = make([]int, len(lengths))
	for i, length := range lengths {
		if moving[i] {
			length = int(float32(length) * m.stretch)
		}
		end = (end + length + 2*run - 1) &^ (run - 1)
		m.starts[i] = end
	}
	m.silence = m.starts[len(lengths)-1] // no operation has the last line
}

// aim works out where the operations find what the knobs ask for.
func (m *Machine) aim() {
	m.turns = m.to
	for i, o := range m.program.Operations {
		delay := o.Delay
		if o.Moves {
			delay = max(int(float32(delay)*min(m.turns.Stretch, m.stretch)), run)
		}
		place := m.starts[o.Line] - delay
		if o.Moves && m.turns.Longest > 0 && float32(o.Delay) > m.turns.Longest*Rate/2 {
			place = m.silence
		}
		m.operations[i] = operation{uint16(o.Do), m.operations[i].at, uint16(place), uint16(m.starts[o.Line])}
	}
}

// arrive ends the change of the delays.
func (m *Machine) arrive() {
	m.fade = 0
	for i := range m.operations {
		m.operations[i].at = m.operations[i].to
	}
}

// Turn goes over to other delays without a click.
func (m *Machine) Turn(turns Turns) { m.to = turns }

// Process fills left and right with what the machine makes of the samples, a third of a
// millisecond later than its program says.
func (m *Machine) Process(left, right, samples []float32) {
	for i, v := range samples {
		if v != v {
			v = 0
		}
		m.in[m.at] = min(max(v, -1), 1) * loudest
		left[i], right[i] = m.out[0][m.at], m.out[1][m.at]
		if m.at++; m.at == len(m.in) {
			m.at = 0
			m.run()
		}
	}
}

// run does the program for the next frames of its clock.
func (m *Machine) run() {
	var slow [run]float32
	m.rates[0].Down(slow[:], m.in[:])
	first := (m.now + m.starts[0]) & (room - 1)
	for i, v := range slow {
		m.memory[first+i] = int16(v)
	}
	if first == 0 {
		copy(m.memory[room:], m.memory[:run])
	}
	if m.fade == 0 && m.turns != m.to {
		m.aim()
		m.fade = 1
	}
	var fade [run]int16
	if m.fade > 0 {
		for i := range fade {
			fade[i] = int16(((m.fade-1)*run + i) * math.MaxInt16 / (changing * run))
		}
	}
	m.keep += 0.05 * (Exp2(-10*m.program.Around*min(m.to.Stretch, m.stretch)/m.to.Decay) - m.keep)
	work(&m.memory[0], &m.operations[0], len(m.operations), m.now, &fade, int(m.keep*math.MaxInt16))
	if m.fade > 0 {
		if m.fade++; m.fade > changing {
			m.arrive()
		}
	}
	for side, line := range [2]int{m.program.Left, m.program.Right} {
		for i, v := range m.memory[(m.now+m.starts[line])&(room-1):][:run] {
			slow[i] = float32(v) / loudest
		}
		m.rates[side].Up(m.out[side][:], slow[:])
	}
	m.now = (m.now + run) & (room - 1)
}

// Clear forgets all that sounds.
func (m *Machine) Clear() {
	clear(m.memory)
	m.rates, m.in, m.out, m.at = [2]Twice{}, [2 * run]float32{}, [2][2 * run]float32{}, 0
}

// This is in machine_arm64.s.
//
//go:noescape
func work(memory *int16, operations *operation, count, now int, fade *[run]int16, keep int)
