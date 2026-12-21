package rig

import (
	"log"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// Receive does what MIDI asks: Program Change loads that preset, Control
// Change 64 taps the tempo, MIDI clock sets it, and the other presses of a
// footswitch switch the bypass.
func (r *Rig) Receive(m midi.Message) {
	switch {
	case m.Status&0xf0 == 0xc0:
		r.mu.Lock()
		err := r.load(int(m.Data[0]))
		r.mu.Unlock()
		if err != nil {
			log.Print("program change: ", err)
		}
	case m.Status&0xf0 == 0xb0 && m.Data[0] == 64:
		if m.Pressed() {
			r.mu.Lock()
			r.tap(time.Now())
			r.mu.Unlock()
		}
	case m.Status == 0xf8:
		r.mu.Lock()
		r.tick(time.Now())
		r.mu.Unlock()
	case m.Pressed():
		r.bypass()
	}
}
