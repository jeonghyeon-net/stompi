package bluetooth_low_energy

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log"
	"math/big"
	mathematics "math/rand/v2"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// air joins the phones of a test to a pedal: what the pedal sends reaches every
// phone that is connected, as on the real one.
type air struct {
	*turns
	mutex  sync.Mutex
	phones map[*mobile]bool
}

// mobile is a phone. Its end of the connection is a net.Conn.
type mobile struct {
	net.Conn // what the pedal sent
	air      *air
	sent     chan []byte
	done     chan struct{}
	once     sync.Once
	asleep   atomic.Bool // it keeps what comes until it wakes
	web      *http.Client
}

func (m *mobile) Close() error {
	m.once.Do(func() {
		m.air.mutex.Lock()
		delete(m.air.phones, m)
		m.air.mutex.Unlock()
		close(m.done)
		m.Conn.Close()
	})
	return nil
}

func (m *mobile) Done() <-chan struct{} { return m.done }

func (m *mobile) Write(data []byte) (int, error) {
	if !m.connected() {
		return 0, net.ErrClosed
	}
	for start := 0; start < len(data); start += packet {
		if err := m.air.receive(append([]byte(nil), data[start:min(start+packet, len(data))]...)); err != nil {
			return start, err
		}
	}
	return len(data), nil
}

func (a *air) send(data []byte) error {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	for phone := range a.phones {
		phone.sent <- append([]byte(nil), data...)
	}
	return nil
}

func newAir(t *testing.T, trust func(string) bool) *air {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotAfter: time.Now().Add(1000 * time.Hour)}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	air := &air{phones: map[*mobile]bool{}}
	hello := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		_, _ = io.WriteString(writer, "hello "+request.Header.Get("Authorization"))
	})
	air.turns = newTurns(air.send)
	server := air.server(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !trust(request.Header.Get("Authorization")) {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		air.let(hello, writer, request)
	}), tls.Certificate{Certificate: [][]byte{certificate}, PrivateKey: key})
	server.ErrorLog = log.New(io.Discard, "", 0)
	go func() { _ = server.ServeTLS(air, "", "") }()
	t.Cleanup(func() {
		for {
			air.mutex.Lock()
			var one *mobile
			for one = range air.phones {
				break
			}
			air.mutex.Unlock()
			if one == nil {
				break
			}
			one.Close()
		}
		synctest.Wait()
		close(air.turns.phones)
	})
	return air
}

func (a *air) connect() *mobile {
	from, into := net.Pipe()
	phone := &mobile{Conn: from, air: a, sent: make(chan []byte, 1000), done: make(chan struct{})}
	a.mutex.Lock()
	a.phones[phone] = true
	a.mutex.Unlock()
	go a.serve(phone)
	go func() {
		for {
			select {
			case data := <-phone.sent:
				for phone.asleep.Load() && phone.connected() {
					select {
					case <-phone.done:
					case <-time.After(time.Second):
					}
				}
				_, _ = into.Write(data)
			case <-phone.done:
				into.Close()
				return
			}
		}
	}()
	time.Sleep(time.Millisecond) // until the pedal has it
	phone.web = &http.Client{Timeout: time.Minute, Transport: &http.Transport{
		ForceAttemptHTTP2: true,
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true},
		DialContext:       func(context.Context, string, string) (net.Conn, error) { return phone, nil },
	}}
	return phone
}

func (m *mobile) ask(t *testing.T, secret string) string {
	t.Helper()
	return m.call(t, secret, "/")
}

func (m *mobile) call(t *testing.T, secret, path string) string {
	t.Helper()
	request, _ := http.NewRequest(http.MethodPost, "https://stompi"+path, strings.NewReader(""))
	request.Header.Set("Authorization", secret)
	answer, err := m.web.Do(request)
	if err != nil {
		return err.Error()
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return answer.Status
	}
	data, _ := io.ReadAll(answer.Body)
	return string(data)
}

func (m *mobile) connected() bool {
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}

func friends(secret string) bool { return secret == "anna" || secret == "ben" }

func TestPhoneInUseKeepsThePedal(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		air := newAir(t, friends)
		if air.taken() {
			t.Error("taken without a phone")
		}
		anna := air.connect()
		if !air.taken() {
			t.Error("a phone that has just come has no time to show who it is")
		}
		if answer := anna.ask(t, "anna"); answer != "hello anna" {
			t.Fatal(answer)
		}
		// nobody touches the app for an hour: it still answers the pedal by itself
		for range 60 {
			time.Sleep(time.Minute)
			if !air.taken() {
				t.Fatal("a phone that is awake lost the pedal")
			}
		}
		if answer := anna.ask(t, "anna"); answer != "hello anna" {
			t.Fatal(answer)
		}
		anna.Close()
		synctest.Wait()
		if air.taken() {
			t.Error("still taken after the phone left")
		}
	})
}

func TestPhoneThatSleepsGivesWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		air := newAir(t, friends)
		anna := air.connect()
		anna.ask(t, "anna")
		anna.asleep.Store(true)
		time.Sleep(time.Minute)
		if air.taken() {
			t.Fatal("a phone that sleeps keeps the pedal from others")
		}
		if !anna.connected() {
			t.Fatal("a phone that sleeps was sent away though nobody else came")
		}
		ben := air.connect()
		if answer := ben.ask(t, "ben"); answer != "hello ben" {
			t.Fatal(answer)
		}
		if anna.connected() || !air.taken() {
			t.Error("two phones at once")
		}
	})
}

// An app that is not on the screen may still be awake, or be put to sleep.
func TestHiddenAppStaysUntilAnotherPhoneComes(t *testing.T) {
	for _, asleep := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			air := newAir(t, friends)
			anna := air.connect()
			for range 3 { // nobody else comes: it goes on at once, on the same connection
				anna.ask(t, "anna")
				if answer := anna.call(t, "anna", "/hidden"); answer != "" {
					t.Fatal(answer)
				}
				anna.asleep.Store(asleep)
				if air.taken() {
					t.Fatal("a hidden app keeps the pedal from others")
				}
				time.Sleep(3 * time.Hour)
				if air.taken() || !anna.connected() {
					t.Fatal("a hidden app was sent away, or took the pedal again by itself")
				}
				anna.asleep.Store(false)
				time.Sleep(time.Second)
				back := time.Now()
				anna.call(t, "anna", "/shown")
				if answer := anna.ask(t, "anna"); answer != "hello anna" || time.Since(back) > time.Second {
					t.Fatalf("%s after %v", answer, time.Since(back))
				}
				if !air.taken() {
					t.Fatal("the app is on the screen, but does not keep the pedal")
				}
				if ben := air.connect(); ben.connected() {
					t.Fatal("another phone took the pedal from one in use")
				}
			}
			anna.call(t, "anna", "/hidden")
			anna.asleep.Store(asleep)
			ben := air.connect()
			if answer := ben.ask(t, "ben"); answer != "hello ben" {
				t.Fatal(answer)
			}
			if anna.connected() || !air.taken() {
				t.Error("two phones at once")
			}
		})
	}
}

func TestStrangerGivesWay(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		air := newAir(t, friends)
		stranger := air.connect()
		if answer := stranger.ask(t, "somebody"); answer != "401 Unauthorized" {
			t.Fatal(answer)
		}
		if early := air.connect(); early.connected() || !stranger.connected() {
			t.Fatal("a phone that has just come was sent away by the next")
		}
		time.Sleep(grace)
		if air.taken() {
			t.Fatal("a stranger keeps the pedal from its owner")
		}
		anna := air.connect()
		if answer := anna.ask(t, "anna"); answer != "hello anna" {
			t.Fatal(answer)
		}
		if stranger.connected() || !air.taken() {
			t.Error("the stranger is still there")
		}
	})
}

// Two phones that know the pedal wait for it to start. However long each takes to
// connect, one of them soon has it, and keeps it.
func TestTwoPhonesAtOnce(t *testing.T) {
	for _, setup := range []time.Duration{300, 900, 1500, 3000, 5000} {
		for round := range 5 {
			synctest.Test(t, func(t *testing.T) {
				air := newAir(t, friends)
				over := time.Now().Add(time.Minute)
				random := func(most int) { time.Sleep(time.Duration(mathematics.IntN(most)) * time.Millisecond) }
				var phones sync.WaitGroup
				var connections, settled atomic.Int32
				for _, secret := range []string{"anna", "ben"} {
					phones.Go(func() {
						for random(1000); time.Now().Before(over); random(200) {
							if air.taken() {
								continue
							}
							time.Sleep(200 * time.Millisecond) // it connects to what it heard before
							random(300)
							connections.Add(1)
							phone := air.connect()
							select { // the size of packets, the services, the subscription
							case <-phone.done:
								continue
							case <-time.After(setup * time.Millisecond):
							}
							if phone.ask(t, secret) == "hello "+secret {
								settled.Add(1)
								time.Sleep(time.Until(over))
								if !phone.connected() {
									t.Errorf("%s was sent away", secret)
								}
							}
							phone.Close()
						}
					})
				}
				phones.Wait()
				if settled.Load() != 1 || connections.Load() > 4 {
					t.Errorf("%d ms, round %d: %d phones had the pedal, %d connections",
						setup, round, settled.Load(), connections.Load())
				}
			})
		}
	}
}

func TestPhoneComesAndGoes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		air := newAir(t, friends)
		for range 20 {
			anna := air.connect()
			if answer := anna.ask(t, "anna"); answer != "hello anna" {
				t.Fatal(answer)
			}
			anna.Close()
		}
	})
}

func TestAdvertisementFits(t *testing.T) {
	name := strings.Repeat("가", 9) + "ab"
	first, answer, err := advertisement{id: "0123abcd", name: name, taken: true}.packets()
	if err != nil || len(first) > 31 || len(answer) > 31 {
		t.Fatalf("%d and %d bytes, %v", len(first), len(answer), err)
	}
	if end := string(first[len(first)-8:]); end != "\xff\xff\x01\x23\xab\xcd\x01"+string([]byte{check(name)}) {
		t.Errorf("% x", end)
	}
	if check("Stage") != 0xde || check("작업실") != 0xca { // control/test/pedals_test.dart has the same
		t.Errorf("%#x %#x", check("Stage"), check("작업실"))
	}
	if string(answer[2:]) != name || int(answer[0]) != len(name)+1 {
		t.Errorf("% x", answer)
	}
}

// chip is a chip that advertises, as strict as the specification.
type chip struct {
	sync.Mutex
	on        bool
	kind      byte
	told      string
	refusals  int
	refuseAll bool
}

func (c *chip) command(code uint16, data []byte) error {
	c.Lock()
	defer c.Unlock()
	switch {
	case c.refuseAll, code == setAdvertisingKind && c.on:
		c.refusals++
		return errors.New("command disallowed")
	case code == setAdvertising:
		c.on = data[0] == 1
	case code == setAdvertisingKind:
		c.kind = data[4]
	case code == setAdvertisement:
		c.told = string(data[1 : 1+data[0]])
	}
	return nil
}

func TestAdvertisingFollowsThePhones(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		log.SetOutput(io.Discard)
		defer log.SetOutput(os.Stderr)
		air, chip, names := newAir(t, friends), &chip{}, make(chan *proto.IdentityState)
		context, stop := context.WithCancel(t.Context())
		defer stop()
		go air.advertise(context, names, func(what advertisement) error { return what.tell(chip.command) })
		expect := func(when string, kind byte, name string) {
			t.Helper()
			time.Sleep(1500 * time.Millisecond)
			chip.Lock()
			defer chip.Unlock()
			manufacturer, _ := advertisement{id: "0123abcd", name: name, taken: kind != 0}.manufacturer()
			if !chip.on || chip.kind != kind || !strings.HasSuffix(chip.told, string(manufacturer)) {
				t.Errorf("%s: on %v, kind %d, % x", when, chip.on, chip.kind, chip.told)
			}
		}
		const connectable, visible = 0, 2
		names <- &proto.IdentityState{Id: "0123abcd", Name: "Stage"}
		expect("free", connectable, "Stage")
		chip.Lock()
		chip.on = false // as after every connection
		chip.Unlock()
		anna := air.connect()
		anna.ask(t, "anna")
		expect("in use", visible, "Stage")
		names <- &proto.IdentityState{Id: "0123abcd", Name: "Living room"}
		expect("renamed", visible, "Living room")
		chip.Lock()
		chip.refuseAll = true
		chip.Unlock()
		anna.call(t, "anna", "/hidden")
		time.Sleep(time.Minute)
		chip.Lock()
		if chip.refusals < 60 {
			t.Error("it gave up after", chip.refusals)
		}
		chip.refuseAll = false
		chip.Unlock()
		expect("hidden", connectable, "Living room")
		anna.call(t, "anna", "/shown")
		expect("shown", visible, "Living room")
		anna.Close()
		expect("free again", connectable, "Living room")
	})
}
