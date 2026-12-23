package bluetooth_low_energy

import (
	"context"
	"encoding/hex"
	"log"
	"slices"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// service is what phones look for.
var service = bluetooth.MustUUID("5f7a0001-8d4e-4b0f-9c57-73746f6d7069")

// advertisement is what the pedal tells everyone around it.
type advertisement struct {
	id, name string
	closed   busy // for which phones, while one uses it
}

// manufacturer is the number of the company, the one for those without a number,
// and what control/lib/pedals.dart reads after it: the identity, whether the pedal
// is closed for the phones that it knows, 1, and for others, 2, and a check of the name.
func (a advertisement) manufacturer() ([]byte, error) {
	id, err := hex.DecodeString(a.id)
	closed := byte(0)
	if a.closed.known {
		closed = 1
	}
	if a.closed.unknown {
		closed += 2
	}
	return slices.Concat([]byte{0xff, 0xff}, id, []byte{closed, check(a.name)}), err
}

// check tells the name of the pedal from an older one. A phone that hears a packet
// without the name gives the app what it remembers.
func check(name string) (sum byte) {
	for _, part := range []byte(name) {
		sum = 31*sum + part
	}
	return sum
}

// packets returns the advertisement and the answer to a phone that asks for more,
// of 31 bytes at most each: fields of a length, a type and data.
func (a advertisement) packets() (first, answer []byte, err error) {
	const flags, services, name, company = 0x01, 0x07, 0x09, 0xff
	field := func(kind byte, data ...byte) []byte { return append([]byte{byte(len(data) + 1), kind}, data...) }
	manufacturer, err := a.manufacturer()
	if err != nil {
		return nil, nil, err
	}
	uuid := service.BytesLittleEndian()
	first = slices.Concat(field(flags, 0x06), field(services, uuid[:]...), field(company, manufacturer...))
	return first, field(name, []byte(a.name)...), nil
}

// advertise keeps what the pedal tells everyone up to date: its name, and
// whether a phone uses it. Then others still see it, but cannot connect. What the
// chip refuses is tried again after a second, then after two, and so on.
func (t *turns) advertise(context context.Context, names <-chan *proto.IdentityState, tell func(advertisement) error) {
	var told, tried, now advertisement
	var wait time.Duration
	var again time.Time
	for {
		select {
		case <-context.Done():
			return
		case state := <-names:
			now.id, now.name = state.Id, state.Name
		case <-t.changed:
			told, tried = advertisement{}, advertisement{} // the chip is silent after each connection
		case <-time.After(time.Second): // a phone may have left the screen long ago, or not be known
		}
		now.closed = t.closed()
		if now == told || now.id == "" || now == tried && time.Now().Before(again) {
			continue
		}
		tried = now
		var err error
		for range 3 { // a connection that ends just then turns it on again too early
			if err = tell(now); err == nil {
				break
			}
		}
		if err == nil {
			told, wait = now, 0
			continue
		}
		if wait == 0 {
			log.Print("bluetooth: advertising: ", err)
		}
		told = advertisement{}
		wait = min(max(2*wait, time.Second), time.Minute)
		again = time.Now().Add(wait)
	}
}

// The commands of the chip for advertising.
const (
	setAdvertisingKind   = 0x2006
	setAdvertisement     = 0x2008
	setAdvertisingAnswer = 0x2009
	setAdvertising       = 0x200a
)

// tell has the chip advertise this.
func (a advertisement) tell(command func(code uint16, data []byte) error) error {
	first, answer, err := a.packets()
	if err != nil {
		return err
	}
	const connectable, visible, interval, everywhere = 0, 2, 160, 7 // units of 625 µs, on all three channels
	how := make([]byte, 15)
	how[0], how[2], how[4], how[13] = interval, interval, connectable, everywhere
	if a.closed == (busy{true, true}) {
		how[4] = visible
	}
	const off, on = 0, 1
	// The chip takes a new kind only while it is silent. If it already is, it refuses this.
	_ = command(setAdvertising, []byte{off})
	for _, step := range []struct {
		code uint16
		data []byte
	}{
		{setAdvertisingKind, how},
		{setAdvertisement, padded(first)},
		{setAdvertisingAnswer, padded(answer)},
		{setAdvertising, []byte{on}},
	} {
		if err := command(step.code, step.data); err != nil {
			return err
		}
	}
	return nil
}

// padded is how the chip takes a packet: its length, and always 31 bytes.
func padded(packet []byte) []byte {
	data := make([]byte, 32)
	data[0] = byte(copy(data[1:], packet))
	return data
}
