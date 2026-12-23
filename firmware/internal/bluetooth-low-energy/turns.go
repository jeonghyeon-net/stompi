package bluetooth_low_energy

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// packet fits into the notifications of every phone.
	packet = 182
	// ask is how long a phone may say nothing until the server asks whether it is
	// there, and patience how long until it counts as asleep.
	ask, patience = 10 * time.Second, 25 * time.Second
	// forgotten is when a phone that does not answer is let go in any case.
	forgotten = 10 * time.Minute
)

// phone is the connection to one.
type phone interface {
	Close() error
	Done() <-chan struct{}
}

// turns lets one phone after the other speak with the pedal. One that is known
// and awake keeps its turn. One that sleeps in a pocket, or that the pedal does
// not know, gives way to the next.
type turns struct {
	phones  chan net.Conn
	send    func([]byte) error // to the phone
	changed chan struct{}      // receives when taken may have changed

	mutex sync.Mutex
	now   *turn
}

// turn is the server's end of a connection to a phone.
type turn struct {
	net.Conn
	phone    phone
	received chan []byte
	known    bool
	heard    time.Time
}

func newTurns(send func([]byte) error) *turns {
	return &turns{phones: make(chan net.Conn), send: send, changed: make(chan struct{}, 1)}
}

// taken reports whether another phone would have to wait.
func (t *turns) taken() bool {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return t.now != nil && t.now.known && time.Since(t.now.heard) < patience
}

func (t *turns) change() {
	select {
	case t.changed <- struct{}{}:
	default:
	}
}

// receive takes what the phone sent.
func (t *turns) receive(data []byte) error {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.now == nil {
		return errors.New("no phone is connected")
	}
	woke := time.Since(t.now.heard) >= patience
	t.now.heard = time.Now()
	if woke {
		t.change()
	}
	select {
	case t.now.received <- data:
		return nil
	default:
		return errors.New("too much at once")
	}
}

// serve gives a phone its turn, until it leaves or another one takes over.
func (t *turns) serve(phone phone) {
	near, far := net.Pipe()
	mine := &turn{Conn: far, phone: phone, received: make(chan []byte, 1024), heard: time.Now()}
	t.mutex.Lock()
	before := t.now
	t.now = mine
	t.mutex.Unlock()
	if before != nil {
		before.Conn.Close()
		go before.phone.Close()
	}
	t.change()
	defer func() {
		near.Close()
		t.mutex.Lock()
		if t.now == mine {
			t.now = nil
		}
		t.mutex.Unlock()
		t.change()
	}()
	t.phones <- mine
	go func() {
		defer phone.Close()
		data := make([]byte, packet)
		for {
			n, err := near.Read(data)
			if err != nil || t.answer(mine, data[:n]) != nil {
				return
			}
		}
	}()
	for {
		select {
		case data := <-mine.received:
			if _, err := near.Write(data); err != nil {
				return
			}
		case <-phone.Done():
			return
		}
	}
}

// answer sends to the phone, if it still has its turn: what is sent goes to every
// phone that is connected.
func (t *turns) answer(mine *turn, data []byte) error {
	t.mutex.Lock()
	still := t.now == mine
	t.mutex.Unlock()
	if !still {
		return net.ErrClosed
	}
	return t.send(data)
}

// met notes that the pedal knows the phone that a request came from.
func (t *turns) met(request *http.Request) {
	mine, _ := request.Context().Value(turn{}).(*turn)
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if mine != nil && !mine.known {
		mine.known = true
		t.change()
	}
}

// server answers the phones. It asks one that is silent whether it is there,
// which an app that is on the screen answers by itself.
func (t *turns) server(handler http.Handler, certificate tls.Certificate) *http.Server {
	return &http.Server{
		Handler:   handler,
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}},
		HTTP2:     &http.HTTP2Config{SendPingTimeout: ask, PingTimeout: forgotten},
		ConnContext: func(parent context.Context, connection net.Conn) context.Context {
			if secure, ok := connection.(*tls.Conn); ok {
				connection = secure.NetConn()
			}
			return context.WithValue(parent, turn{}, connection)
		},
	}
}

// Accept, Close and Addr hand the phones to the server.
func (t *turns) Accept() (net.Conn, error) {
	if phone, open := <-t.phones; open {
		return phone, nil
	}
	return nil, net.ErrClosed
}
func (t *turns) Close() error   { return nil }
func (t *turns) Addr() net.Addr { return &net.UnixAddr{Name: "bluetooth"} }
