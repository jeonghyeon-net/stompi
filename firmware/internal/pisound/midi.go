//go:build tamago

package pisound

import (
	"time"

	"github.com/jeonghyeon-net/go-raspi5/gpio"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// MIDI OUT runs at 31250 bits a second, 10 bits a byte. The microcontroller
// holds 127 bytes for it and cannot tell how many it still has, so the pedal
// counts what it gave and keeps below that.
const (
	byteTime = 320 * time.Microsecond
	buffer   = 127
)

// Send queues bytes for MIDI OUT.
func (m *Microcontroller) Send(data ...byte) {
	for _, v := range data {
		m.out <- v
	}
}

// Flash flashes the lights of MIDI IN and OUT. What the length means the
// maker does not say.
func (m *Microcontroller) Flash(length byte) {
	select {
	case m.flash <- length:
	default: // one is on its way
	}
}

// Run passes the messages that come into MIDI IN to receive, and gives the
// microcontroller the bytes for MIDI OUT and the flashes. It exchanges two
// words at a time, while either side has something, and else waits for the
// microcontroller to raise its line.
func (m *Microcontroller) Run(receive func(midi.Message)) error {
	coming := m.data.Watch(gpio.Rising)
	var (
		parser   midi.Parser
		next     byte
		queued   bool
		busy     time.Time // when MIDI OUT will have sent what it was given
		received bool
		lights   = -1 // the length of a flash to give
	)
	for {
		var words []uint16
		if lights < 0 {
			select {
			case length := <-m.flash:
				lights = int(length)
			default:
			}
		}
		if lights >= 0 { // before MIDI, and whatever MIDI OUT holds
			words, lights = append(words, flash|uint16(lights)), -1
		}
		for len(words) < 2 {
			if !queued {
				select {
				case next = <-m.out:
					queued = true
				default:
				}
			}
			if !queued || time.Until(busy) >= (buffer-1)*byteTime {
				break
			}
			words, queued = append(words, send|uint16(next)), false
			if now := time.Now(); busy.Before(now) {
				busy = now
			}
			busy = busy.Add(byteTime)
		}
		if len(words) == 0 && !received && !m.data.Get() {
			var room <-chan time.Time
			out := m.out
			if queued {
				room, out = time.After(time.Until(busy)-(buffer-1)*byteTime+time.Microsecond), nil
			}
			select {
			case <-coming:
			case next = <-out:
				queued = true
			case length := <-m.flash:
				lights = int(length)
			case <-room:
			}
			continue
		}
		answers, err := m.transfer(append(words, 0, 0)[:2]...)
		if err != nil {
			return err
		}
		received = false
		for _, answer := range answers {
			if answer>>8 == 0 {
				continue
			}
			received = true
			if message, ok := parser.Feed(byte(answer)); ok {
				receive(message)
			}
		}
	}
}
