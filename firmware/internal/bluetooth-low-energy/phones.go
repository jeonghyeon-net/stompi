//go:build tamago

package bluetooth_low_energy

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"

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
	turns := newTurns(out.Set, b.proves, b.newPhone.Load)
	in := &bluetooth.Characteristic{UUID: toPedal, Flags: bluetooth.WriteCommand, OnWrite: turns.receive}
	if err := b.adapter.AddService(service, in, out); err != nil {
		return err
	}
	go func() {
		log.Print("phones: ", turns.server(b.known(turns, handler), certificate).ServeTLS(turns, "", ""))
	}()
	b.adapter.OnConnect(func(phone *bluetooth.Device) { turns.serve(phone) })
	identity := b.identity.Get()
	manufacturer, err := advertisement{id: identity.Id, name: identity.Name}.manufacturer()
	if err != nil {
		return err
	}
	if err := b.adapter.Advertise(bluetooth.Advertisement{
		Services: []bluetooth.UUID{service}, Manufacturer: manufacturer,
	}); err != nil {
		return err
	}
	go b.advertise(turns)
	return nil
}

// advertise tells everyone the name of the pedal and whether it is taken.
func (b *Bluetooth) advertise(turns *turns) {
	names := make(chan *proto.IdentityState)
	go func() {
		_ = b.identity.Follow(context.Background(), func(state *proto.IdentityState) error {
			names <- state
			return nil
		})
	}()
	turns.advertise(context.Background(), names, func(what advertisement) error {
		return what.tell(func(code uint16, data []byte) error {
			status, _, err := b.adapter.HCI.Command(code, data, nil)
			if err == nil && status != 0 {
				err = fmt.Errorf("command %#04x: status %#02x", code, status)
			}
			return err
		})
	})
}

// proves reports whether a phone that the pedal knows could have shown this.
func (b *Bluetooth) proves(shown string) bool {
	for key := range b.database.Keys("phone/") {
		if proof(strings.TrimPrefix(key, "phone/")) == shown {
			return true
		}
	}
	return false
}

// known lets a phone in by the secret it made for this pedal. A new one is
// learned while pairing.
func (b *Bluetooth) known(turns *turns, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		secret := request.Header.Get("Authorization")
		if _, ok := b.trusted.Load(secret); ok { // without the card, which may be busy
			turns.let(next, writer, request)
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
		turns.let(next, writer, request)
	})
}
