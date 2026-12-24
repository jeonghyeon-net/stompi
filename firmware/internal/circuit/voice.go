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
}

// NewVoice takes a design, NAME.net, and 2 or 4 steps a frame.
func NewVoice(name string, times int) *Voice { return &Voice{name: name, times: times} }

// turners has a goroutine that works out the numbers for knobs, one circuit after the other, since that takes a while.
var turners = sync.OnceValue(func() chan *Voice {
	turned := make(chan *Voice, 64)
	go func() {
		for v := range turned {
			v.circuit.Turn(v.places)
			v.busy.Store(false)
		}
	}()
	return turned
})

// Process plays samples as volts at the input of the circuit, and leaves what comes out as samples. The places of the
// knobs are from 0 to 1, in the order in which the netlist names them. The first call makes the circuit, before the
// audio loop has the block.
func (v *Voice) Process(samples []float32, places ...float32) {
	if v.circuit == nil {
		turners()
		v.places = slices.Clone(places)
		v.circuit = New(v.name, v.times, v.places)
	}
	if !slices.Equal(v.places, places) && v.busy.CompareAndSwap(false, true) {
		copy(v.places, places)
		select {
		case turners() <- v:
		default:
			v.places[0] = -1 // asks again in the next block
			v.busy.Store(false)
		}
	}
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
		v.circuit.Process(volts)
		for i := range volts {
			volts[i] *= 1 / Volts
		}
		if v.times == 4 {
			v.quad.Down(part, volts)
		} else {
			v.twice.Down(part, volts)
		}
	}
}

// Move sets the conductance of the resistor that moves with this number, for the next samples.
func (v *Voice) Move(number int, conductance float32) {
	if v.circuit != nil {
		v.circuit.Move(number, conductance)
	}
}
