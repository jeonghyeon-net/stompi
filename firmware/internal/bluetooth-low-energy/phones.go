//go:build tamago

package bluetooth_low_energy

import (
	"crypto/tls"
	"errors"
	"log"
	"net"
	"net/http"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
)

// The phone and the pedal speak HTTP/2 and TLS over two characteristics that
// carry the bytes of either direction. control/lib/link.dart is the other end.
var (
	service = bluetooth.MustUUID("5f7a0001-8d4e-4b0f-9c57-73746f6d7069")
	toPedal = bluetooth.MustUUID("5f7a0002-8d4e-4b0f-9c57-73746f6d7069")
	toPhone = bluetooth.MustUUID("5f7a0003-8d4e-4b0f-9c57-73746f6d7069")
)

// packet fits into the notifications of every phone.
const packet = 182

// phones waits for phones and answers the ones it knows with h.
func (b *Bluetooth) phones(h http.Handler) error {
	certificate, err := b.certificate()
	if err != nil {
		return err
	}
	phones := make(listener)
	go func() {
		log.Print("phones: ", (&http.Server{
			Handler:   b.known(h),
			TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}},
		}).ServeTLS(phones, "", ""))
	}()
	received := make(chan []byte, 1024)
	in := &bluetooth.Characteristic{UUID: toPedal, Flags: bluetooth.WriteCommand, OnWrite: func(p []byte) error {
		select {
		case received <- p:
			return nil
		default:
			return errors.New("too much at once")
		}
	}}
	out := &bluetooth.Characteristic{UUID: toPhone, Flags: bluetooth.Notify}
	if err := b.adapter.AddService(service, in, out); err != nil {
		return err
	}
	b.adapter.OnConnect(func(phone *bluetooth.Device) {
		for len(received) > 0 {
			<-received
		}
		conn, far := net.Pipe()
		defer conn.Close()
		phones <- far
		go func() {
			defer phone.Close()
			p := make([]byte, packet)
			for {
				n, err := conn.Read(p)
				if err != nil || out.Set(p[:n]) != nil {
					return
				}
			}
		}()
		for {
			select {
			case p := <-received:
				if _, err := conn.Write(p); err != nil {
					return
				}
			case <-phone.Done():
				return
			}
		}
	})
	return b.adapter.Advertise(bluetooth.Advertisement{Services: []bluetooth.UUID{service}})
}

// known lets a phone in by the secret it made for this pedal. A new one is
// learned while pairing.
func (b *Bluetooth) known(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret := r.Header.Get("Authorization")
		if _, ok := b.trusted.Load(secret); ok { // without the card, which may be busy
			next.ServeHTTP(w, r)
			return
		}
		_, err := b.db.Get("phone/" + secret)
		if err != nil && len(secret) >= 32 && b.newPhone.CompareAndSwap(true, false) {
			err = b.db.Put("phone/"+secret, nil)
		}
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		b.trusted.Store(secret, true)
		next.ServeHTTP(w, r)
	})
}

// listener hands phones to the HTTP server.
type listener chan net.Conn

func (l listener) Accept() (net.Conn, error) { return <-l, nil }
func (l listener) Close() error              { return nil }
func (l listener) Addr() net.Addr            { return &net.UnixAddr{Name: "bluetooth"} }
