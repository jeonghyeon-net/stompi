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
	// grace is how long a phone that has just connected keeps its turn in any case,
	// to show that the pedal knows it. Two that come at once would otherwise send
	// each other away again and again.
	grace = 8 * time.Second
	// forgotten is when a phone that does not answer is let go in any case. Until
	// then an app that comes back to the screen goes on at once.
	forgotten = 24 * time.Hour
)

// phone is the connection to one.
type phone interface {
	Close() error
	Done() <-chan struct{}
}

// turns lets one phone after the other speak with the pedal. One that is known
// and awake keeps its turn, and so does one that has just come. One that sleeps in
// a pocket, whose app is not on the screen, or that the pedal does not know, stays
// connected too, but gives way to the next.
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
	hidden   bool // the app is not on the screen
	came     time.Time
	heard    time.Time
}

// stays reports whether another phone has to wait.
func (t *turn) stays() bool {
	if t == nil {
		return false
	}
	select {
	case <-t.phone.Done():
		return false
	default:
		return !t.hidden && (time.Since(t.came) < grace || t.known && time.Since(t.heard) < patience)
	}
}

func newTurns(send func([]byte) error) *turns {
	return &turns{phones: make(chan net.Conn), send: send, changed: make(chan struct{}, 1)}
}

// taken reports whether another phone would be sent away.
func (t *turns) taken() bool {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	return t.now.stays()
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

// serve gives a phone its turn, until it leaves or another one takes over. While
// the one before stays, the phone is sent away.
func (t *turns) serve(phone phone) {
	near, far := net.Pipe()
	now := time.Now()
	mine := &turn{Conn: far, phone: phone, received: make(chan []byte, 1024), came: now, heard: now}
	t.mutex.Lock()
	before := t.now
	if before.stays() {
		t.mutex.Unlock()
		phone.Close()
		t.change() // the chip is silent after each connection
		return
	}
	t.now = mine
	t.mutex.Unlock()
	if before != nil {
		before.Close()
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

// let answers a request of a phone that the pedal knows. The app itself, and not its
// page, tells when it leaves the screen and when it is back.
func (t *turns) let(next http.Handler, writer http.ResponseWriter, request *http.Request) {
	const hidden, shown = "/hidden", "/shown"
	path := request.URL.Path
	if mine, _ := request.Context().Value(turn{}).(*turn); mine != nil {
		t.mutex.Lock()
		before := mine.stays()
		mine.known = true
		if path == hidden || path == shown {
			mine.hidden = path == hidden
		}
		changed := mine.stays() != before
		t.mutex.Unlock()
		if changed {
			t.change()
		}
	}
	if path != hidden && path != shown {
		next.ServeHTTP(writer, request)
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
