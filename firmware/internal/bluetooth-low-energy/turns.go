package bluetooth_low_energy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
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
	// pocket is how long the pedal waits for a phone that it knows after its app left
	// the screen, for a message, a file or to sign in, until another one that it knows
	// can have it.
	pocket = 2 * time.Minute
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

// turns lets one phone after the other speak with the pedal. One that the pedal
// knows keeps its turn while its app is on the screen, and a while longer. After
// that it stays connected, but gives way to another one that the pedal knows. A new
// phone gets the pedal only from another new one, or while the pedal is pairing.
type turns struct {
	phones  chan net.Conn
	send    func([]byte) error // to every phone that is connected
	knows   func(proof string) bool
	pairing func() bool
	changed chan struct{} // receives when closed may have changed

	mutex   sync.Mutex
	now     *turn
	next    *turn     // has to show first that it may take over
	decided sync.Cond // whether it does
}

// turn is the server's end of a connection to a phone.
type turn struct {
	net.Conn
	phone    phone
	received chan []byte
	began    bool // its handshake, while it is the next one
	known    bool
	hidden   bool // the app is not on the screen
	came     time.Time
	used     time.Time // when the phone last said something with the app on the screen
}

// busy tells which phones cannot have the pedal now.
type busy struct{ known, unknown bool }

func (t *turns) busy() busy {
	now := t.now
	if now == nil {
		return busy{}
	}
	select {
	case <-now.phone.Done():
		return busy{}
	default:
	}
	silent := time.Since(now.used)
	switch {
	case time.Since(now.came) < grace:
		return busy{true, true}
	case !now.known:
		return busy{}
	}
	return busy{known: silent < pocket, unknown: !t.pairing() || !now.hidden && silent < patience}
}

func newTurns(send func([]byte) error, knows func(proof string) bool, pairing func() bool) *turns {
	t := &turns{phones: make(chan net.Conn), send: send, knows: knows, pairing: pairing, changed: make(chan struct{}, 1)}
	t.decided.L = &t.mutex
	return t
}

// closed tells which phones would be sent away.
func (t *turns) closed() busy {
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.next != nil {
		return busy{true, true}
	}
	return t.busy()
}

func (t *turns) change() {
	t.decided.Broadcast()
	select {
	case t.changed <- struct{}{}:
	default:
	}
}

// receive takes what a phone sent. The chip does not tell which one: the first
// packet of a new one begins its handshake, and those of the other one are encrypted.
func (t *turns) receive(data []byte) error {
	handshake, encrypted := []byte{22, 3, 1}, []byte{23, 3, 3}
	t.mutex.Lock()
	defer t.mutex.Unlock()
	to := t.now
	if next := t.next; next != nil && (to == nil || bytes.HasPrefix(data, handshake) || next.began && !bytes.HasPrefix(data, encrypted)) {
		next.began = true
		to = next
	}
	if to == nil {
		return errors.New("no phone is connected")
	}
	if !to.hidden {
		to.used = time.Now()
	}
	select {
	case to.received <- data:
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
	mine := &turn{Conn: far, phone: phone, received: make(chan []byte, 1024), came: now, used: now}
	t.mutex.Lock()
	switch closed := t.busy(); {
	case t.next != nil || closed == busy{true, true}:
		t.mutex.Unlock()
		phone.Close()
		t.change() // the chip is silent after each connection
		return
	case closed == busy{}:
		t.take(mine)
	default:
		t.next = mine
	}
	t.mutex.Unlock()
	t.change()
	defer func() {
		near.Close()
		t.mutex.Lock()
		if t.now == mine {
			t.now = nil
		}
		if t.next == mine {
			t.next = nil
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
	late := time.After(grace)
	for {
		select {
		case <-late:
			t.mutex.Lock()
			waits := t.next == mine
			t.mutex.Unlock()
			if waits {
				return
			}
		case data := <-mine.received:
			if _, err := near.Write(data); err != nil {
				return
			}
		case <-phone.Done():
			return
		}
	}
}

// take gives a phone its turn.
func (t *turns) take(mine *turn) {
	before := t.now
	t.now, t.next = mine, nil
	if before != nil {
		before.Close()
		go before.phone.Close()
	}
}

// admit decides about a phone that began its handshake, before it gets an answer.
// The name of the server that it asks for proves that the pedal knows it.
func (t *turns) admit(hello *tls.ClientHelloInfo) (*tls.Config, error) {
	mine, _ := hello.Conn.(*turn)
	t.mutex.Lock()
	defer t.mutex.Unlock()
	if t.next != mine {
		return nil, nil
	}
	defer t.change()
	closed := t.busy()
	refused := closed.unknown
	if t.knows(hello.ServerName) {
		refused = closed.known
	}
	if refused {
		t.next = nil
		return nil, errors.New("the pedal is in use")
	}
	t.take(mine)
	return nil, nil
}

// proof is what a phone shows of its secret before anything is encrypted.
func proof(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:16])
}

// answer sends to the phone, if it still has its turn: what is sent goes to every
// phone that is connected, and would spoil the handshake of the next one.
func (t *turns) answer(mine *turn, data []byte) error {
	t.mutex.Lock()
	for t.now == mine && t.next != nil {
		t.decided.Wait()
	}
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
		before := t.busy()
		mine.known = true
		if path == hidden || path == shown {
			mine.hidden, mine.used = path == hidden, time.Now()
			if next := t.next; next != nil && path == shown {
				t.next = nil // it came too late
				go next.phone.Close()
			}
		}
		changed := t.busy() != before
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
		TLSConfig: &tls.Config{Certificates: []tls.Certificate{certificate}, GetConfigForClient: t.admit},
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
