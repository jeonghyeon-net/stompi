package effect

import (
	"math"
	"time"
)

// conductor is the MIDI clock of somebody else: which beat of the song it was at a frame, and
// how many frames one takes, or 0 while nobody plays.
type conductor struct {
	beat  float64
	frame int
	takes float64
}

// slack is how far a loop may be from the clock: less would be heard less than the jump.
const slack = Rate / 200

// Follow tells the looper which beat of a song it is at a time, as a MIDI clock says, and how
// long one takes. That is 0 when the song stops.
func (e *Engine) Follow(beat float64, at time.Time, takes time.Duration) {
	since := int64(at.Sub(e.born)) - e.zero.Load()
	e.Looper.conductor.Store(&conductor{beat, int(since * Rate / int64(time.Second)), takes.Seconds() * Rate})
}

// song returns the beat of the song at a frame, if there is a clock.
func (k *Looper) song(frame int) (beat, takes float64, ok bool) {
	conductor := k.conductor.Load()
	if conductor == nil || conductor.takes <= 0 || frame-conductor.frame > 2*Rate {
		return 0, 0, false
	}
	return conductor.beat + float64(frame-conductor.frame)/conductor.takes, conductor.takes, true
}

// countIn returns when the count-in ends: with a clock where a bar of the song begins. A
// press that comes a little late still counts from its beat.
func (k *Looper) countIn() int {
	beat, takes, ok := k.song(k.now)
	if !ok {
		return k.now + k.frames(k.current.Count)
	}
	bar := float64(k.current.bar())
	one := math.Ceil((beat+float64(k.current.Count)-0.25)/bar) * bar
	if part := beat - math.Floor(beat); part > 0.05 {
		k.click.beat = int(math.Floor(beat - one)) // this one has begun without a click
	}
	return k.now + int(math.Round((one-beat)*takes))
}

// begins notes where in a beat of the song the loop starts.
func (k *Looper) begins(frame int) {
	beat, _, ok := k.song(frame)
	if k.timed = ok; k.mode == LooperCounting {
		beat = 0
	}
	k.offbeat = beat - math.Floor(beat)
}

// behindSong returns how many frames the start of the loop is late when it is at a frame, or
// early below 0. A loop that has another tempo than the song goes its own way.
func (k *Looper) behindSong(frame int) int {
	beat, takes, ok := k.song(frame)
	if !ok || !k.timed || k.beats == 0 {
		return 0
	}
	if tempo := float64(k.length) / float64(k.beats) / takes; tempo < 0.97 || tempo > 1.03 {
		return 0
	}
	beat -= k.offbeat
	late := int(math.Round((beat - math.Round(beat)) * takes))
	if late <= slack && late >= -slack {
		return 0
	}
	return late
}

// align brings a loop that starts again back to the song. An overdub is not torn: it waits
// for the next time.
func (k *Looper) align() {
	if k.dubbing {
		return
	}
	if late := k.behindSong(k.now + 1); late != 0 {
		k.leave()
		k.move(float32(late) * k.speed)
		k.jumps++
	}
}
