package bluetooth_low_energy

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// device is a controller in the air.
type device struct {
	address  bluetooth.Address
	name     string
	silent   bool // about MIDI
	receive  func([]byte)
	done     chan struct{}
	attempts int
}

// world is a radio with controllers that are on.
type world struct {
	mutex sync.Mutex
	on    []*device
	scans int
}

func (w *world) scan(context context.Context, seen func(bluetooth.ScanResult)) error {
	w.mutex.Lock()
	w.scans++
	var all []bluetooth.ScanResult
	for _, device := range w.on {
		if device.done != nil {
			continue // one that is connected does not advertise
		}
		first := bluetooth.ScanResult{Address: device.address, Connectable: true, RSSI: -50}
		if !device.silent {
			first.Services = []bluetooth.UUID{midiService}
		}
		all = append(all, bluetooth.ScanResult{Address: device.address, Name: device.name, RSSI: -52}, first)
	}
	w.mutex.Unlock()
	for _, result := range all {
		seen(result)
	}
	select {
	case <-context.Done():
	case <-time.After(5 * time.Millisecond):
	}
	return nil
}

func (w *world) connect(_ context.Context, to bluetooth.Address, receive func([]byte)) (link, error) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	for _, device := range w.on {
		if device.address == to {
			if device.attempts++; device.attempts == 1 {
				return nil, errors.New("the first attempt fails")
			}
			device.receive, device.done = receive, make(chan struct{})
			return &wire{w, device, device.done}, nil
		}
	}
	return nil, errors.New("gone")
}

type wire struct {
	world  *world
	device *device
	done   chan struct{}
}

func (w *wire) name() string          { return "a name of its own" }
func (w *wire) Done() <-chan struct{} { return w.done }
func (w *wire) Err() error            { return errors.New("closed") }
func (w *wire) Close() error {
	w.world.mutex.Lock()
	defer w.world.mutex.Unlock()
	if w.device.done == w.done {
		close(w.done)
		w.device.done = nil
	}
	return nil
}

func (w *world) add(name string, last byte, random bool) *device {
	device := &device{name: name, address: bluetooth.Address{MAC: [6]byte{last, 0, 0, 0, 0, 0x40}}}
	device.address.SetRandom(random)
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.on = append(w.on, device)
	return device
}

func (w *world) off(gone *device) {
	w.mutex.Lock()
	defer w.mutex.Unlock()
	w.on = slices.DeleteFunc(w.on, func(device *device) bool { return device == gone })
	if gone.done != nil {
		close(gone.done)
		gone.done = nil
	}
}

// rig keeps what it is told.
type rig struct {
	mutex sync.Mutex
	there map[string]bool // by id, whether it is connected
	names map[string]string
	heard []string
}

func (r *rig) Present(controller *proto.Controller) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.there[controller.Id], r.names[controller.Id] = controller.Connected, controller.Name
}
func (r *rig) Absent(id string) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	delete(r.there, id)
}
func (r *rig) Receive(source string, _ midi.Message) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.heard = append(r.heard, source)
}

func wait(t *testing.T, what string, is func() bool) {
	t.Helper()
	for range 1000 {
		if is() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("waited in vain: %s", what)
}

func begin(t *testing.T, world *world, database *kv.DB) (*controllers, *rig, *atomic.Bool) {
	rig, pairing := &rig{there: map[string]bool{}, names: map[string]string{}}, new(atomic.Bool)
	controllers := newControllers(world, database, rig, pairing)
	controllers.rest = 5 * time.Millisecond
	go controllers.run()
	return controllers, rig, pairing
}

func databaseIn(t *testing.T) *kv.DB {
	var files [2]*os.File
	for i, name := range []string{"first", "second"} {
		file, err := os.Create(filepath.Join(t.TempDir(), name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { file.Close() })
		files[i] = file
	}
	database, err := kv.Open(files[0], files[1])
	if err != nil {
		t.Fatal(err)
	}
	return database
}

// Two controllers stay connected at once, come back after they were off, and are known
// after a start.
func TestControllers(t *testing.T) {
	world, database := &world{}, databaseIn(t)
	controllers, told, pairing := begin(t, world, database)
	one, two, stranger := world.add("One", 1, false), world.add("Two", 2, false), world.add("A lamp", 3, false)
	stranger.silent = true
	connected := func(rig *rig, device *device) func() bool {
		return func() bool {
			rig.mutex.Lock()
			defer rig.mutex.Unlock()
			return rig.there[device.address.String()]
		}
	}
	time.Sleep(50 * time.Millisecond)
	if len(told.there) != 0 || world.scans != 0 {
		t.Errorf("without a reason it looked %d times and found %v", world.scans, told.there)
	}

	// the app sees both, and nothing that is no controller
	looking, stop := context.WithCancel(context.Background())
	ended := make(chan error, 1)
	var found []*proto.Found
	go func() {
		ended <- controllers.Find(looking, func(all []*proto.Found) error {
			told.mutex.Lock()
			defer told.mutex.Unlock()
			found = all
			return nil
		})
	}()
	wait(t, "two are found", func() bool {
		told.mutex.Lock()
		defer told.mutex.Unlock()
		return len(found) == 2 && found[0].Controller.Name == "One" && !found[0].Known && found[0].Strength == -50
	})
	stop()
	if err := <-ended; err != nil {
		t.Error(err)
	}
	// a phone that was left alone does not have the pedal search for ever
	controllers.searching = 20 * time.Millisecond
	if err := controllers.Find(context.Background(), func([]*proto.Found) error { return nil }); err != nil || controllers.wanted() {
		t.Errorf("it still searches, %v", err)
	}
	if err := controllers.Keep(&proto.Controller{Id: one.address.String(), Name: "One"}); err != nil {
		t.Fatal(err)
	}
	wait(t, "the chosen one is connected", connected(told, one))
	if connected(told, two)() {
		t.Error("the other one is connected too")
	}
	pairing.Store(true) // by the button
	wait(t, "the next one is connected", connected(told, two))
	if pairing.Load() {
		t.Error("it still lets others in")
	}
	one.receive([]byte{0x80, 0x80, 0xb0, 80, 127})
	if !slices.Equal(told.heard, []string{one.address.String()}) {
		t.Errorf("heard %v", told.heard)
	}
	world.off(one)
	wait(t, "one is off", func() bool { return !connected(told, one)() })
	world.mutex.Lock()
	world.on = append(world.on, one)
	world.mutex.Unlock()
	wait(t, "one is on again", connected(told, one))

	// both are full: a third one has to wait until one is forgotten
	three := world.add("Three", 4, false)
	if err := controllers.Keep(&proto.Controller{Id: three.address.String(), Name: "Three"}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if connected(told, three)() {
		t.Error("three are connected at once")
	}
	if err := controllers.Forget(two.address.String()); err != nil {
		t.Fatal(err)
	}
	wait(t, "the third one is connected", connected(told, three))
	if _, known := told.there[two.address.String()]; known {
		t.Error("the forgotten one is still there")
	}
	if controllers.Forget("nothing") == nil || controllers.Keep(&proto.Controller{Id: "nothing"}) == nil {
		t.Error("it knows a controller that is none")
	}

	world.off(one)
	world.off(three)
	again := &rig{there: map[string]bool{}, names: map[string]string{}}
	newControllers(world, database, again, pairing)
	if len(again.there) != 2 || again.names[three.address.String()] != "Three" {
		t.Errorf("after a start it knows %v", again.names)
	}
}

// A controller that changes its address is known by its name, and one with a lasting
// address is not taken for another with the same name.
func TestAddresses(t *testing.T) {
	world, database := &world{}, databaseIn(t)
	if err := database.Put("controller", []byte("40:00:00:00:00:01")); err != nil { // as kept before
		t.Fatal(err)
	}
	_, told, _ := begin(t, world, database)
	first := world.add("Small", 1, true)
	is := func(id string) func() bool {
		return func() bool {
			told.mutex.Lock()
			defer told.mutex.Unlock()
			return told.there[id] && told.names[id] == "Small" && len(told.there) == 1
		}
	}
	wait(t, "the one of before", is(first.address.String()))
	world.off(first)
	world.add("Small", 7, false)
	mute := &device{name: "Small", silent: true, address: bluetooth.Address{MAC: [6]byte{8, 0, 0, 0, 0, 0x40}}}
	mute.address.SetRandom(true)
	world.mutex.Lock()
	world.on = append(world.on, mute)
	world.mutex.Unlock()
	time.Sleep(50 * time.Millisecond)
	if is("40:00:00:00:00:07")() || is(mute.address.String())() {
		t.Error("another one with the same name came in")
	}
	world.off(mute)
	changed := world.add("Small", 9, true)
	wait(t, "it is known by its name", is(changed.address.String()))
}

// Packets of MIDI over Bluetooth hold several messages, each with a time, or with a
// status that runs on.
func TestPackets(t *testing.T) {
	var got []midi.Message
	packets := &packets{receive: func(message midi.Message) { got = append(got, message) }}
	packets.read([]byte{0x80, 0x81, 0xb0, 11, 1, 11, 2, 0x82, 11, 3, 0x83, 0xc0, 5})
	packets.read(nil)
	packets.read([]byte{0x80, 0x90, 0xb0, 80})
	packets.read([]byte{0x80, 127})
	want := []midi.Message{{Status: 0xb0, Data: [2]byte{11, 1}}, {Status: 0xb0, Data: [2]byte{11, 2}}, {Status: 0xb0, Data: [2]byte{11, 3}},
		{Status: 0xc0, Data: [2]byte{5}}, {Status: 0xb0, Data: [2]byte{80, 127}}}
	if !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}
