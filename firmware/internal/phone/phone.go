//go:build tamago

// Package phone lets the phones the pedal knows call it over Bluetooth LE.
package phone

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log"
	"math/big"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
	"github.com/jeonghyeon-net/go-raspi5/kv"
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

type Phone struct {
	db      *kv.DB
	pairing atomic.Bool
}

func New() *Phone { return &Phone{} }

// Pair lets a new phone in for a minute.
func (p *Phone) Pair() {
	p.pairing.Store(true)
	time.AfterFunc(time.Minute, func() { p.pairing.Store(false) })
}

func (p *Phone) Pairing() bool { return p.pairing.Load() }

// Serve answers the phones with h. The phones it knows are in db.
func (p *Phone) Serve(db *kv.DB, h http.Handler) error {
	p.db = db
	certificate, err := p.certificate()
	if err != nil {
		return err
	}
	phones := make(listener)
	go func() {
		log.Print("phones: ", (&http.Server{
			Handler:   p.known(h),
			TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}},
		}).ServeTLS(phones, "", ""))
	}()

	adapter, err := bluetooth.Open(bluetooth.Config{Name: "stompi"})
	if err != nil {
		return err
	}
	received := make(chan []byte, 1024)
	in := &bluetooth.Characteristic{UUID: toPedal, Flags: bluetooth.WriteCommand, OnWrite: func(b []byte) error {
		select {
		case received <- b:
			return nil
		default:
			return errors.New("too much at once")
		}
	}}
	out := &bluetooth.Characteristic{UUID: toPhone, Flags: bluetooth.Notify}
	if err := adapter.AddService(service, in, out); err != nil {
		return err
	}
	adapter.OnConnect(func(phone *bluetooth.Device) {
		for len(received) > 0 {
			<-received
		}
		conn, far := net.Pipe()
		defer conn.Close()
		phones <- far
		go func() {
			defer phone.Close()
			b := make([]byte, packet)
			for {
				n, err := conn.Read(b)
				if err != nil || out.Set(b[:n]) != nil {
					return
				}
			}
		}()
		for {
			select {
			case b := <-received:
				if _, err := conn.Write(b); err != nil {
					return
				}
			case <-phone.Done():
				return
			}
		}
	})
	return adapter.Advertise(bluetooth.Advertisement{Services: []bluetooth.UUID{service}})
}

// known lets a phone in by the secret it made for this pedal. A new one is
// learned while pairing.
func (p *Phone) known(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret := r.Header.Get("Authorization")
		_, err := p.db.Get("phone/" + secret)
		if err != nil && len(secret) >= 32 && p.pairing.CompareAndSwap(true, false) {
			err = p.db.Put("phone/"+secret, nil)
		}
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// certificate returns the same one after every start, so that phones recognize
// the pedal. Only its key is stored.
func (p *Phone) certificate() (c tls.Certificate, err error) {
	b, err := p.db.Get("key")
	if err == kv.ErrNotFound {
		var key *ecdsa.PrivateKey
		if key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
			return c, err
		}
		if b, err = key.Bytes(); err != nil {
			return c, err
		}
		err = p.db.Put("key", b)
	}
	if err != nil {
		return c, err
	}
	key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), b)
	if err != nil {
		return c, err
	}
	// The clock starts in 1970. Without rand the signature is always the same.
	t := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Unix(0, 0), NotAfter: time.Unix(1<<32, 0)}
	der, err := x509.CreateCertificate(nil, t, t, key.Public(), key)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, err
}

// listener hands phones to the HTTP server.
type listener chan net.Conn

func (l listener) Accept() (net.Conn, error) { return <-l, nil }
func (l listener) Close() error              { return nil }
func (l listener) Addr() net.Addr            { return &net.UnixAddr{Name: "bluetooth"} }
