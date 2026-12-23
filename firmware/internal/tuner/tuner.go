// Package tuner tells the phone which note is played, and how
// far it is from it.
package tuner

import (
	"context"
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

const inputSize = 1 << 14 // 341 ms

// Tuner hears the input in the audio loop and works out the note on a
// goroutine of its own, so that the audio loop only copies. It runs while a
// phone watches it, and stops and lets the sound out again when the last one
// goes, even if its link dropped. A foot switch also starts and ends it.
type Tuner struct {
	mute  func(bool)
	state *service.State[*proto.TunerState]
	later service.Later

	mu       sync.Mutex // guards watchers, foot and the turning on and off
	watchers int
	foot     bool // a foot turned it on
	start    sync.Once
	wake     chan struct{}
	on       atomic.Bool
	session  atomic.Uint64 // counts the times the tuner was turned on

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

// Start has the reference and the mute as they were set last.
func (t *Tuner) Start(database *kv.DB) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.later.Database = database
	settings := &proto.TunerSettings{}
	if data, err := database.Get("tuner"); err == nil && protobuf.Unmarshal(data, settings) == nil && inRange(settings.Reference) {
		t.state.Change(func(state *proto.TunerState) {
			state.Settings.Reference, state.Settings.Mute = settings.Reference, settings.Mute
		})
	}
}

// inRange lets the reference go a semitone down or up, as old instruments have it.
func inRange(reference float32) bool { return reference >= 415 && reference <= 466 }

// Listen takes a block of the input. It is called in the audio loop, so it
// neither waits nor allocates.
func (t *Tuner) Listen(samples []float32) {
	if !t.on.Load() {
		return
	}
	w := t.written.Load()
	for i, v := range samples {
		t.input[(w+uint64(i))%inputSize] = v
	}
	t.written.Store(w + uint64(len(samples)))
}

func (t *Tuner) Watch(context context.Context, _ *emptypb.Empty, stream proto.TunerWatchServerStream) error {
	return t.follow(context, stream.Send)
}

// follow keeps the tuner running while it sends the state.
func (t *Tuner) follow(context context.Context, send func(*proto.TunerState) error) error {
	t.watching(1)
	defer t.watching(-1)
	return t.state.Watch(context, send)
}

// Set changes the reference and the mute. Whether the tuner runs is up to
// the watchers, so the on that it is sent is left out.
func (t *Tuner) Set(_ context.Context, settings *proto.TunerSettings) (*emptypb.Empty, error) {
	reference := settings.GetReference()
	if reference == 0 {
		reference = 440
	}
	if !inRange(reference) {
		return service.Answer(errors.New("the reference is from 415 to 466 Hz"))
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.state.Change(func(state *proto.TunerState) {
		state.Settings.Reference, state.Settings.Mute = reference, settings.GetMute()
	})
	t.mute(t.foot || t.on.Load() && settings.GetMute())
	data, err := protobuf.Marshal(&proto.TunerSettings{Reference: reference, Mute: settings.GetMute()})
	if err == nil && t.later.Database != nil {
		t.later.Put("tuner", data)
	}
	return service.Answer(err)
}

// Hold starts the tuner by foot, whether or not a phone shows it, and ends that. Meanwhile
// nobody hears the guitar.
func (t *Tuner) Hold(on bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if on == t.foot {
		return
	}
	t.foot = on
	change := 1
	if !on {
		change = -1
	}
	t.count(change)
	t.mute(t.foot || t.on.Load() && t.state.Get().GetSettings().GetMute())
}

func (t *Tuner) watching(change int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.count(change)
}

func (t *Tuner) count(change int) {
	t.watchers += change
	on := t.watchers > 0
	if on == t.on.Load() {
		return
	}
	t.state.Change(func(state *proto.TunerState) {
		state.Settings.On = on
		state.Note, state.Cents, state.Frequency = -1, 0, 0
	})
	if on {
		t.session.Add(1) // before on, so that run starts afresh
	}
	t.on.Store(on)
	if on {
		t.start.Do(func() { go t.run() })
		select {
		case t.wake <- struct{}{}:
		default:
		}
	}
	t.mute(t.foot || on && t.state.Get().GetSettings().GetMute())
}

func (t *Tuner) run() {
	for {
		if !t.on.Load() {
			<-t.wake
			continue
		}
		written := t.written.Load()
		// Fallen behind, the audio loop may have written over what is read.
		if s := t.session.Load(); s != t.seen || written-t.read > inputSize/2 {
			t.seen, t.read, t.shown = s, written, reading{note: -1}
			t.analyzer = newAnalyzer(440)
		}
		if r := float64(t.state.Get().GetSettings().GetReference()); r != t.analyzer.reference {
			t.analyzer.reference = r
			t.analyzer.show()
		}
		for ; t.read < written; t.read++ {
			if t.analyzer.step(t.input[t.read%inputSize]) {
				t.show(t.analyzer.now)
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// show tells the phone of a new note at once, and of a change within the
// note at most every 50 ms of sound, to keep Bluetooth quiet.
func (t *Tuner) show(reading reading) {
	reading.cents = math.Round(reading.cents*10) / 10
	reading.frequency = math.Round(reading.frequency*100) / 100
	now := t.analyzer.samples
	if reading == t.shown || reading.note == t.shown.note && now-t.shownAt < rate/20 {
		return
	}
	t.shown, t.shownAt = reading, now
	t.state.Change(func(state *proto.TunerState) {
		if state.GetSettings().GetOn() {
			state.Note, state.Cents, state.Frequency = int32(reading.note), float32(reading.cents), float32(reading.frequency)
		}
	})
}
