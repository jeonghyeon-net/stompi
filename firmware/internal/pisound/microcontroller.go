//go:build tamago

package pisound

import (
	"errors"
	"fmt"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/gpio"
	"github.com/jeonghyeon-net/go-raspi5/spi"
)

// Microcontroller is that of the Pisound, behind its MIDI ports and their
// lights. It speaks in words of 16 bits, the high byte first, and answers each
// word with one of its own.
type Microcontroller struct {
	Information Information

	bus   *spi.Device
	data  *gpio.Pin
	out   chan byte
	flash chan byte
}

// Information is what the microcontroller tells about itself after a reset.
type Information struct {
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

// OpenMicrocontroller resets it, reads what it tells about itself, and
// flashes the lights.
func OpenMicrocontroller() (*Microcontroller, error) {
	bus, err := spi.Open(0, 0, 100_000, spi.Mode0) // the speed that Pi 5 needs
	if err != nil {
		return nil, err
	}
	data, err := gpio.Open(pinData)
	if err != nil {
		return nil, err
	}
	data.Input(gpio.PullDown)
	reset, err := output(pinMicrocontrollerReset, false)
	if err != nil {
		return nil, err
	}
	time.Sleep(time.Millisecond)
	reset.Set(true)
	time.Sleep(64 * time.Millisecond) // until it listens
	microcontroller := &Microcontroller{bus: bus, data: data, out: make(chan byte, 1024), flash: make(chan byte, 1)}
	if microcontroller.Information, err = microcontroller.inform(); err != nil {
		return nil, err
	}
	_, err = microcontroller.transfer(flash | 8)
	return microcontroller, err
}

// transfer sends words in one go and returns the answers. The microcontroller
// needs 10 µs after each transfer.
func (m *Microcontroller) transfer(words ...uint16) ([]uint16, error) {
	data := make([]byte, 2*len(words))
	for i, w := range words {
		data[2*i], data[2*i+1] = byte(w>>8), byte(w)
	}
	err := m.bus.Tx(data, data)
	time.Sleep(10 * time.Microsecond)
	for i := range words {
		words[i] = uint16(data[2*i])<<8 | uint16(data[2*i+1])
	}
	return words, err
}

// inform reads what the microcontroller sends after a reset, a byte a word: the
// number of items, then each item as its length and its bytes. Every word
// has a high byte other than 0.
func (m *Microcontroller) inform() (Information, error) {
	next := func() (byte, error) {
		words, err := m.transfer(0)
		if err == nil && words[0]>>8 == 0 {
			err = errors.New("pisound: the microcontroller does not answer")
		}
		return byte(words[0]), err
	}
	count, err := next()
	if err != nil {
		return Information{}, err
	}
	var items [4][]byte
	for i := range int(count) {
		size, err := next()
		if err != nil {
			return Information{}, err
		}
		item := make([]byte, size)
		for j := range item {
			if item[j], err = next(); err != nil {
				return Information{}, err
			}
		}
		if i < len(items) {
			items[i] = item
		}
	}
	firmware, serial, id, hardware := items[0], items[1], items[2], items[3]
	if count < 4 {
		hardware = []byte{1, 0} // the first ones do not tell
	}
	if len(firmware) != 2 || len(serial) > 10 || len(id) > 12 || len(hardware) != 2 {
		return Information{}, fmt.Errorf("pisound: the microcontroller tells %q", items)
	}
	return Information{
		Firmware: fmt.Sprintf("%x.%02x", firmware[0], firmware[1]),
		Serial:   string(serial),
		ID:       fmt.Sprintf("%x", id),
		Hardware: fmt.Sprintf("%x.%x", hardware[0], hardware[1]),
	}, nil
}
