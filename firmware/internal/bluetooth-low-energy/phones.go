//go:build tamago

package bluetooth_low_energy

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// The phone and the pedal speak HTTP/2 and TLS over two characteristics that
// carry the bytes of either direction. control/lib/link.dart is the other end.
var (
	toPedal = bluetooth.MustUUID("5f7a0002-8d4e-4b0f-9c57-73746f6d7069")
	toPhone = bluetooth.MustUUID("5f7a0003-8d4e-4b0f-9c57-73746f6d7069")
)

// phones waits for phones and answers the ones it knows with handler.
func (b *Bluetooth) phones(handler http.Handler) error {
	certificate, err := b.certificate()
	if err != nil {
		return err
	}
	out := &bluetooth.Characteristic{UUID: toPhone, Flags: bluetooth.Notify}
	turns := newTurns(out.Set)
	in := &bluetooth.Characteristic{UUID: toPedal, Flags: bluetooth.WriteCommand, OnWrite: turns.receive}
	if err := b.adapter.AddService(service, in, out); err != nil {
		return err
	}
	go func() {
		log.Print("phones: ", turns.server(b.known(turns, handler), certificate).ServeTLS(turns, "", ""))
	}()
	b.adapter.OnConnect(func(phone *bluetooth.Device) { turns.serve(phone) })
	if err := b.adapter.Advertise(bluetooth.Advertisement{Services: []bluetooth.UUID{service}}); err != nil {
		return err
	}
	go b.advertise(turns)
	return nil
}

// advertise keeps what the pedal tells everyone up to date: its name, and
// whether a phone uses it. Then others still see it, but cannot connect.
func (b *Bluetooth) advertise(turns *turns) {
	names := make(chan *proto.IdentityState)
	go func() {
		_ = b.identity.Follow(context.Background(), func(state *proto.IdentityState) error {
			names <- state
			return nil
		})
	}()
	var told, now advertisement
	for {
		select {
		case state := <-names:
			now.id, now.name = state.Id, state.Name
		case <-turns.changed:
			told = advertisement{} // the chip is silent after each connection
		case <-time.After(time.Second): // a phone may have fallen asleep, or not be known
		}
		if now.taken = turns.taken(); now == told || now.id == "" {
			continue
		}
		var err error
		for range 3 { // a connection that ends just then turns it on again too early
			if err = b.tell(now); err == nil {
				break
			}
		}
		if err != nil {
			log.Print("bluetooth: advertising: ", err)
		}
		told = now
	}
}

func (b *Bluetooth) tell(what advertisement) error {
	first, answer, err := what.packets()
	if err != nil {
		return err
	}
	const connectable, visible, interval, everywhere = 0, 2, 160, 7 // units of 625 µs, on all three channels
	how := make([]byte, 15)
	how[0], how[2], how[4], how[13] = interval, interval, connectable, everywhere
	if what.taken {
		how[4] = visible
	}
	const off, on = 0, 1
	for _, command := range []struct {
		code uint16
		data []byte
	}{
		{setAdvertising, []byte{off}}, // the chip takes a new kind only then
		{setAdvertisingKind, how},
		{setAdvertisement, padded(first)},
		{setAdvertisingAnswer, padded(answer)},
		{setAdvertising, []byte{on}},
	} {
		if status, _, err := b.adapter.HCI.Command(command.code, command.data, nil); err != nil || status != 0 {
			return errors.Join(err, fmt.Errorf("command %#04x: status %#02x", command.code, status))
		}
	}
	return nil
}

// The commands of the chip for advertising.
const (
	setAdvertisingKind   = 0x2006
	setAdvertisement     = 0x2008
	setAdvertisingAnswer = 0x2009
	setAdvertising       = 0x200a
)

// padded is how the chip takes a packet: its length, and always 31 bytes.
func padded(packet []byte) []byte {
	data := make([]byte, 32)
	data[0] = byte(copy(data[1:], packet))
	return data
}

// known lets a phone in by the secret it made for this pedal. A new one is
// learned while pairing.
func (b *Bluetooth) known(turns *turns, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		secret := request.Header.Get("Authorization")
		if _, ok := b.trusted.Load(secret); ok { // without the card, which may be busy
			turns.met(request)
			next.ServeHTTP(writer, request)
			return
		}
		_, err := b.database.Get("phone/" + secret)
		if err != nil && len(secret) >= 32 && b.newPhone.CompareAndSwap(true, false) {
			err = b.database.Put("phone/"+secret, nil)
		}
		if err != nil {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		b.trusted.Store(secret, true)
		turns.met(request)
		next.ServeHTTP(writer, request)
	})
}
