package rig

import (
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

func isVolume(target *proto.Target) bool { return target.Action == proto.Target_VOLUME }

// freeVolume brings the volume back when nothing moves it any more, such as after another
// preset, or another binding for the pedal that had it.
func (r *Rig) freeVolume() {
	if float32frombits(&r.volume) == 1 {
		return
	}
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
		moves := r.courses.Load().pedals[mover-1].moves
		if (r.treadles[mover-1].known.Load() || !r.missed.IsZero()) && slices.ContainsFunc(moves, func(move move) bool { return isVolume(move.target) }) {
			return
		}
	}
	r.mover.Store(0)
	r.setVolume(1, rising)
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
