package bluetooth_low_energy

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"log"
	"math/big"
	mathematics "math/rand/v2"
	"net"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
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
	asleep   bool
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
		if !phone.asleep {
			phone.sent <- append([]byte(nil), data...)
		}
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
	air.turns = newTurns(air.send)
	server := air.server(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if !trust(request.Header.Get("Authorization")) {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		air.met(request)
		_, _ = io.WriteString(writer, "hello "+request.Header.Get("Authorization"))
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
	request, _ := http.NewRequest(http.MethodPost, "https://stompi/", strings.NewReader(""))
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
		air.mutex.Lock()
		anna.asleep = true
		air.mutex.Unlock()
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
	if end := string(first[len(first)-7:]); end != "\xff\xff\x01\x23\xab\xcd\x01" {
		t.Errorf("% x", end)
	}
	if string(answer[2:]) != name || int(answer[0]) != len(name)+1 {
		t.Errorf("% x", answer)
	}
}
