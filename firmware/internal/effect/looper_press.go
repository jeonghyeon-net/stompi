package effect

import (
	"math"
	"sync/atomic"
)

// LooperPress is what a foot asks of a looper. The first ones are the choices of its switch.
type LooperPress int

const (
	PressStop LooperPress = iota
	PressRecord
	PressPlay
	PressOverdub
	PressClear
	PressUndo
	PressRedo
	PressSwitch       // one switch for everything: goes on, and stops when it is pressed twice
	PressHold         // it is still held: takes back, or clears what is stopped
	PressRecordSwitch // records, then plays and overdubs in turn
	PressPlaySwitch   // plays or stops
	PressUndoSwitch   // undoes, or brings back
	PressOnce         // plays from the start to the end
)

// twice is how soon the one switch is pressed again to stop.
const twice = Rate * 4 / 10

// presses are on their way to the audio loop.
type presses struct {
	all         [16]footstep
	came, taken atomic.Uint32
}

type footstep struct {
	press LooperPress
	frame int
}

// Press asks for something as if at a frame, a little ago. From any goroutine.
func (k *Looper) Press(press LooperPress, frame int) {
	k.mutex.Lock()
	defer k.mutex.Unlock()
	line := &k.presses
	if came := line.came.Load(); came-line.taken.Load() < uint32(len(line.all)) {
		line.all[came%uint32(len(line.all))] = footstep{press, frame}
		line.came.Store(came + 1)
	}
}

// obey does what was asked since the last time.
func (k *Looper) obey() {
	for line := &k.presses; line.taken.Load() != line.came.Load(); line.taken.Add(1) {
		one := line.all[line.taken.Load()%uint32(len(line.all))]
		k.press(one.press, min(max(one.frame, k.now-behind), k.now))
	}
	heard := k.ear.heard
	if k.ear.heard = 0; heard == 0 {
		return
	}
	switch {
	case k.mode == LooperArmed:
		k.startRecording(heard, k.late)
	case k.waits == StartPlayed:
		k.layer(heard)
	}
}

func (k *Looper) press(press LooperPress, frame int) {
	switch press {
	case PressSwitch:
		if frame-k.last < twice {
			k.last, k.down = frame-twice, false
			k.pressTwice(frame)
			return
		}
		k.last, k.first, k.down = frame, k.mode, true
		k.pressOnce(frame)
	case PressHold:
		if k.down {
			k.down = false
			k.pressLong(frame)
		}
	case PressStop:
		k.stop(frame)
	case PressRecord:
		k.begin(frame)
	case PressPlay:
		k.play(frame)
	case PressOverdub:
		k.askOverdub(frame, LooperOverdubbing)
	case PressClear:
		k.clear()
	case PressUndo:
		k.undo(frame)
	case PressRedo:
		k.redo()
	case PressRecordSwitch:
		if k.mode == LooperStopped {
			k.askOverdub(frame, LooperOverdubbing)
			return
		}
		k.pressOnce(frame)
	case PressPlaySwitch:
		if k.mode == LooperStopped || k.mode == LooperRecording {
			k.play(frame)
			return
		}
		k.stop(frame)
	case PressUndoSwitch:
		k.undoOrRedo(frame)
	case PressOnce:
		if k.mode >= LooperPlaying {
			k.endLayer(frame)
			k.halt()
			k.playFrom(k.now - frame)
			k.once = true
		}
	}
}

func (k *Looper) pressOnce(frame int) {
	switch k.mode {
	case LooperEmpty:
		k.begin(frame)
	case LooperCounting, LooperArmed:
		k.quit()
	case LooperRecording:
		k.close(frame, k.current.then())
	case LooperPlaying:
		if k.stopping > 0 || k.waits > 0 {
			k.play(frame)
			return
		}
		k.askOverdub(frame, LooperOverdubbing)
	default:
		k.play(frame)
	}
}

// pressTwice takes back what the first press began.
func (k *Looper) pressTwice(frame int) {
	switch k.first {
	case LooperEmpty, LooperCounting, LooperArmed:
		if k.mode < LooperPlaying {
			k.quit()
		}
	case LooperRecording:
		k.stop(frame)
	case LooperPlaying:
		k.takeOff()
		k.stop(frame)
	case LooperOverdubbing:
		k.stop(frame)
	case LooperStopped:
		k.clear()
	}
}

func (k *Looper) pressLong(frame int) {
	switch k.first {
	case LooperEmpty, LooperRecording:
		if k.mode < LooperPlaying {
			k.quit()
		} else {
			k.clear()
		}
	case LooperPlaying:
		k.takeOff()
		k.undoOrRedo(frame)
	case LooperOverdubbing:
		k.undo(frame)
	case LooperStopped:
		k.clear()
	}
}

func (s *LooperSettings) then() LooperMode {
	if s.Overdubs {
		return LooperOverdubbing
	}
	return LooperPlaying
}

// begin starts a new loop, in the way that the player likes.
func (k *Looper) begin(frame int) {
	if k.on {
		k.leave()
		k.on = false
	}
	k.quit()
	switch k.click.beat = math.MinInt; {
	case k.current.Start == StartCounted && k.current.Count > 0:
		k.mode, k.due = LooperCounting, k.countIn()
		k.origin, k.shift, k.taking = k.due+k.late, k.late, true
	case k.current.Start == StartPlayed:
		k.mode, k.ear.listens = LooperArmed, true
	default:
		k.startRecording(frame, 0)
	}
}

func (k *Looper) frames(beats int) int { return int(math.Round(float64(beats) * float64(k.beat))) }

// startRecording records from a frame on. The start was late by shift.
func (k *Looper) startRecording(frame, shift int) {
	k.mode, k.origin, k.shift, k.taking = LooperRecording, frame, shift, true
	k.ear.listens = false
	k.jumps++
	k.begins(frame - shift)
	for t := frame; t < k.now; t++ {
		k.record(t)
	}
	if k.current.Bars > 0 {
		k.fix(k.current.Bars*k.current.bar(), k.current.then())
	}
}

// record takes a frame of the input.
func (k *Looper) record(frame int) {
	at := frame - k.origin
	if at < 0 {
		return
	}
	if at == 0 {
		k.cleared, k.dub = false, 0
		for i := range k.spots {
			k.spots[i].take = 0
		}
		for i := range fade {
			before := max(frame-fade+i, 0) % memory
			k.lead[0][i], k.lead[1][i] = k.input[0][before], k.input[1][before]
		}
	}
	for side := range k.input {
		k.tape.sides[side][at] = k.input[side][frame%memory]
	}
	k.taken = at + 1
	if !k.known && k.taken == k.tape.longest {
		k.finish(k.taken, k.current.then(), frame+1)
	} else if k.known && k.taken == k.length {
		k.seam()
	}
}

// seam has the end of the loop go over into what came before its start, so that the start
// itself stays as it was played.
func (k *Looper) seam() {
	k.taking = false
	for side, all := range k.tape.sides {
		for i, before := range k.lead[side] {
			end := &all[k.length-fade+i]
			*end += curve(float32(i+1)/fade) * (before - *end)
		}
	}
}

// fix has the loop end after some beats, as many whole bars as there is room for.
func (k *Looper) fix(beats int, then LooperMode) {
	for bar := k.current.bar(); k.frames(beats) > k.tape.longest && beats > bar; {
		beats -= bar
	}
	k.beats = beats
	length := min(k.frames(beats), k.tape.longest)
	k.finish(length, then, k.origin-k.shift+length)
}

func (k *Looper) finish(length int, then LooperMode, due int) {
	k.known = true
	k.length, k.then, k.due = length, then, max(due, 1)
	k.tape.cut(length)
	if k.taking && k.taken >= length {
		k.seam()
	}
}

// close ends the recording where the foot was, or on the beat or bar nearest to that.
func (k *Looper) close(frame int, then LooperMode) {
	if k.closing {
		k.then = then
		return
	}
	k.closing = true
	unit := []int{0, 1, k.current.bar()}[k.round]
	if k.current.Bars > 0 {
		unit = k.current.bar()
	}
	if unit == 0 {
		length := min(max(frame-k.origin, shortest), k.tape.longest)
		k.finish(length, then, k.origin+length)
		return
	}
	times := math.Round(float64(frame-k.origin+k.shift) / (float64(unit) * float64(k.beat)))
	k.fix(unit*int(max(times, 1)), then)
}

// enter has the loop play that was recorded, from some frames on.
func (k *Looper) enter(late int) {
	k.due, k.closing = 0, false
	led := k.led
	if k.then == LooperStopped && !led {
		k.halt()
		return
	}
	k.playWith(late, k.then == LooperOverdubbing)
	if led {
		k.rise = 1
	}
	if k.then == LooperStopped {
		k.halt()
	}
}

func (k *Looper) playFrom(late int) { k.playWith(late+k.behindSong(k.now-late), false) }

// playWith plays from the start, or some frames on, and may overdub from there.
func (k *Looper) playWith(late int, overdubs bool) {
	k.on, k.once, k.led, k.stopping, k.open, k.waits = true, false, false, 0, 1, 0
	k.rise, k.pace, k.mode = 0, 1.0/quick, LooperPlaying
	k.click.beat = math.MinInt
	k.jumps++
	before := 0
	if overdubs {
		k.layer(k.now)
		before = fade // the overdub comes in over the end
	}
	from := max(-before, late-behind)
	for t := from; t < late; t++ {
		if at := k.now - late + t; at >= 0 {
			k.home(t)
			spot := k.spot(k.cell, k.part, k.speed)
			if t < from+before {
				spot.take = 0
			}
			k.spots[at%memory] = spot
		}
	}
	k.home(late)
}

// home sends the head to where the loop starts, or some frames on.
func (k *Looper) home(late int) {
	k.cell, k.part = 0, 0
	if k.speed < 0 {
		k.cell = k.length - 1
	}
	k.move(float32(late) * k.speed)
}

// leave has what plays now fade out while the head goes elsewhere.
func (k *Looper) leave() {
	cell, part, rise := k.cell, k.part, k.rise
	for i := range fade {
		var sound [2]float32
		if k.on {
			sound = k.tape.read(k.cell, k.part)
			g := curve(rise) * k.open
			sound[0], sound[1] = g*sound[0], g*sound[1]
			rise = min(rise+k.pace, 1)
			k.move(k.speed)
		}
		if at := k.tailAt + i; at < fade {
			sound[0] += k.tail[0][at]
			sound[1] += k.tail[1][at]
		}
		g := 1 - curve(float32(i)/fade)
		k.tail[0][i], k.tail[1][i] = g*sound[0], g*sound[1]
	}
	k.cell, k.part, k.tailAt = cell, part, 0
	k.rise, k.pace = 0, 1.0/fade
}

func (k *Looper) play(frame int) {
	switch k.mode {
	case LooperRecording:
		k.close(frame, LooperPlaying)
	case LooperPlaying, LooperOverdubbing:
		k.endLayer(frame)
		k.stopping, k.waits, k.once = 0, 0, false
	case LooperStopped:
		k.playFrom(k.now - frame)
	}
}

func (k *Looper) stop(frame int) {
	switch k.mode {
	case LooperCounting, LooperArmed:
		k.quit()
	case LooperRecording:
		k.close(frame, LooperStopped)
	case LooperPlaying, LooperOverdubbing:
		k.endLayer(frame)
		if k.waits = 0; k.stopping > 0 || k.current.Stop == 0 {
			k.halt()
			return
		}
		k.stopping = k.current.Stop
	}
}

// halt stops the loop at once, and goes home.
func (k *Looper) halt() {
	k.endLayer(k.now)
	k.leave()
	k.on, k.once, k.stopping, k.waits, k.open = false, false, 0, 0, 1
	k.cell, k.part, k.mode = 0, 0, LooperStopped
	k.jumps++
}

// quit ends a count-in or a recording that is not to be.
func (k *Looper) quit() {
	k.taking, k.due, k.known, k.closing, k.led, k.ear.listens = false, 0, false, false, false, false
	k.dubbing, k.waits, k.beats, k.stopping, k.open, k.taken = false, 0, 0, 0, 1, 0
	k.mode = LooperEmpty
	k.jumps++
}

func (k *Looper) clear() {
	if k.mode < LooperPlaying {
		cleared := k.cleared && k.mode != LooperRecording
		k.quit()
		k.cleared = cleared
		return
	}
	beats := k.beats
	k.halt()
	k.quit()
	k.cleared, k.beats = true, beats
}

func (k *Looper) undoOrRedo(frame int) {
	if k.tape.undone() > 0 && !k.dubbing && !k.cleared {
		k.redo()
		return
	}
	k.undo(frame)
}

func (k *Looper) undo(frame int) {
	switch {
	case k.cleared && k.mode == LooperEmpty:
		k.cleared, k.mode = false, LooperStopped
		return
	case k.mode < LooperPlaying:
		return
	}
	k.endLayer(frame)
	if k.begun != k.take {
		k.takeOff()
		return
	}
	if k.tape.at > 0 {
		k.leave()
		k.tape.at--
	}
}

func (k *Looper) redo() {
	if k.mode >= LooperPlaying && !k.dubbing && k.tape.undone() > 0 {
		k.leave()
		k.tape.at++
	}
}

// askOverdub begins an overdub, now or when the player wants it.
func (k *Looper) askOverdub(frame int, then LooperMode) {
	switch k.mode {
	case LooperEmpty:
		k.begin(frame)
	case LooperRecording:
		k.close(frame, then)
	case LooperPlaying:
		k.stopping = 0
		if k.waits = k.current.Overdub; k.waits == 0 {
			k.layer(frame)
		}
		k.ear.listens = k.waits == StartPlayed
	case LooperStopped:
		k.playWith(k.now-frame, true)
	}
}

// layer overdubs from a frame on.
func (k *Looper) layer(frame int) {
	if k.take++; k.take == 0 {
		k.take = 1
	}
	k.dubbing, k.waits, k.ear.listens, k.mode, k.since = true, 0, false, LooperOverdubbing, frame
	for t := max(frame, k.now-behind, 0); t < k.now; t++ {
		k.spots[t%memory].take = k.take
	}
}

// endLayer goes on without overdubbing from a frame on.
func (k *Looper) endLayer(frame int) {
	if !k.dubbing {
		return
	}
	k.dubbing, k.mode = false, LooperPlaying
	for t := max(frame, 0); t < k.now; t++ {
		k.spots[t%memory].take = 0
	}
	if frame <= k.since {
		k.begun = k.take // nothing came of it
	}
}

// takeOff ends the last overdub as if it had never been.
func (k *Looper) takeOff() {
	if k.waits = 0; k.mode < LooperPlaying {
		return
	}
	k.endLayer(k.now)
	for i := range k.spots {
		if k.spots[i].take == k.take {
			k.spots[i].take = 0
		}
	}
	if k.begun != k.take {
		k.begun = k.take
		return
	}
	k.leave()
	k.tape.drop()
}
