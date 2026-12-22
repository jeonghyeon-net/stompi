package rig

import (
	"log"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// Receive does what MIDI asks: Program Change loads that preset, Control
// Change 64 taps the tempo, MIDI clock sets it, and any other press of a
// foot switch turns the bypass on or off.
func (r *Rig) Receive(message midi.Message) {
	switch {
	case message.Status&0xf0 == 0xc0:
		r.mu.Lock()
		err := r.load(int(message.Data[0]))
		r.mu.Unlock()
		if err != nil {
			log.Print("program change: ", err)
		}
	case message.Status&0xf0 == 0xb0 && message.Data[0] == 64:
		if message.Pressed() {
			r.mu.Lock()
			r.tap(time.Now())
			r.mu.Unlock()
		}
	case message.Status == 0xf8:
		r.mu.Lock()
		r.tick(time.Now())
		r.mu.Unlock()
	case message.Pressed():
		r.bypass()
	}
}
