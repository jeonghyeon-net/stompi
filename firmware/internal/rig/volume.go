package rig

import (
	"errors"
	"math"
	"slices"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

const (
	// patience is how long a controller may be gone until the volume that it moved comes
	// back: its battery may be empty, but mostly it is only the radio.
	patience = 10 * time.Second
	// rising is how long that takes, as nobody waits for a sudden noise.
	rising = 3 * time.Second
)

// setVolume follows the ear, which hears half the way as half as loud.
func (r *Rig) setVolume(volume float32, takes time.Duration) {
	r.volume.Store(math.Float32bits(volume))
	r.engine.SetVolume(volume*volume, takes)
}

// askVolume has the volume where the app wants it, whatever a foot did, and never turns it
// to the other side as a switch does.
func (r *Rig) askVolume(volume float32) error {
	if !(volume >= 0 && volume <= 1) {
		return errors.New("the volume goes from 0 to 1")
	}
	r.mover.Store(0)
	r.setVolume(volume, turning)
	r.sync(func(*proto.RigState) {})
	return nil
}

func isVolume(target *proto.Target) bool { return target.Action == proto.Target_VOLUME }

func (c *course) volume() bool {
	return slices.ContainsFunc(c.moves, func(move move) bool { return isVolume(move.target) })
}

// reaches reports whether an expression pedal gets hold of the volume as it moves. One that
// moved a wah until now may stand at its heel when a preset comes in which it is the volume:
// nothing may be silent then. So the volume stays until the pedal passes where that is, or
// comes close, as few pedals quite reach their toe. A new pedal only has to move as no
// pedal at rest does.
func (r *Rig) reaches(course *course, treadle *treadle, position, before, now float32) bool {
	const close, moved = 0.1, 0.06
	if !treadle.used {
		return max(position-treadle.first, treadle.first-position) >= moved
	}
	for _, move := range course.moves {
		if !isVolume(move.target) {
			continue
		}
		from, to := move.target.From, move.target.To
		there := min(max(float32frombits(&r.volume), min(from, to)), max(from, to))
		was, is := from+course.bend(before)*(to-from)-there, from+course.bend(now)*(to-from)-there
		return max(is, -is) <= close || was*is < 0
	}
	return false
}

// waits reports whether an expression pedal has yet to reach the volume that it shall move.
func (r *Rig) waits() bool {
	for number, course := range r.courses.Load().pedals {
		if course.volume() && r.treadles[number].known.Load() && int(r.mover.Load()) != number+1 {
			return true
		}
	}
	return false
}

// freeVolume brings the volume back when nothing moves it any more, such as after another
// preset, or another binding for the pedal that had it.
func (r *Rig) freeVolume() {
	switch mover := int(r.mover.Load()); mover {
	case 0:
		return
	case bySwitch:
		if slices.ContainsFunc(r.controls.Controls, func(control *proto.Control) bool { return isVolume(control.Target) }) {
			return
		}
		for number := range r.count() {
			if slices.ContainsFunc(r.binding(proto.Target_SWITCH, number).GetTargets(), isVolume) {
				return
			}
		}
	default:
		if (r.treadles[mover-1].known.Load() || !r.missed.IsZero()) && r.courses.Load().pedals[mover-1].volume() {
			return
		}
	}
	r.mover.Store(0)
	if float32frombits(&r.volume) != 1 {
		r.setVolume(1, rising)
	}
}

// missMover waits for a controller that is gone if it moved the volume.
func (r *Rig) missMover(source string) {
	if r.moverSource() == source && float32frombits(&r.volume) != 1 {
		gone := arrival{source: source, at: time.Now(), missed: true}
		r.missed = gone.at
		time.AfterFunc(patience, func() { r.queue.put(gone) })
	}
}

// moverSource is the controller that moved the volume last.
func (r *Rig) moverSource() string {
	switch mover := r.mover.Load(); mover {
	case 0:
		return ""
	case bySwitch:
		return r.quieter
	default:
		return r.treadles[mover-1].source
	}
}

// giveUp brings the volume back when the controller that moved it does not come back.
func (r *Rig) giveUp(gone arrival) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if gone.at != r.missed || r.moverSource() != gone.source || slices.ContainsFunc(r.controllers, func(known *proto.Controller) bool {
		return known.Id == gone.source && known.Connected
	}) {
		return
	}
	r.missed = time.Time{}
	r.mover.Store(0)
	r.setVolume(1, rising)
	r.sync(func(*proto.RigState) {})
}
