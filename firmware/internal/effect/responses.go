package effect

import (
	"sync"
	"sync/atomic"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// responses plays the channels of an impulse response, and shapes them anew
// when knobs for that turn: away from the audio loop, since it takes a while.
type responses struct {
	file   [][]float32
	play   []*signal.Convolver
	make   func(h []float32, p []float32) []float32
	across [2][MaxFrames]float32

	knobs [8]float32 // that the responses were last made for
	count int
	busy  bool // from here to when they are ready
	ready atomic.Pointer[[]*signal.Response]
}

// makers has a goroutine that makes the responses, one after the other.
var makers = sync.OnceValue(func() chan *responses {
	c := make(chan *responses, 64)
	go func() {
		for r := range c {
			all := r.shaped(r.knobs[:r.count])
			r.ready.Store(&all)
		}
	}()
	return c
})

// load takes the channels of a file, room for responses of so many taps, and
// the knobs at which they are as in the file.
func (r *responses) load(file [][]float32, room int, make func(h []float32, p []float32) []float32, p ...float32) {
	makers()
	r.file, r.make = file, make
	r.knobs, r.count = padded(p), len(p)
	for _, h := range file {
		r.play = append(r.play, signal.NewConvolver(h, room))
	}
}

func (r *responses) shaped(p []float32) (all []*signal.Response) {
	for i, h := range r.file {
		all = append(all, r.play[min(i, len(r.play)-1)].Prepare(r.make(gentle.Clone(h), p)))
	}
	return all
}

// shape asks for the responses that the knobs want, and plays those that are
// ready.
func (r *responses) shape(p ...float32) {
	if all := r.ready.Load(); all != nil {
		for i, c := range r.play {
			c.Use((*all)[min(i, len(*all)-1)])
		}
		r.ready.Store(nil)
		r.busy = false
	}
	if r.busy || r.count == len(p) && [8]float32(r.knobs) == padded(p) {
		return
	}
	r.knobs, r.count = padded(p), len(p)
	select {
	case makers() <- r:
		r.busy = true
	default:
		r.count = 0 // later
	}
}

// convolve plays both sides through the response, or one. In a file of four
// channels each side goes to both: left to left, left to right, right to left
// and right to right.
func (r *responses) convolve(sides ...[]float32) {
	if len(r.play) < 4 {
		for i, x := range sides {
			r.play[i].Process(x)
		}
		return
	}
	left, right := sides[0], sides[1]
	n := len(left)
	toRight, toLeft := r.across[0][:n], r.across[1][:n]
	copy(toRight, left)
	copy(toLeft, right)
	for i, x := range [4][]float32{left, toRight, toLeft, right} {
		r.play[i].Process(x)
	}
	for i := range n {
		left[i] += toLeft[i]
		right[i] += toRight[i]
	}
}

func padded(p []float32) (all [8]float32) {
	copy(all[:], p)
	return all
}
