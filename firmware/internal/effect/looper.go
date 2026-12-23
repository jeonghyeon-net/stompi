package effect

import (
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/signal"
)

func init() {
	register(&Kind{Name: "looper", Title: "Looper", Group: "utility",
		About: "Records, plays and layers up to two minutes",
		New:   func() Block { return newLooper(60*Rate, 60*Rate) }, Parameters: []Parameter{
			switchKnob("loop", "Loop", 0, "stop", "record", "play", "overdub", "clear", "undo", "redo").live(),
			{Name: "level", Title: "Level", Unit: "dB", Min: -40, Max: 6},
			percentKnob("feedback", "Overdub feedback", 0, 100),
			switchKnob("speed", "Speed", 0, "normal", "half"),
			switchKnob("direction", "Direction", 0, "forward", "reverse"),
			switchKnob("quantize", "Quantize", 0, "off", "beat", "bar"),
		}})
}

// LooperSettings are how a player likes to start and stop loops, whatever the preset.
type LooperSettings struct {
	Start     int     // at once, StartCounted or StartPlayed
	Count     int     // beats of the count-in
	Bars      int     // of a loop, after which it ends by itself, or 0
	Beats     int     // in a bar, or 0 for 4
	Overdubs  bool    // after the recording, instead of only playing
	Overdub   int     // an overdub begins at once, StartCounted for the next start of the loop, or StartPlayed
	Click     int     // off, ClickCount, ClickRecord or ClickAlways
	Loudness  float32 // of the click, in dB
	Threshold float32 // of the guitar, for StartPlayed, in dB
	Stop      int     // at once, StopEnd or StopFade
	Fade      float32 // seconds
}

const (
	StartCounted = 1
	StartPlayed  = 2

	ClickCount  = 1
	ClickRecord = 2
	ClickAlways = 3

	StopEnd  = 1
	StopFade = 2
)

func (s *LooperSettings) bar() int {
	if s.Beats <= 0 {
		return 4
	}
	return s.Beats
}

// LooperState is what a looper does, for the app.
type LooperState struct {
	Mode     LooperMode
	Position int     // the frame of the loop that plays, or of the recording: below 0 in a count-in
	Length   int     // frames, or 0 while nobody knows
	Beat     float32 // frames of one, or 0 for a loop without
	Speed    float32 // -1 for backwards
	Layers   int     // overdubs that can be undone
	Undone   int     // that can come back
	Cleared  bool    // the loop can come back
	Stopping bool
	Waits    bool    // for the start of the loop, or the guitar, to overdub
	Once     bool    // it stops at the end
	Guitar   float32 // the loudest of late, before the effects, while it is armed
	Jumps    int     // how often the position went elsewhere
}

type LooperMode int

const (
	LooperEmpty LooperMode = iota
	LooperCounting
	LooperArmed
	LooperRecording
	LooperPlaying
	LooperOverdubbing
	LooperStopped
)

const (
	memory   = 8192      // frames of the input that a looper remembers
	behind   = Rate / 10 // so late a press may come and still be where it was
	quick    = Rate / 500
	shortest = Rate / 4 // loop
)

// Looper records what is played and plays it round and round. The head that plays is in
// time with the sound, and the one that overdubs goes behind it by behind: so a press
// that came late still begins and ends where the foot was.
type Looper struct {
	Shared bool // it belongs to the pedal and not to a chain

	settings  atomic.Pointer[LooperSettings]
	presses   presses
	conductor atomic.Pointer[conductor]
	mutex     sync.Mutex // of shown, which the audio loop only tries to lock
	shown     LooperState

	tape    loopTape
	input   [2][memory]float32
	spots   [memory]spot // what an overdub does with the input
	now     int
	busy    int      // when it last did something
	late    int      // how long after it plays something the answer to it comes back
	want    int      // the switch, as it was last
	knobs   *float32 // whose switch that is
	current *LooperSettings
	beat    float32 // frames, by the tempo
	round   int     // the end of a recording: 0 for the frame of the press, 1 for a beat, 2 for a bar

	mode    LooperMode
	cleared bool
	length  int
	beats   int // of the loop, or 0
	jumps   int

	// the recording
	taking  bool // the tape runs
	origin  int  // the frame of the input that is the first of the loop
	taken   int  // frames
	known   bool // where it ends
	due     int  // when the loop plays, once its end is known
	shift   int  // the start was late by this
	then    LooperMode
	closing bool             // the foot has ended it
	timed   bool             // it began with a MIDI clock
	offbeat float64          // and so far after a beat of it
	led     bool             // the loop came in with what was before its start
	lead    [2][fade]float32 // what came before the start

	// the head that plays
	on       bool
	cell     int
	part     float32 // on to the next
	speed    float32
	rise     float32 // how far it has come in
	pace     float32
	open     float32 // while it stops slowly
	stopping int
	once     bool
	tail     [2][fade]float32 // of what played before a jump
	tailAt   int
	level    signal.Smooth

	// the one that overdubs
	dubbing bool
	waits   int
	since   int   // the start of the last overdub
	take    uint8 // its number
	begun   uint8 // the one that has its place on the tape
	dub     float32
	dull    [2]signal.StateVariable
	past    [2]float32
	keep    signal.Smooth

	last  int        // when the one switch was pressed
	down  bool       // it may still be
	first LooperMode // and what the looper did before

	click metronome
	ear   attack
}

// spot is where the head was at a frame.
type spot struct {
	cell int32 // that it passed, or -1
	take uint8 // of the overdub, or 0
	late float32
	gain float32
}

// NewLooper makes the looper of a pedal: loops of up to two minutes, and as many overdubs to
// undo as have room, one at least.
func NewLooper() *Looper {
	looper := newLooper(120*Rate, 240*Rate)
	looper.Shared = true
	return looper
}

func newLooper(longest, room int) *Looper {
	looper := &Looper{tape: newLoopTape(longest, room), tailAt: fade, last: -Rate, open: 1}
	looper.settings.Store(&LooperSettings{})
	return looper
}

// Configure sets how loops start and stop, from any goroutine.
func (k *Looper) Configure(settings LooperSettings) { k.settings.Store(&settings) }

// State returns what the looper does, for any goroutine.
func (k *Looper) State() LooperState {
	k.mutex.Lock()
	defer k.mutex.Unlock()
	return k.shown
}

func (k *Looper) holds(func(int) float32) (map[any]int, int) {
	if k.Shared {
		return nil, 0
	}
	return map[any]int{k: 8 * len(k.tape.sides[0])}, 0
}

func (k *Looper) Process(samples, knobs []float32, context *Context) {
	k.process(samples, nil, knobs, context)
}

func (k *Looper) ProcessStereo(left, right, knobs []float32, context *Context) {
	k.process(left, right, knobs, context)
}

func (k *Looper) process(left, right, knobs []float32, context *Context) {
	k.catchUp(context.Frame)
	k.current, k.late, k.round = k.settings.Load(), context.Late, choice(knobs[5], 3)
	k.beat = Rate * 60 / max(context.Tempo, 1)
	if _, takes, ok := k.song(k.now); ok {
		k.beat = float32(takes)
	}
	level, keep, speed := signal.Gain(knobs[1]), knobs[2]/100, 1-0.5*knobs[3]
	if knobs[4] > 0.5 {
		speed = -speed
	}
	if !k.on {
		k.speed, k.level.Value, k.keep.Value = speed, level, keep
	}
	k.click.count = 0
	// a preset does not press the switch, a foot does
	if want := choice(knobs[0], 7); k.knobs != &knobs[0] {
		k.knobs, k.want = &knobs[0], want
	} else if want != k.want {
		k.want = want
		k.press(LooperPress(want), k.now)
	}
	k.obey()
	if k.on || k.taking || k.due > 0 || k.tailAt < fade {
		k.busy = k.now
	}
	if k.now-k.busy > 2*memory { // it only listens
		for i, v := range left {
			at := uint(k.now) % memory
			k.input[0][at], k.input[1][at] = v, v
			if right != nil {
				k.input[1][at] = right[i]
			}
			k.now++
		}
		k.show()
		return
	}
	k.tape.copy(16 * len(left))
	for i := range left {
		sides := [2]float32{left[i], left[i]}
		if right != nil {
			sides[1] = right[i]
		}
		k.input[0][uint(k.now)%memory], k.input[1][uint(k.now)%memory] = sides[0], sides[1]
		k.follow()
		heard := k.next(speed)
		k.overdub(k.now-behind, keep)
		g := k.level.Next(level)
		if right != nil {
			left[i], right[i] = left[i]+g*heard[0], right[i]+g*heard[1]
		} else {
			left[i] += g * 0.5 * (heard[0] + heard[1])
		}
		k.now++
	}
	k.show()
}

// catchUp goes on in time over frames that the looper did not hear, such as while its block was
// off or another chain came.
func (k *Looper) catchUp(frame int) {
	missed := frame - k.now
	if frame == 0 || missed <= 0 {
		return
	}
	silent := min(missed, memory)
	for t := frame - silent; t < frame; t++ {
		k.input[0][t%memory], k.input[1][t%memory] = 0, 0
		k.spots[t%memory] = spot{cell: -1}
	}
	if k.now == 0 {
		k.now, k.last = frame, frame-Rate
		return
	}
	if k.on {
		k.move(float32(math.Mod(float64(missed)*float64(k.speed), float64(k.length))))
	}
	if missed > behind && k.mode < LooperPlaying && k.mode > LooperEmpty {
		k.quit()
	}
	for ; k.now < frame; k.now++ {
		if k.taking {
			k.record(k.now)
		}
		if missed <= behind {
			k.follow()
		}
	}
}

// follow does what is due at this frame.
func (k *Looper) follow() {
	if k.mode == LooperCounting && k.now >= k.due {
		k.begins(k.due)
		k.mode, k.due = LooperRecording, 0
		k.jumps++
		if k.current.Bars > 0 {
			k.fix(k.current.Bars*k.current.bar(), k.current.then())
		}
	}
	if k.taking {
		k.record(k.now)
	}
	if k.due > 0 && k.mode == LooperRecording && k.now >= k.due && (k.speed > 0 || !k.taking) {
		k.enter(k.now - k.due)
	}
	k.tick()
}

// next returns the loop at this frame, and moves on.
func (k *Looper) next(speed float32) (heard [2]float32) {
	k.spots[uint(k.now)%memory] = spot{cell: -1}
	if k.tailAt < fade {
		heard = [2]float32{k.tail[0][k.tailAt], k.tail[1][k.tailAt]}
		k.tailAt++
	}
	if !k.on {
		// a loop of which the end is known comes in with what was before its start
		if left := k.due - k.now; left > 0 && k.speed == 1 && (k.led || left == fade && k.mode == LooperRecording && k.then != LooperStopped) {
			g := curve(1 - float32(left)/fade)
			heard[0] += g * k.lead[0][fade-left]
			heard[1] += g * k.lead[1][fade-left]
			k.led = true
		}
		return heard
	}
	k.spots[uint(k.now)%memory] = k.spot(k.cell, k.part, k.speed)
	g := curve(k.rise) * k.open
	sound := k.tape.read(k.cell, k.part)
	heard[0] += g * sound[0]
	heard[1] += g * sound[1]
	k.rise = min(k.rise+k.pace, 1)
	switch {
	case k.stopping == StopFade:
		if k.open -= 1 / (max(k.current.Fade, 0.01) * Rate); k.open <= 0 {
			k.halt()
			return heard
		}
	case k.open < 1:
		k.open = towards(k.open, 1, 1.0/fade)
	}
	if k.speed += 0.0005 * (speed - k.speed); speed-k.speed < 1e-3 && k.speed-speed < 1e-3 {
		k.speed = speed
	}
	before := k.cell
	k.move(k.speed)
	if k.once || k.stopping == StopEnd {
		left := float32(k.length - k.cell)
		if k.speed < 0 {
			left = float32(k.cell + 1)
		}
		if left <= fade*max(k.speed, -k.speed) {
			k.halt()
			return heard
		}
	}
	if k.speed > 0 && k.cell < before || k.speed < 0 && k.cell > before {
		k.align()
		if k.waits == StartCounted {
			k.layer(k.now + 1)
		}
	}
	return heard
}

// move moves the head by some frames of the loop.
func (k *Looper) move(by float32) {
	to := k.part + by
	whole := float32(math.Floor(float64(to)))
	if k.part = to - whole; k.part >= 1 {
		k.part, whole = 0, whole+1
	}
	k.cell = k.around(k.cell + int(whole))
}

func (k *Looper) around(cell int) int {
	if cell %= k.length; cell < 0 {
		cell += k.length
	}
	return cell
}

// spot says which frame of the loop the head passed on the way to a place.
func (k *Looper) spot(cell int, part, speed float32) spot {
	passed := spot{cell: -1, gain: min(max(4*max(speed, -speed)-0.5, 0), 1)} // no overdub while the head turns round
	switch {
	case part == 0:
		passed.cell = int32(cell)
	case speed > 0 && part < speed:
		passed.cell, passed.late = int32(cell), part/speed
	case speed < 0 && 1-part < -speed:
		passed.cell, passed.late = int32(k.around(cell+1)), (part-1)/speed
	}
	if k.dubbing {
		passed.take = k.take
	}
	return passed
}

// overdub adds a frame of the input to the loop, where the head was when the player heard it.
func (k *Looper) overdub(frame int, keep float32) {
	if frame < k.late {
		return
	}
	at := &k.spots[uint(frame-k.late)%memory]
	take := k.spots[uint(frame-k.late+fade)%memory].take // it comes in before the press, and goes after the next
	if take == 0 {
		take = at.take
	}
	open := float32(0)
	if take != 0 {
		open = 1
		if take != k.begun {
			k.begun = take
			k.tape.layer(int(at.cell))
		}
	}
	k.dub = towards(k.dub, open, 1.0/fade)
	if k.dub == 0 && take == 0 {
		return
	}
	in := [2]float32{k.input[0][uint(frame)%memory], k.input[1][uint(frame)%memory]}
	if at.late != 0 || at.gain < 1 || k.speed != 1 && k.speed != -1 {
		for side := range in {
			k.dull[side].Tune(20000*max(k.speed, -k.speed, 0.05), 0.6)
			in[side], _, _ = k.dull[side].Process(in[side])
		}
	}
	now := in
	for side := range in {
		in[side] += at.late * (k.past[side] - in[side])
	}
	k.past = now
	if at.cell >= 0 && int(at.cell) < k.length {
		g := curve(k.dub) * at.gain
		k.tape.add(int(at.cell), 1-g*(1-k.keep.Next(keep)), [2]float32{g * in[0], g * in[1]})
	}
}

func (k *Looper) show() {
	if !k.mutex.TryLock() {
		return // the next time will do
	}
	defer k.mutex.Unlock()
	k.shown = LooperState{Mode: k.mode, Speed: k.speed, Jumps: k.jumps, Cleared: k.cleared, Stopping: k.stopping > 0, Once: k.once, Waits: k.waits > 0}
	switch shown := &k.shown; k.mode {
	case LooperArmed:
		for ago := range 128 {
			shown.Guitar = max(shown.Guitar, k.ear.of(ago))
		}
	case LooperCounting:
		shown.Position, shown.Beat = k.now-k.due, k.beat
	case LooperRecording:
		shown.Position = k.now - k.origin + k.shift
		if k.due > 0 {
			shown.Length = k.length
		}
		if k.beats > 0 || k.shift > 0 && k.current.Start == StartCounted {
			shown.Beat = k.beat
		}
	case LooperPlaying, LooperOverdubbing, LooperStopped:
		shown.Position, shown.Length, shown.Layers, shown.Undone = k.cell, k.length, k.tape.layers(), k.tape.undone()
		if k.beats > 0 {
			shown.Beat = float32(k.length) / float32(k.beats)
		}
	}
}

// looperCost is how long a looper takes for a block at most, while it overdubs.
var looperCost = sync.OnceValue(func() time.Duration {
	looper, knobs, context := newLooper(Rate/2, Rate), Find("looper").Defaults(), Context{Tempo: 120}
	var left, right [Frames]float32
	cost := time.Second
	for frame := 0; frame < Rate; frame += Frames {
		switch frame / Frames * Frames {
		case Frames:
			knobs[0] = float32(PressRecord)
		case Rate / 2 / Frames * Frames:
			knobs[0] = float32(PressOverdub)
		}
		start := time.Now()
		looper.ProcessStereo(left[:], right[:], knobs, &context)
		if took := time.Since(start); frame > Rate*3/4 {
			cost = min(cost, took)
		}
	}
	return cost
})
