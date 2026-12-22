package effect

import (
	"hash/maphash"
	"sync"
	"sync/atomic"

	"github.com/jeonghyeon-net/stompi/firmware/internal/gentle"
	"github.com/jeonghyeon-net/stompi/firmware/internal/shared"
	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

// responses plays the channels of an impulse response, and shapes them anew
// when knobs for that turn: away from the audio loop, since it takes a while.
type responses struct {
	*recipe
	file   *impulse
	plan   signal.Plan
	play   []*signal.Convolver
	across [2][MaxFrames]float32

	seen  shape    // where the knobs are
	still int      // frames since they turned
	shape shape    // that the responses were last made for
	last  *variant // the ones made last
	busy  bool     // from here to when they are ready
	ready atomic.Pointer[reshaped]
}

// recipe is how a kind of block shapes a response.
type recipe struct {
	sides int                                                 // at least, each with a convolver
	knobs []int                                               // that shape it
	room  func(taps int) (least, most int)                    // that it makes of a file: as many at least, and at most
	taps  func(taps int, p shape) int                         // how many it makes
	make  func(h []float32, p shape, file *impulse) []float32 // of a channel, which stays as it is
}

// shape is where the knobs of a recipe are.
type shape [4]float32

// impulse is a file of an impulse response, which all blocks that play it share.
type impulse struct {
	hash     uint64
	channels [][]float32
	dying    float64 // the frames in which it falls by 60 dB
}

// variant is the responses for the channels of a file, which the blocks with the
// same knobs share.
type variant struct{ responses []*signal.Response }

// reshaped is responses to go over to, with the past that each side needs.
type reshaped struct {
	*variant
	past [][][]float32
}

type variantKey struct {
	*recipe
	hash uint64
	shape
}

var (
	impulses shared.Things[uint64, impulse]
	variants shared.Things[variantKey, variant]
	seed     = maphash.MakeSeed()
)

// makers has a goroutine that makes the responses, one after the other.
var makers = sync.OnceValue(func() chan *responses {
	c := make(chan *responses, 64)
	go func() {
		for r := range c {
			before := r.last
			r.last = r.variant()
			next := &reshaped{variant: r.last}
			for i := range r.play {
				next.past = append(next.past, r.last.of(i).Past(before.of(i)))
			}
			r.ready.Store(next)
		}
	}()
	return c
})

// load takes a file. What plays it is made for the first block of sound, which
// is before the audio loop has it, see Slot.Warm.
func (r *responses) load(data []byte, recipe *recipe) error {
	var hash maphash.Hash
	hash.SetSeed(seed)
	for part := range gentle.Pieces(data) {
		_, _ = hash.Write(part) // never fails
	}
	file, err := impulses.Get(hash.Sum64(), func() (*impulse, error) {
		channels, err := signal.ReadImpulse(data)
		if err != nil {
			return nil, err
		}
		return &impulse{hash.Sum64(), channels, decay(channels[0])}, nil
	})
	if err != nil {
		return err
	}
	makers()
	r.recipe, r.file = recipe, file
	r.plan = signal.NewPlan(recipe.room(len(file.channels[0])))
	return nil
}

func (r *responses) variant() *variant {
	all, _ := variants.Get(variantKey{r.recipe, r.file.hash, r.shape}, func() (*variant, error) {
		all := &variant{}
		for _, h := range r.file.channels {
			all.responses = append(all.responses, r.plan.Prepare(r.make(h, r.shape, r.file)))
		}
		return all, nil
	})
	return all
}

// of returns the response of a convolver: one channel is for both sides.
func (v *variant) of(i int) *signal.Response { return v.responses[min(i, len(v.responses)-1)] }

// A response of more taps than long is made only once the knobs stand still for a
// while, in frames: it takes as much memory as many models.
const (
	long  = 2 * Rate
	pause = Rate / 4
)

// turn asks for the responses that the knobs want in the next frames, and plays
// those that are ready.
func (r *responses) turn(p []float32, frames int) {
	if next := r.ready.Load(); next != nil {
		for i, c := range r.play {
			c.Use(next.of(i), next.past[i])
		}
		r.ready.Store(nil)
		r.busy = false
	}
	shape := r.wanted(func(i int) float32 { return p[i] })
	if r.still += frames; r.seen != shape {
		r.seen, r.still = shape, 0
	}
	waits := r.still < pause && len(r.file.channels[0]) > long
	if r.busy || r.play != nil && (r.shape == shape || waits) {
		return
	}
	before := r.shape
	r.shape = shape
	if r.play == nil {
		r.last = r.variant()
		for i := range max(r.sides, len(r.file.channels)) {
			r.play = append(r.play, signal.NewConvolver(r.last.of(i)))
		}
		return
	}
	select {
	case makers() <- r:
		r.busy = true
	default:
		r.shape = before // later
	}
}

func (r *responses) wanted(knob func(int) float32) (s shape) {
	for i, k := range r.knobs {
		s[i] = knob(k)
	}
	return s
}

// holds counts the memory for where the knobs are, also what is not made yet.
func (r *responses) holds(knob func(int) float32) (memory map[any]int, streamed int) {
	if r.file == nil {
		return nil, 0
	}
	shape, channels, taps := r.wanted(knob), len(r.file.channels), len(r.file.channels[0])
	response, own, streamed := r.plan.Size(r.taps(taps, shape), Frames)
	sides := max(r.sides, channels)
	return map[any]int{
		r.file:                                   4 * taps * channels,
		variantKey{r.recipe, r.file.hash, shape}: response * channels,
		r:                                        own * sides,
	}, streamed * sides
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
