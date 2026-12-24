package circuit

import (
	"slices"
	"sync"
	"sync/atomic"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// A Voice plays a circuit in the audio loop, at two or four steps for each frame, and turns its knobs.
type Voice struct {
	name    string
	times   int
	circuit *Circuit
	quad    signal.Quad
	twice   signal.Twice
	volts   [256]float32
	places  []float32 // of the knobs, that the numbers are for or worked out for
	busy    atomic.Bool
	moves   [8][]float32
	moving  bool
}

// NewVoice takes a design, NAME.net, and 2 or 4 steps a frame.
func NewVoice(name string, times int) *Voice { return &Voice{name: name, times: times} }

// turners has a goroutine that works out the numbers for knobs, one circuit after the other, since that takes a while.
var turners = sync.OnceValue(func() chan interface{ turn() } {
	turned := make(chan interface{ turn() }, 64)
	go func() {
		for v := range turned {
			v.turn()
		}
	}()
	return turned
})

// ask has a circuit turned to new places, unless it still is at work.
func ask(circuit interface{ turn() }, places, wanted []float32, busy *atomic.Bool) {
	if slices.Equal(places, wanted) || !busy.CompareAndSwap(false, true) {
		return
	}
	copy(places, wanted)
	select {
	case turners() <- circuit:
	default:
		places[0] = -1 // asks again in the next block
		busy.Store(false)
	}
}

func (v *Voice) turn() {
	v.circuit.Turn(v.places)
	v.busy.Store(false)
}

// Process plays samples as volts at the input of the circuit, and leaves what comes out as samples. The places of the
// knobs are from 0 to 1, in the order in which the netlist names them. The first call makes the circuit, before the
// audio loop has the block.
func (v *Voice) Process(samples []float32, places ...float32) {
	if v.circuit == nil {
		turners()
		v.places = slices.Clone(places)
		v.circuit = New(v.name, v.times, v.places)
	}
	ask(v, v.places, places, &v.busy)
	first := 0
	for part := range slices.Chunk(samples, len(v.volts)/v.times) {
		volts := v.volts[:v.times*len(part)]
		if v.times == 4 {
			v.quad.Up(volts, part)
		} else {
			v.twice.Up(volts, part)
		}
		for i := range volts {
			volts[i] *= Volts
		}
		v.play(volts, first)
		first += len(part)
		for i := range volts {
			volts[i] *= 1 / Volts
		}
		if v.times == 4 {
			v.quad.Down(part, volts)
		} else {
			v.twice.Down(part, volts)
		}
	}
	v.moves, v.moving = [8][]float32{}, false
}

// Move takes the conductances of the resistor that moves with this number, one for each frame of the next Process.
func (v *Voice) Move(number int, conductances []float32) {
	v.moves[number], v.moving = conductances, true
}

// play steps through volts, of which some are for each frame, and moves what moves.
func (v *Voice) play(volts []float32, first int) {
	if !v.moving {
		v.circuit.Process(volts)
		return
	}
	for frame := range len(volts) / v.times {
		for number, conductances := range v.moves {
			if conductances != nil {
				v.circuit.Move(number, conductances[first+frame])
			}
		}
		v.circuit.Process(volts[frame*v.times:][:v.times])
	}
}
