//go:build tamago

package pisound

import (
	"errors"
	"fmt"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/gpio"
	"github.com/jeonghyeon-net/go-raspi5/spi"
)

// MCU is the microcontroller of the Pisound, behind its MIDI ports and their
// lights. It speaks in words of 16 bits, the high byte first, and answers each
// word with one of its own.
type MCU struct {
	Info Info

	bus   *spi.Device
	data  *gpio.Pin
	out   chan byte
	flash chan byte
}

// Info is what the microcontroller tells about itself after a reset.
type Info struct {
	Firmware string // version, such as 1.07
	Serial   string
	ID       string // in hexadecimal
	Hardware string // version, such as 1.0
}

// The words that the microcontroller understands, with a byte in the low half.
// A word of 0 only asks for what it has.
const (
	send  = 0x0f00 // a byte for MIDI OUT
	flash = 0xf000 // flash the lights of MIDI IN and OUT, for so long
)

// OpenMCU resets the microcontroller, reads what it tells about itself, and
// flashes the lights.
func OpenMCU() (*MCU, error) {
	bus, err := spi.Open(0, 0, 100_000, spi.Mode0) // the speed that Pi 5 needs
	if err != nil {
		return nil, err
	}
	data, err := gpio.Open(pinData)
	if err != nil {
		return nil, err
	}
	data.Input(gpio.PullDown)
	reset, err := output(pinMCUReset, false)
	if err != nil {
		return nil, err
	}
	time.Sleep(time.Millisecond)
	reset.Set(true)
	time.Sleep(64 * time.Millisecond) // until it listens
	m := &MCU{bus: bus, data: data, out: make(chan byte, 1024), flash: make(chan byte, 1)}
	if m.Info, err = m.info(); err != nil {
		return nil, err
	}
	_, err = m.transfer(flash | 8)
	return m, err
}

// transfer sends words in one go and returns the answers. The microcontroller
// needs 10 µs after each transfer.
func (m *MCU) transfer(words ...uint16) ([]uint16, error) {
	b := make([]byte, 2*len(words))
	for i, w := range words {
		b[2*i], b[2*i+1] = byte(w>>8), byte(w)
	}
	err := m.bus.Tx(b, b)
	time.Sleep(10 * time.Microsecond)
	for i := range words {
		words[i] = uint16(b[2*i])<<8 | uint16(b[2*i+1])
	}
	return words, err
}

// info reads what the microcontroller sends after a reset, a byte a word: the
// number of items, then each item as its length and its bytes. Every word
// has a high byte other than 0.
func (m *MCU) info() (Info, error) {
	next := func() (byte, error) {
		w, err := m.transfer(0)
		if err == nil && w[0]>>8 == 0 {
			err = errors.New("pisound: the microcontroller does not answer")
		}
		return byte(w[0]), err
	}
	n, err := next()
	if err != nil {
		return Info{}, err
	}
	var items [4][]byte
	for i := range int(n) {
		size, err := next()
		if err != nil {
			return Info{}, err
		}
		item := make([]byte, size)
		for j := range item {
			if item[j], err = next(); err != nil {
				return Info{}, err
			}
		}
		if i < len(items) {
			items[i] = item
		}
	}
	firmware, serial, id, hardware := items[0], items[1], items[2], items[3]
	if n < 4 {
		hardware = []byte{1, 0} // the first ones do not tell
	}
	if len(firmware) != 2 || len(serial) > 10 || len(id) > 12 || len(hardware) != 2 {
		return Info{}, fmt.Errorf("pisound: the microcontroller tells %q", items)
	}
	return Info{
		Firmware: fmt.Sprintf("%x.%02x", firmware[0], firmware[1]),
		Serial:   string(serial),
		ID:       fmt.Sprintf("%x", id),
		Hardware: fmt.Sprintf("%x.%x", hardware[0], hardware[1]),
	}, nil
}
