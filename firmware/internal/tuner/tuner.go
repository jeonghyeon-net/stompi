// Package tuner tells the phone which note the guitar or bass plays, and how
// far it is from it.
package tuner

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	"google.golang.org/protobuf/types/known/emptypb"
)

const inputSize = 1 << 14 // 341 ms

// Tuner hears the input in the audio loop and works out the note on a
// goroutine of its own, so that the audio loop only copies.
type Tuner struct {
	mute  func(bool)
	state *service.State[*proto.TunerState]

	mu      sync.Mutex // one Set at a time
	start   sync.Once
	wake    chan struct{}
	on      atomic.Bool
	session atomic.Uint64 // counts the times the tuner was turned on

	input   [inputSize]float32
	written atomic.Uint64

	// Only the goroutine that analyzes uses these.
	read, seen uint64
	analyzer   *analyzer
	shown      reading
	shownAt    int
}

// New makes a tuner that is off. mute silences the output.
func New(mute func(bool)) *Tuner {
	return &Tuner{
		mute:  mute,
		state: service.NewState(&proto.TunerState{Settings: &proto.TunerSettings{Reference: 440}, Note: -1}),
		wake:  make(chan struct{}, 1),
	}
}

// Listen takes a block of the input. It is called in the audio loop, so it
// neither waits nor allocates.
func (t *Tuner) Listen(x []float32) {
	if !t.on.Load() {
		return
	}
	w := t.written.Load()
	for i, v := range x {
		t.input[(w+uint64(i))%inputSize] = v
	}
	t.written.Store(w + uint64(len(x)))
}

func (t *Tuner) Watch(ctx context.Context, _ *emptypb.Empty, stream proto.TunerWatchServerStream) error {
	return t.state.Watch(ctx, stream.Send)
}

func (t *Tuner) Set(_ context.Context, s *proto.TunerSettings) (*emptypb.Empty, error) {
	reference := s.GetReference()
	if reference == 0 {
		reference = 440
	}
	if !(reference >= 435 && reference <= 445) {
		return service.Answer(errors.New("the reference is from 435 to 445 Hz"))
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state.Change(func(n *proto.TunerState) {
		n.Settings = &proto.TunerSettings{On: s.GetOn(), Reference: reference, Mute: s.GetMute()}
		if !s.GetOn() {
			n.Note, n.Cents, n.Frequency = -1, 0, 0
		}
	})
	turned := s.GetOn() && !t.on.Load()
	if turned {
		t.session.Add(1) // before on, so that run starts afresh
	}
	t.on.Store(s.GetOn())
	if turned {
		t.start.Do(func() { go t.run() })
		select {
		case t.wake <- struct{}{}:
		default:
		}
	}
	t.mute(s.GetOn() && s.GetMute())
	return service.Answer(nil)
}

func (t *Tuner) run() {
	for {
		if !t.on.Load() {
			<-t.wake
			continue
		}
		w := t.written.Load()
		// Fallen behind, the audio loop may have written over what is read.
		if s := t.session.Load(); s != t.seen || w-t.read > inputSize/2 {
			t.seen, t.read, t.shown = s, w, reading{note: -1}
			t.analyzer = newAnalyzer(440)
		}
		if r := float64(t.state.Get().GetSettings().GetReference()); r != t.analyzer.reference {
			t.analyzer.reference = r
			t.analyzer.show()
		}
		for ; t.read < w; t.read++ {
			if t.analyzer.step(t.input[t.read%inputSize]) {
				t.show(t.analyzer.now)
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// show tells the phone of a new note at once, and of a change within the
// note at most every 50 ms of sound, to keep Bluetooth quiet.
func (t *Tuner) show(r reading) {
	r.cents = math.Round(r.cents*10) / 10
	r.frequency = math.Round(r.frequency*100) / 100
	now := t.analyzer.samples
	if r == t.shown || r.note == t.shown.note && now-t.shownAt < rate/20 {
		return
	}
	t.shown, t.shownAt = r, now
	t.state.Change(func(n *proto.TunerState) {
		if n.GetSettings().GetOn() {
			n.Note, n.Cents, n.Frequency = int32(r.note), float32(r.cents), float32(r.frequency)
		}
	})
}
