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
	wide   bool // it plays both sides, also of a file with one channel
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
	sides int                                                            // at least, each with a convolver
	knobs []int                                                          // that shape it
	room  func(taps int) (least, most int)                               // that it makes of a file: as many at least, and at most
	taps  func(taps int, knobs shape) int                                // how many it makes
	make  func(response []float32, knobs shape, file *impulse) []float32 // of a channel, which stays as it is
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
	wanted := make(chan *responses, 64)
	go func() {
		for responses := range wanted {
			before := responses.last
			responses.last = responses.variant()
			next := &reshaped{variant: responses.last}
			for i := range responses.play {
				next.past = append(next.past, responses.last.of(i).Past(before.of(i)))
			}
			responses.ready.Store(next)
		}
	}()
	return wanted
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
	r.hold(file, recipe)
	return nil
}

func (r *responses) hold(file *impulse, recipe *recipe) {
	makers()
	r.recipe, r.file = recipe, file
	r.plan = signal.NewPlan(recipe.room(len(file.channels[0])))
}

func (r *responses) variant() *variant {
	all, _ := variants.Get(variantKey{r.recipe, r.file.hash, r.shape}, func() (*variant, error) {
		all := &variant{}
		for _, response := range r.file.channels {
			all.responses = append(all.responses, r.plan.Prepare(r.make(response, r.shape, r.file)))
		}
		return all, nil
	})
	return all
}

// of returns the response of a convolver: one channel is for both sides.
func (v *variant) of(index int) *signal.Response { return v.responses[min(index, len(v.responses)-1)] }

// A response of more taps than long is made only once the knobs stand still for a
// while, in frames: it takes as much memory as many models.
const (
	long  = 2 * Rate
	pause = Rate / 4
)

// turn asks for the responses that the knobs want in the next frames, and plays
// those that are ready.
func (r *responses) turn(knobs []float32, frames int) {
	if next := r.ready.Load(); next != nil {
		for i, convolver := range r.play {
			convolver.Use(next.of(i), next.past[i])
		}
		r.ready.Store(nil)
		r.busy = false
	}
	shape := r.wanted(func(index int) float32 { return knobs[index] })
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
		for i := range r.convolvers() {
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

func (r *responses) convolvers() int {
	if r.wide {
		return max(2, len(r.file.channels))
	}
	return max(r.sides, len(r.file.channels))
}

func (r *responses) wanted(knob func(int) float32) (now shape) {
	for i, k := range r.knobs {
		now[i] = knob(k)
	}
	return now
}

// holds counts the memory for where the knobs are, also what is not made yet.
func (r *responses) holds(knob func(int) float32) (memory map[any]int, streamed int) {
	if r.file == nil {
		return nil, 0
	}
	shape, channels, taps := r.wanted(knob), len(r.file.channels), len(r.file.channels[0])
	response, own, streamed := r.plan.Size(r.taps(taps, shape), Frames)
	sides := r.convolvers()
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
		for i, samples := range sides {
			r.play[i].Process(samples)
		}
		return
	}
	left, right := sides[0], sides[1]
	count := len(left)
	toRight, toLeft := r.across[0][:count], r.across[1][:count]
	copy(toRight, left)
	copy(toLeft, right)
	for i, samples := range [4][]float32{left, toRight, toLeft, right} {
		r.play[i].Process(samples)
	}
	for i := range count {
		left[i] += toLeft[i]
		right[i] += toRight[i]
	}
}
