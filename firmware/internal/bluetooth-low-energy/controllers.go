package bluetooth_low_energy

import (
	"cmp"
	"context"
	"errors"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
	protobuf "google.golang.org/protobuf/proto"
)

// A controller offers MIDI over Bluetooth LE, as the MIDI Association specifies.
var (
	midiService = bluetooth.MustUUID("03b80e5a-ede8-4b33-a751-6ce34ec4c700")
	midiIO      = bluetooth.MustUUID("7772e5db-3868-4112-a1a9-f2669d106bf3")
)

// Rig is what the controllers are for.
type Rig interface {
	Present(controller *proto.Controller)
	Absent(id string)
	Receive(source string, message midi.Message)
}

// radio looks around and connects.
type radio interface {
	scan(context context.Context, seen func(bluetooth.ScanResult)) error
	// connect subscribes to the MIDI of a controller.
	connect(context context.Context, to bluetooth.Address, receive func([]byte)) (link, error)
}

type link interface {
	name() string // or empty
	Done() <-chan struct{}
	Err() error
	Close() error
}

const (
	// together is how many controllers are connected at once. The chip has room for four
	// connections, and the phones need two: one speaks with the pedal, and another one may
	// ask for its turn.
	together = 2
	look     = 5 * time.Second // for them, and then rest as long, since phones wait meanwhile
	reach    = 10 * time.Second
	// searching is how long an app can look for new ones at a time, since its phone may be in a
	// pocket meanwhile.
	searching = 5 * time.Minute
)

// controllers stays connected to those the player wants, which may be switched off for a
// while, and finds new ones.
type controllers struct {
	radio     radio
	database  *kv.DB
	rig       Rig
	pairing   *atomic.Bool // lets the next new one in
	rest      time.Duration
	searching time.Duration

	wake chan struct{}

	mutex     sync.Mutex
	known     []*proto.Controller
	links     map[string]link // by id
	finders   int             // apps that look for new ones
	sightings map[string]*sighting
}

// sighting is what a controller told about itself, in more than one packet.
type sighting struct {
	address     bluetooth.Address
	name        string
	speaksMIDI  bool
	connectable bool
	strength    int
	at          time.Time
}

func newControllers(radio radio, database *kv.DB, rig Rig, pairing *atomic.Bool) *controllers {
	controllers := &controllers{radio: radio, database: database, rig: rig, pairing: pairing, rest: look, searching: searching, wake: make(chan struct{}, 1),
		links: map[string]link{}, sightings: map[string]*sighting{}}
	kept := &proto.Controls{}
	if data, err := database.Get("controllers"); err == nil {
		if err := protobuf.Unmarshal(data, kept); err != nil {
			log.Print("controllers: ", err)
		}
	} else if address, err := database.Get("controller"); err == nil { // from when there was only one
		kept.Controllers = []*proto.Controller{{Id: string(address), Name: "MIDI controller"}}
	}
	controllers.known = kept.Controllers
	for _, controller := range controllers.known {
		rig.Present(controller)
	}
	return controllers
}

func (c *controllers) hurry() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

func (c *controllers) run() {
	for {
		if !c.wanted() {
			select {
			case <-c.wake:
			case <-time.After(c.rest):
			}
			continue
		}
		finding, err := c.round()
		if err != nil {
			log.Print("controller: ", err)
		}
		if err != nil || !finding {
			select {
			case <-c.wake:
			case <-time.After(c.rest):
			}
		}
	}
}

// wanted reports whether there is a reason to look around.
func (c *controllers) wanted() bool {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.finders > 0 || len(c.links) < together && (c.pairing.Load() || len(c.known) > len(c.links))
}

// round looks around once, and connects to the first controller that is wanted. It
// reports whether to go on at once.
func (c *controllers) round() (bool, error) {
	lifetime, found := context.WithTimeout(context.Background(), look)
	defer found()
	var to *sighting
	err := c.radio.scan(lifetime, func(result bluetooth.ScanResult) {
		if to == nil && result.Address != (bluetooth.Address{}) {
			if to = c.see(result); to != nil {
				found()
			}
		}
	})
	if err != nil {
		return false, err
	}
	if to != nil {
		return true, c.connect(to)
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.finders > 0, nil
}

// see notes a device, and returns it when it is one to connect to.
func (c *controllers) see(result bluetooth.ScanResult) *sighting {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	id := result.Address.String()
	seen := c.sightings[id]
	if seen == nil {
		seen = &sighting{address: result.Address}
		c.sightings[id] = seen
	}
	seen.name = cmp.Or(result.Name, seen.name)
	seen.speaksMIDI = seen.speaksMIDI || slices.Contains(result.Services, midiService)
	seen.connectable = seen.connectable || result.Connectable
	seen.strength, seen.at = result.RSSI, time.Now()
	for old, sighting := range c.sightings {
		if time.Since(sighting.at) > 3*look {
			delete(c.sightings, old)
		}
	}
	if len(c.links) >= together || c.links[id] != nil {
		return nil
	}
	if c.recognize(id, seen) || seen.speaksMIDI && seen.connectable && c.pairing.Load() {
		return seen
	}
	return nil
}

// recognize finds out whether the player knows a controller. Some change their address
// for a random one from time to time, but not their name.
func (c *controllers) recognize(id string, seen *sighting) bool {
	if c.find(id) >= 0 {
		return true
	}
	const kind, lasting = 6, 3 // the two highest bits of a random address
	if !seen.address.IsRandom() || seen.address.MAC[5]>>kind == lasting || !seen.speaksMIDI || seen.name == "" {
		return false
	}
	at := slices.IndexFunc(c.known, func(known *proto.Controller) bool { return known.Name == seen.name && c.links[known.Id] == nil })
	if at < 0 {
		return false
	}
	c.rig.Absent(c.known[at].Id)
	c.known[at] = &proto.Controller{Id: id, Name: seen.name}
	c.save()
	return true
}

func (c *controllers) find(id string) int {
	return slices.IndexFunc(c.known, func(known *proto.Controller) bool { return known.Id == id })
}

func (c *controllers) connect(to *sighting) error {
	id := to.address.String()
	lifetime, cancel := context.WithTimeout(context.Background(), reach)
	defer cancel()
	packets := &packets{receive: func(message midi.Message) { c.rig.Receive(id, message) }}
	link, err := c.radio.connect(lifetime, to.address, packets.read)
	if err != nil {
		return err
	}
	name := to.name
	if name == "" {
		name = cmp.Or(link.name(), "MIDI controller")
	}
	c.mutex.Lock()
	at := c.find(id)
	if at < 0 && !c.pairing.Load() { // forgotten meanwhile
		c.mutex.Unlock()
		return link.Close()
	}
	if at < 0 {
		c.pairing.Store(false)
		c.known, at = append(c.known, &proto.Controller{Id: id}), len(c.known)
	}
	if name != c.known[at].Name {
		c.known[at] = &proto.Controller{Id: id, Name: name}
		c.save()
	}
	c.links[id] = link
	c.mutex.Unlock()
	log.Printf("controller: %s connected", name)
	c.rig.Present(&proto.Controller{Id: id, Name: name, Connected: true})
	go func() {
		<-link.Done()
		log.Printf("controller: %s: %v", name, link.Err())
		c.mutex.Lock()
		delete(c.links, id)
		known := c.find(id) >= 0
		c.mutex.Unlock()
		if known {
			c.rig.Present(&proto.Controller{Id: id, Name: name})
		} else {
			c.rig.Absent(id)
		}
		c.hurry()
	}()
	return nil
}

// save keeps the controllers that are known.
func (c *controllers) save() {
	data, err := protobuf.Marshal(&proto.Controls{Controllers: c.known})
	if err == nil {
		err = c.database.Put("controllers", data)
	}
	if err != nil {
		log.Print("controllers: ", err)
	}
}

// Find tells an app which controllers are nearby, for as long as it listens.
func (c *controllers) Find(context context.Context, found func([]*proto.Found) error) error {
	c.mutex.Lock()
	c.finders++
	c.mutex.Unlock()
	c.hurry()
	end := time.After(c.searching)
	defer func() {
		c.mutex.Lock()
		defer c.mutex.Unlock()
		c.finders--
	}()
	var told []*proto.Found
	for first := true; ; first = false {
		now := c.nearby()
		same := slices.EqualFunc(told, now, func(before, after *proto.Found) bool { return protobuf.Equal(before, after) })
		if first || !same {
			if err := found(now); err != nil {
				return err
			}
			told = now
		}
		select {
		case <-context.Done():
			return nil
		case <-end:
			return nil
		case <-time.After(time.Second):
		}
	}
}

func (c *controllers) nearby() (all []*proto.Found) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	for id, seen := range c.sightings {
		if at := c.find(id); (seen.speaksMIDI || at >= 0) && time.Since(seen.at) < 2*look {
			const step = 5 // finer ones only make messages
			all = append(all, &proto.Found{Strength: int32(seen.strength / step * step), Known: at >= 0,
				Controller: &proto.Controller{Id: id, Name: cmp.Or(seen.name, "MIDI controller"), Connected: c.links[id] != nil}})
		}
	}
	slices.SortFunc(all, func(first, second *proto.Found) int {
		return cmp.Or(cmp.Compare(second.Strength, first.Strength), cmp.Compare(first.Controller.Id, second.Controller.Id))
	})
	return all
}

// Keep connects to a controller from now on, whenever it is there.
func (c *controllers) Keep(controller *proto.Controller) error {
	if len(controller.Id) != len("00:00:00:00:00:00") {
		return errors.New("no such controller")
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	defer c.hurry()
	if c.find(controller.Id) >= 0 {
		return nil
	}
	kept := &proto.Controller{Id: controller.Id, Name: cmp.Or(controller.Name, "MIDI controller")}
	c.known = append(c.known, kept)
	c.save()
	c.rig.Present(kept)
	return nil
}

func (c *controllers) Forget(id string) error {
	c.mutex.Lock()
	at := c.find(id)
	if at < 0 {
		c.mutex.Unlock()
		return errors.New("no such controller")
	}
	c.known = slices.Delete(c.known, at, at+1)
	c.save()
	link := c.links[id]
	c.mutex.Unlock()
	if link == nil {
		c.rig.Absent(id)
		return nil
	}
	return link.Close()
}
