//go:build tamago

package bluetooth_low_energy

import "github.com/jeonghyeon-net/stompi/firmware/internal/midi"

// packets reads the MIDI out of the packets of MIDI over Bluetooth LE. Each
// starts with a header byte, and a time stamp, which has its top bit set like
// a status byte, comes before every status byte. Data bytes that keep the
// running status may come without one.
type packets struct {
	midi.Parser
	receive func(midi.Message)
}

func (r *packets) read(data []byte) {
	stamped := false
	for _, value := range data[min(1, len(data)):] {
		if value&0x80 != 0 && !stamped {
			stamped = true
			continue
		}
		stamped = false
		if message, ok := r.Feed(value); ok {
			r.receive(message)
		}
	}
}
