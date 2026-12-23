package rig

import (
	"log"
	"math"
	"slices"
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

const (
	usualSwitches, mostSwitches = 4, 10
	pedals                      = 8 // expression pedals
	bySwitch                    = pedals + 1
)

// feet is what the controllers do. Presses change the chain with r.mu locked. Expression
// pedals do without it, since one may send a thousand messages a second: they
// use only what is atomic.
type feet struct {
	queue    *queue
	after    func(time.Duration, func())
	learner  atomic.Pointer[learner]
	courses  atomic.Pointer[courses]
	treadles [pedals]treadle
	volume   atomic.Uint32 // by foot, float32 bits
	mover    atomic.Int32  // of the volume: an expression pedal from 1, bySwitch, or 0 for none
	showing  atomic.Bool   // the app will be told where the knobs are

	// The rest is for whoever has locked r.mu.
	mode        proto.Mode
	bank        int
	tuning      bool
	controls    *proto.Controls     // as they were set: replaced, not changed
	lessons     *lessons            // of the controls
	controllers []*proto.Controller // also replaced
	moment      time.Time           // of the press that is obeyed
	sender      string              // of that press, empty for the app
	quieter     string              // the controller with the switch that moved the volume
	missed      time.Time           // since when the one that moved the volume is gone
	pressed     []press             // the switches that are held
	waiting     *press              // may become a long one, or one of two
	presses     int                 // that waited until now
	arrived     *proto.Target       // what a foot pressed last on a controller
	arrivals    uint32              // how often one did

	heard map[trigger]*sound // by the message without its value, only for the goroutine that obeys
}

func newFeet() feet {
	return feet{queue: newQueue(), after: func(wait time.Duration, do func()) { time.AfterFunc(wait, do) }, controls: &proto.Controls{}, lessons: &lessons{}, heard: map[trigger]*sound{}}
}

// treadle is where an expression pedal is.
type treadle struct {
	position atomic.Uint32 // from 0 at the heel to 1, float32 bits
	known    atomic.Bool   // it has moved
	lifted   atomic.Bool   // the foot has left the heel
	source   string
	first    float32
	came     bool // first is there
	used     bool // it has moved something
}

// courses is what the messages and the expression pedals lead to, ready for use.
type courses struct {
	channel uint32
	learned *lessons
	pedals  [pedals]course
}

// lessons are the controls that were learned, by sort and number of their messages.
type lessons [3][128][]learned

type learned struct {
	control *proto.Control
	channel uint32 // 0 for all
	silent  bool   // it only comes with the one that counts
}

func (l learned) hears(trigger trigger) bool { return l.channel == 0 || l.channel == trigger.channel }

// course is what an expression pedal moves.
type course struct {
	moves []move
	curve float64
	takes time.Duration
}

type move struct {
	target *proto.Target
	slot   *effect.Slot
}

// Receive takes a message from a controller. It never waits.
func (r *Rig) Receive(source string, message midi.Message) {
	r.queue.put(arrival{source: source, message: message, at: time.Now()})
}

// obeyAll does what the messages ask, one after the other.
func (r *Rig) obeyAll() {
	for {
		r.obey(r.queue.take())
	}
}

func (r *Rig) obey(arrival arrival) {
	var err error
	switch status := arrival.message.Status; {
	case arrival.left:
		r.release(arrival.source)
	case arrival.missed:
		r.giveUp(arrival)
	case arrival.long > 0:
		err = r.pressLong(arrival.long)
	case status == 0xf8:
		r.mu.Lock()
		r.tick(arrival.source, arrival.at)
		r.mu.Unlock()
	case status == 0xf2 || status >= 0xfa && status <= 0xfc:
		r.mu.Lock()
		r.song(arrival.source, arrival.message, arrival.at)
		r.mu.Unlock()
	case status >= 0x80 && status < 0xe0:
		err = r.follow(arrival)
	}
	if err != nil {
		log.Printf("controller: %v", err)
	}
}

// sound is the last message with a number, on a channel.
type sound struct {
	source string
	at     time.Time
	value  uint32
	lifts  bool   // it told when the foot went
	strong uint32 // the last value that a switch may send
	moves  bool   // it has values as only an expression pedal sends
	bypass uint32 // how to undo that it switched the bypass, 1 for on and 2 for off
}

// echo is how long the same message from another way is taken for the same press: a
// controller may be connected by Bluetooth and by a cable.
const echo = 200 * time.Millisecond

// none is no value of a message.
const none = 128

func (r *Rig) follow(arrival arrival) error {
	trigger, ok := triggerOf(arrival.message)
	courses := r.courses.Load()
	if !ok || courses.channel > 0 && courses.channel != trigger.channel {
		return nil
	}
	last := r.lastOf(trigger)
	held := !last.moves && r.holds(arrival.source, trigger)
	if last.source != arrival.source {
		switch mine := (sound{source: arrival.source, value: none}); {
		case arrival.at.Sub(last.at) >= echo:
			*last = mine
		case held: // the foot goes from the switch of this controller, whatever another one sends
			last = &mine
		default:
			return nil
		}
	}
	before := *last
	inside := func(value uint32) bool { return value > 0 && value < 127 }
	last.moves = last.moves || trigger.sort == proto.Trigger_CONTROL_CHANGE && inside(before.value) && inside(trigger.value) && before.value != trigger.value
	if trigger.value == 0 && before.value > 0 && before.value != none && arrival.at.Sub(before.at) < aLoopPress {
		last.lifts = true // one that only turns waits for the next press
	}
	arrival.lifts = last.lifts
	last.at, last.value = arrival.at, trigger.value
	if trigger.value >= 64 {
		last.strong = trigger.value
	}
	if learner := r.learner.Load(); learner != nil && !held {
		learner.hear(arrival.source, trigger, arrival.at)
		return nil
	}
	// another controller may send the same on another channel, which nobody taught
	if all := courses.learned[trigger.sort][trigger.number]; slices.ContainsFunc(all, func(one learned) bool { return one.hears(trigger) }) {
		return r.followLearned(arrival, trigger, all)
	}
	return r.followUsual(arrival, trigger, before, last)
}

func (r *Rig) lastOf(trigger trigger) *sound {
	trigger.value = 0
	last := r.heard[trigger]
	if last == nil {
		last = &sound{}
		r.heard[trigger] = last
	}
	return last
}

// trigger is a message as it can be learned.
type trigger struct {
	sort                   proto.Trigger_Sort
	channel, number, value uint32
}

func triggerOf(message midi.Message) (trigger, bool) {
	trigger := trigger{channel: uint32(message.Channel()) + 1, number: uint32(message.Data[0]), value: uint32(message.Data[1])}
	switch message.Status & 0xf0 {
	case 0x80:
		trigger.sort, trigger.value = proto.Trigger_NOTE, 0
	case 0x90:
		trigger.sort = proto.Trigger_NOTE
	case 0xb0:
		trigger.sort = proto.Trigger_CONTROL_CHANGE
	case 0xc0:
		trigger.sort = proto.Trigger_PROGRAM_CHANGE
	default:
		return trigger, false
	}
	return trigger, true
}

func (r *Rig) followLearned(arrival arrival, trigger trigger, all []learned) error {
	value := float32(trigger.value)
	for _, learned := range all {
		control := learned.control
		if learned.silent || !learned.hears(trigger) {
			continue
		}
		released, pressed := float32(control.Released), float32(control.Pressed)
		switch control.Press {
		case proto.Control_MOVES:
			if pressed != released {
				r.moveTo(int(control.Target.Number), arrival.source, (value-released)/(pressed-released))
			}
			return nil
		case proto.Control_HOLDS:
			down := math.Abs(float64(value-pressed)) < math.Abs(float64(value-released))
			if trigger.sort == proto.Trigger_NOTE {
				down = value > 0 // however softly it is hit
			}
			arrival.lifts = true
			return r.step(arrival, control.Target, down, true)
		case proto.Control_TURNS:
			return r.step(arrival, control.Target, true, false)
		case proto.Control_REPEATS:
			if value == pressed || trigger.sort == proto.Trigger_PROGRAM_CHANGE || trigger.sort == proto.Trigger_NOTE && value > 0 {
				return r.step(arrival, control.Target, true, false)
			}
		}
	}
	return nil
}

// holds reports whether a foot is on the switch of a controller that sends this message.
func (r *Rig) holds(source string, trigger trigger) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.heldBy(source, trigger) >= 0
}

func (r *Rig) heldBy(source string, trigger trigger) int {
	trigger.value = 0
	return slices.IndexFunc(r.pressed, func(held press) bool { return held.source == source && held.from == trigger })
}

// moveTo is where an expression pedal goes. It counts once it has moved: a pedal that
// was only plugged in changes nothing. A little at each end is the end, as few pedals
// quite reach it. At the heel it trembles, so the foot leaves that only further on.
func (r *Rig) moveTo(number int, source string, position float32) {
	const end, away = 0.02, 0.05
	treadle := &r.treadles[number]
	treadle.source = source
	if !treadle.known.Load() {
		if !treadle.came {
			treadle.first, treadle.came = position, true
		}
		if treadle.first == position {
			return
		}
	}
	if position <= end || position > away {
		treadle.lifted.Store(position > away)
	}
	before, now := float32frombits(&treadle.position), min(max((position-end)/(1-2*end), 0), 1)
	treadle.position.Store(math.Float32bits(now))
	if course := &r.courses.Load().pedals[number]; !course.volume() {
		treadle.used = treadle.used || len(course.moves) > 0
	} else if int(r.mover.Load()) != number+1 && r.reaches(course, treadle, position, before, now) {
		r.mover.Store(int32(number + 1))
		treadle.used = true
	}
	treadle.known.Store(true)
	r.drive(number)
	r.show()
}

// drive moves what an expression pedal is bound to to where the pedal is. The volume only
// follows once the pedal has reached it.
func (r *Rig) drive(number int) {
	treadle, course := &r.treadles[number], &r.courses.Load().pedals[number]
	if !treadle.known.Load() {
		return
	}
	position := math.Float32frombits(treadle.position.Load())
	bent := course.bend(position)
	for _, move := range course.moves {
		from, to := move.target.From, move.target.To
		switch move.target.Action {
		case proto.Target_BLOCK: // such as a wah that goes on as the foot leaves the heel
			value := from
			if treadle.lifted.Load() {
				value = to
			}
			move.slot.Switch(value >= 0.5)
		case proto.Target_KNOB:
			move.slot.Move(int(move.target.Knob), between(move.slot.Kind.Parameters[move.target.Knob], from, to, bent), course.takes)
		case proto.Target_VOLUME:
			if int(r.mover.Load()) == number+1 {
				r.setVolume(from+bent*(to-from), course.takes)
			}
		}
	}
}

func (c *course) bend(position float32) float32 {
	return float32(math.Pow(float64(position), math.Exp2(c.curve)))
}

// between is a place on the way of a knob.
func between(parameter effect.Parameter, from, to, part float32) float32 {
	if parameter.Log && from > 0 && to > 0 {
		return from * float32(math.Pow(float64(to/from), float64(part)))
	}
	return from + part*(to-from)
}

// hold has the knobs stay where the expression pedals are when a scene or a chain comes
// that has them somewhere else.
func (r *Rig) hold() {
	for number, course := range r.courses.Load().pedals {
		if r.treadles[number].known.Load() && len(course.moves) > 0 {
			r.drive(number)
			r.show()
		}
	}
}

// treads reports whether an expression pedal has a knob where the foot is.
func (r *Rig) treads(id, parameter uint32) bool {
	for number, course := range r.courses.Load().pedals {
		if r.treadles[number].known.Load() && slices.ContainsFunc(course.moves, func(move move) bool {
			return move.target.Action == proto.Target_KNOB && move.target.Block == id && move.target.Knob == parameter
		}) {
			return true
		}
	}
	return false
}

// show tells the app soon where the knobs are that the feet moved. Not at every step, as
// Bluetooth is slow and each state is garbage.
func (r *Rig) show() {
	if r.showing.Swap(true) {
		return
	}
	time.AfterFunc(time.Second/4, func() {
		r.showing.Store(false)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.sync(func(*proto.RigState) {})
	})
}

// sync tells the app how the chain is after somebody changed the slots.
func (r *Rig) sync(change func(*proto.RigState)) {
	r.tell(func(state *proto.RigState) {
		for i, slot := range r.chain.Slots {
			block := state.Chain[i]
			block.On, block.Idle = slot.On(), r.chain.Idle(i)
			for knob := range slot.Kind.Parameters {
				block.Values[knob] = slot.Get(knob)
			}
			if loop, does := loopOf(slot); loop != nil {
				loop.Own = !r.isLooper(slot)
				block.Loop, block.Values[loopSwitch] = loop, does
			}
		}
		change(state)
	})
}

// tell changes the state, with what the feet have before them.
func (r *Rig) tell(change func(*proto.RigState)) {
	r.direct()
	r.freeVolume()
	r.state.Change(func(state *proto.RigState) {
		change(state)
		state.Stage, state.Bindings, state.Controls = r.stage(state), &proto.Bindings{Bindings: r.bindings, Blocks: r.seated()}, r.settings()
		state.Looper = proto.LooperState_Mode(r.engine.Looper.State().Mode).Enum()
	})
}

// direct works out what the messages and the expression pedals lead to.
func (r *Rig) direct() {
	next := &courses{channel: r.controls.Channel, learned: r.lessons}
	for number := range next.pedals {
		binding := r.binding(proto.Target_EXPRESSION, number)
		course := &next.pedals[number]
		course.curve, course.takes = float64(binding.GetCurve()), 25*time.Millisecond
		if smoothing := binding.GetSmoothing(); smoothing > 0 {
			course.takes = time.Duration(smoothing) * time.Millisecond
		}
		for _, target := range binding.GetTargets() {
			move := move{target: target}
			if ofBlock(target) {
				if move.slot = r.slotOf(target); move.slot == nil {
					continue
				}
			}
			course.moves = append(course.moves, move)
		}
	}
	r.courses.Store(next)
}

// release lets go of what a controller held that is gone, and forgets its pedals. The
// volume stays for a while.
func (r *Rig) release(source string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	held := r.pressed
	r.pressed, r.waiting, r.sender = nil, nil, source
	for _, press := range held {
		if press.source != source {
			r.pressed = append(r.pressed, press)
		} else if err := r.letGo(press); err != nil {
			log.Printf("controller: %v", err)
		}
	}
	for number := range r.treadles {
		if treadle := &r.treadles[number]; treadle.source == source {
			treadle.known.Store(false)
			treadle.came, treadle.used = false, false
		}
	}
	for _, last := range r.heard {
		if last.source == source {
			*last = sound{source: source, value: none, moves: last.moves}
		}
	}
	r.missMover(source)
	r.sync(func(*proto.RigState) {})
}
