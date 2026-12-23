package rig

import (
	"cmp"
	"context"
	"errors"
	"log"
	"math"
	"slices"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// The knobs of a looper, by place.
const (
	loopSwitch = iota
	loopLevel
	loopFeedback
	loopSpeed
	loopDirection
	loopQuantize
)

// looping is the looper of the pedal, for whoever has locked r.mu.
type looping struct {
	liked     *proto.LooperSettings // replaced, not changed
	loopState *service.State[*proto.LooperState]
	told      []effect.LooperState // of all loopers, without their positions
	looks     int
	watched   bool  // somebody looks what they do until they are at rest
	used      bool  // since the start
	pushed    press // the button of the pedal
}

func newLooping() looping {
	return looping{loopState: service.NewState(&proto.LooperState{}), liked: &proto.LooperSettings{
		Start: proto.LooperSettings_COUNTED, Count: 1, Bars: 4, Beats: 4, Click: proto.LooperSettings_COUNT, ClickLevel: -12,
		Threshold: -40, Fade: 3, Feedback: 100}}
}

// looper is the slot that says how the looper of the pedal plays: one on the board, or the
// one behind it.
func (r *Rig) looper() *effect.Slot {
	if at := slices.IndexFunc(r.chain.Slots, r.isLooper); at >= 0 {
		return r.chain.Slots[at]
	}
	return r.engine.Knobs
}

func (r *Rig) isLooper(slot *effect.Slot) bool { return slot.Block == effect.Block(r.engine.Looper) }

// pressLooper has the looper do something as if at a time.
func (r *Rig) pressLooper(press effect.LooperPress, at time.Time) {
	if slot := r.looper(); !slot.On() {
		slot.Switch(true) // who presses wants to hear it
	}
	r.used = true
	r.engine.Press(press, at)
	r.watchLoopers()
}

// loop does what a target asks of the looper.
func (r *Rig) loop(target *proto.Target) {
	switch target.Action {
	case proto.Target_LOOP_HALF, proto.Target_LOOP_REVERSE:
		knob := loopSpeed
		if target.Action == proto.Target_LOOP_REVERSE {
			knob = loopDirection
		}
		r.turnLooper(knob, 1-r.looper().Get(knob))
	case proto.Target_LOOP_UNDO:
		r.pressLooper([]effect.LooperPress{effect.PressUndoSwitch, effect.PressUndo, effect.PressRedo}[min(target.Number, 2)], r.moment)
	case proto.Target_LOOP_PLAY:
		r.pressLooper([]effect.LooperPress{effect.PressPlaySwitch, effect.PressStop}[min(target.Number, 1)], r.moment)
	default:
		r.pressLooper(map[proto.Target_Action]effect.LooperPress{
			proto.Target_LOOP:        effect.PressSwitch,
			proto.Target_LOOP_RECORD: effect.PressRecordSwitch,
			proto.Target_LOOP_CLEAR:  effect.PressClear,
			proto.Target_LOOP_ONCE:   effect.PressOnce,
		}[target.Action], r.moment)
	}
}

func ofLooper(target *proto.Target) bool {
	return target.Action >= proto.Target_LOOP_RECORD && target.Action <= proto.Target_LOOP_CLEAR ||
		target.Action >= proto.Target_LOOP_UNDO && target.Action <= proto.Target_LOOP_REVERSE
}

// litLoop reports whether what a target does goes on.
func (r *Rig) litLoop(target *proto.Target) bool {
	state := r.engine.Looper.State()
	switch target.Action {
	case proto.Target_LOOP:
		return state.Mode != effect.LooperEmpty && state.Mode != effect.LooperStopped
	case proto.Target_LOOP_RECORD:
		return state.Mode >= effect.LooperCounting && state.Mode <= effect.LooperRecording || state.Mode == effect.LooperOverdubbing || state.Waits
	case proto.Target_LOOP_PLAY:
		return state.Mode == effect.LooperPlaying || state.Mode == effect.LooperOverdubbing
	case proto.Target_LOOP_UNDO:
		return state.Undone > 0
	case proto.Target_LOOP_ONCE:
		return state.Once
	case proto.Target_LOOP_HALF:
		return r.looper().Get(loopSpeed) > 0.5
	case proto.Target_LOOP_REVERSE:
		return r.looper().Get(loopDirection) > 0.5
	}
	return false
}

// worksLooper is what a switch does in the mode for the looper. The last one may wait whether
// it is held for the next mode, and nobody needs undo in time.
func (r *Rig) worksLooper(number int) *proto.Target {
	all := []proto.Target_Action{proto.Target_LOOP, proto.Target_LOOP_PLAY, proto.Target_LOOP_CLEAR, proto.Target_LOOP_ONCE,
		proto.Target_LOOP_HALF, proto.Target_LOOP_REVERSE, proto.Target_TAP}
	switch last := min(r.count()-1, len(all)); {
	case number == last && number > 0:
		return &proto.Target{Action: proto.Target_LOOP_UNDO}
	case number < last || number == 0:
		return &proto.Target{Action: all[number]}
	}
	return nil
}

// loops reports whether somebody who goes through the modes wants that for the looper.
func (r *Rig) loops() bool { return r.used || r.looper() != r.engine.Knobs }

// turnLooper turns a knob of the looper, on the board or behind it.
func (r *Rig) turnLooper(knob int, value float32) {
	slot := r.looper()
	if slot.Get(knob) == value {
		return
	}
	slot.Set(knob, value)
	if slot == r.engine.Knobs {
		r.keepLooper()
	} else {
		r.keepKnob(slot, uint32(knob), proto.Reach_AUTO)
		r.sync(func(state *proto.RigState) { state.Changed = true })
	}
	r.tellLooper()
	r.watchLoopers()
}

func (r *Rig) readLooper() {
	if data, err := r.database.Get("looper"); err == nil {
		liked := &proto.LooperSettings{}
		if err := protobuf.Unmarshal(data, liked); err != nil {
			log.Print("looper: ", err)
			return
		}
		r.liked = liked
		for knob, value := range knobsOfLooper(liked) {
			r.engine.Knobs.Set(knob, value)
		}
	}
}

func knobsOfLooper(settings *proto.LooperSettings) map[int]float32 {
	on := map[bool]float32{true: 1}
	return map[int]float32{loopLevel: settings.Level, loopFeedback: settings.Feedback, loopSpeed: on[settings.Half],
		loopDirection: on[settings.Reverse], loopQuantize: float32(settings.Quantize)}
}

// keepLooper keeps the settings, with the knobs of the looper behind the board.
func (r *Rig) keepLooper() {
	r.liked = r.settingsOf(r.engine.Knobs)
	if data, err := protobuf.Marshal(r.liked); err != nil {
		log.Print("looper: ", err)
	} else if r.database != nil {
		r.later.Put("looper", data)
	}
}

// settingsOf are the settings with the knobs of a slot.
func (r *Rig) settingsOf(slot *effect.Slot) *proto.LooperSettings {
	settings := protobuf.CloneOf(r.liked)
	settings.Level, settings.Feedback = slot.Get(loopLevel), slot.Get(loopFeedback)
	settings.Half, settings.Reverse = slot.Get(loopSpeed) > 0.5, slot.Get(loopDirection) > 0.5
	settings.Quantize = uint32(slot.Get(loopQuantize))
	return settings
}

// configureLooper tells the engine what the player likes.
func (r *Rig) configureLooper() {
	liked := r.liked
	count := liked.Count * liked.Beats
	if count == 0 {
		count = 2
	}
	r.engine.Looper.Configure(effect.LooperSettings{Start: int(liked.Start), Count: int(count), Bars: int(liked.Bars), Beats: int(liked.Beats),
		Overdubs: liked.Overdubs, Overdub: int(liked.Overdub), Click: int(liked.Click), Loudness: liked.ClickLevel,
		Threshold: liked.Threshold, Stop: int(liked.Stop), Fade: liked.Fade})
}

// watchLoopers looks every moment what the loopers do, and tells the app and the lights of
// the switches, until nothing changes any more without a foot.
func (r *Rig) watchLoopers() {
	if r.watched {
		return
	}
	r.watched = true
	go func() {
		const moment, rest = 20 * time.Millisecond, 15
		for quiet := 0; quiet < rest; quiet++ {
			time.Sleep(moment)
			r.mu.Lock()
			if r.lookAtLoopers() {
				quiet = 0
			}
			if quiet == rest-1 {
				r.watched = false
			}
			r.mu.Unlock()
		}
	}()
}

// lookAtLoopers reports whether something may still change by itself.
func (r *Rig) lookAtLoopers() (busy bool) {
	states := []effect.LooperState{r.engine.Looper.State()}
	for _, slot := range r.chain.Slots {
		if looper, ok := slot.Block.(*effect.Looper); ok && !r.isLooper(slot) {
			states = append(states, looper.State())
		}
	}
	for i := range states {
		state := &states[i]
		moves := state.Mode >= effect.LooperCounting && state.Mode <= effect.LooperRecording
		busy = busy || moves || state.Stopping || state.Waits || state.Once
		state.Position = 0
		if r.looks++; r.looks%5 != 0 && i < len(r.told) && r.told[i].Mode == state.Mode {
			state.Guitar = r.told[i].Guitar // a phone need not see it move so often
		}
	}
	if !slices.Equal(states, r.told) {
		r.told = states
		r.tellLooper()
		r.sync(func(*proto.RigState) {})
		busy = true
	}
	return busy
}

// tellLooper tells the app what the looper of the pedal does.
func (r *Rig) tellLooper() {
	now := r.engine.Looper.State()
	seconds := func(frames float32) float32 { return frames / effect.Rate }
	next := &proto.LooperState{Mode: proto.LooperState_Mode(now.Mode), Position: seconds(float32(now.Position)), Length: seconds(float32(now.Length)),
		Beat: seconds(now.Beat), Speed: now.Speed, Layers: uint32(now.Layers), Undone: uint32(now.Undone), Cleared: now.Cleared,
		Stopping: now.Stopping, Waits: now.Waits, Once: now.Once, Settings: r.settingsOf(r.looper())}
	if now.Mode == effect.LooperArmed {
		next.Guitar = float32(20 * math.Log10(float64(max(now.Guitar, 1e-5))))
	}
	r.loopState.Change(func(state *proto.LooperState) {
		protobuf.Reset(state)
		protobuf.Merge(state, next)
	})
}

// loopOf is what a looper has on its tape, for its block, and what its switch says.
func loopOf(slot *effect.Slot) (loop *proto.Loop, does float32) {
	looper, ok := slot.Block.(*effect.Looper)
	if !ok {
		return nil, 0
	}
	state := looper.State()
	loop = &proto.Loop{Layered: state.Layers > 0 || state.Undone > 0, Undone: state.Undone > 0}
	if state.Mode >= effect.LooperPlaying {
		loop.Seconds = float32(state.Length) / effect.Rate
	}
	does = [...]float32{effect.LooperCounting: float32(effect.PressRecord), effect.LooperArmed: float32(effect.PressRecord),
		effect.LooperRecording: float32(effect.PressRecord), effect.LooperPlaying: float32(effect.PressPlay),
		effect.LooperOverdubbing: float32(effect.PressOverdub), effect.LooperStopped: 0}[state.Mode]
	return loop, does
}

// Push is a foot on the button of the pedal, or off it. It reports whether that works the
// looper.
func (r *Rig) Push(down bool, at time.Time) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !down {
		r.pushed.id = 0
	} else if r.liked.Button {
		r.pressLooper(effect.PressSwitch, at)
		r.holdLooper(&r.pushed)
		r.sync(func(*proto.RigState) {})
	}
	return r.liked.Button
}

// aLoopPress is how long a foot stays on the one switch of the looper to undo or clear.
const aLoopPress = time.Second

func (r *Rig) holdLooper(held *press) {
	r.presses++
	id := r.presses
	held.id = id
	r.after(aLoopPress, func() { r.queue.put(arrival{long: id}) })
}

// Looper is the service of the looper.
func (r *Rig) Looper() proto.LooperHandler { return looperService{r} }

type looperService struct{ rig *Rig }

func (s looperService) Watch(context context.Context, _ *emptypb.Empty, stream proto.LooperWatchServerStream) error {
	r := s.rig
	tell := func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.tellLooper()
	}
	tell() // where it is now
	go func() {
		// the clock of the phone is another one
		for ticker := time.NewTicker(5 * time.Second); ; {
			select {
			case <-ticker.C:
				tell()
			case <-context.Done():
				ticker.Stop()
				return
			}
		}
	}()
	return r.loopState.Watch(context, stream.Send)
}

func (s looperService) Configure(_ context.Context, settings *proto.LooperSettings) (*emptypb.Empty, error) {
	r := s.rig
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, number := range []float32{settings.ClickLevel, settings.Threshold, settings.Fade, settings.Level, settings.Feedback} {
		if number != number {
			return service.Answer(errors.New("that is not a number"))
		}
	}
	next := protobuf.CloneOf(settings)
	next.Count, next.Bars, next.Beats = min(next.Count, 8), min(next.Bars, 64), min(max(cmp.Or(next.Beats, 4), 2), 7)
	next.ClickLevel, next.Threshold = min(max(next.ClickLevel, -40), 0), min(max(next.Threshold, -50), -20)
	next.Fade = min(max(next.Fade, 0.5), 10)
	r.liked = next
	knobs := knobsOfLooper(next)
	for knob := loopLevel; knob <= loopQuantize; knob++ {
		r.turnLooper(knob, r.looper().Kind.Parameters[knob].Fit(knobs[knob]))
	}
	r.keepLooper()
	r.configureLooper()
	r.tellLooper()
	return service.Answer(nil)
}
