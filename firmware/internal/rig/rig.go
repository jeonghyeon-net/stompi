// Package rig keeps the chain of blocks that the sound goes through: it
// changes it for the app and for MIDI, and keeps it in presets, with the
// files that blocks play.
package rig

import (
	"context"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"sync"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// Card is where the files are, the SD card.
type Card interface {
	fs.ReadDirFS
	Create(name string) (io.WriteCloser, error)
	Rename(from, to string) error
	MkdirAll(name string, mode fs.FileMode) error
	Remove(name string) error
	Space() (free, total int64, err error)
}

type Rig struct {
	engine   *effect.Engine
	pedal    Pedal
	Radio    Radio // set before the first call, or nil
	database *kv.DB
	later    service.Later
	card     Card
	shelf    shelf
	filing   sync.RWMutex // locked while the files move to another card

	mu      sync.Mutex // one change at a time
	state   *service.State[*proto.RigState]
	library *service.State[*proto.Library]
	presets [places]*proto.Preset // as in the database, nil for none: replaced, not changed
	files   []*proto.File         // on the card, by folder and name: also replaced
	chain   *effect.Chain         // that plays
	ahead   map[int]*prepared     // presets that may be next
	looking *time.Timer           // until they are prepared
	last    uint32                // the id given last
	boards  uint32                // how many took the place of another one
	unsaved unsaved               // the board of before
	taps    []time.Time
	beat    beat
	looping bool         // somebody looks at the tapes soon
	looped  *effect.Slot // the looper that was on the board last, with its loop
	scenes
	feet
}

// Pedal is what the feet reach besides the chain.
type Pedal interface {
	Bypass(on bool)
	Bypassed() bool
	// Tune starts the tuner and silences the output, or ends that.
	Tune(on bool)
}

// New makes a rig that plays through engine. It only answers MIDI until Start.
func New(engine *effect.Engine, pedal Pedal) *Rig {
	rig := &Rig{
		engine:  engine,
		pedal:   pedal,
		state:   service.NewState(&proto.RigState{Preset: -1, Tempo: 120, Catalog: version(catalog())}),
		library: service.NewState(&proto.Library{Presets: make([]string, places)}),
		chain:   &effect.Chain{},
		ahead:   map[int]*prepared{},
		scenes:  newScenes(),
		feet:    newFeet(),
	}
	rig.setVolume(1, 0)
	rig.tell(func(*proto.RigState) {})
	go rig.obeyAll()
	return rig
}

// Start loads the preset loaded last, from the database, and then lists the files on
// card.
func (r *Rig) Start(database *kv.DB, card Card) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.database, r.later.Database, r.card, r.shelf.card = database, database, card, card
	if err := r.readPresets(); err != nil {
		return err
	}
	r.readControls()
	var err error
	// a preset that was deleted leaves the chain empty
	if data, _ := database.Get("preset"); len(data) == 1 && data[0] < places && r.presets[data[0]] != nil {
		err = r.load(int(data[0]))
	}
	r.readFiles()
	r.publish()
	return err
}

// ChangeCard has the files stay as they are while move copies them to another
// card and calls use with it. The sound does not wait, and neither do presets.
func (r *Rig) ChangeCard(move func(use func(Card)) error) error {
	r.filing.Lock()
	defer r.filing.Unlock()
	return move(func(card Card) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.shelf.mutex.Lock()
		r.card, r.shelf.card = card, card
		r.shelf.mutex.Unlock()
		r.files = nil
		r.readFiles()
		r.publish()
	})
}

func (r *Rig) Watch(context context.Context, _ *emptypb.Empty, stream proto.RigWatchServerStream) error {
	return r.state.Watch(context, stream.Send)
}

func (r *Rig) WatchLibrary(context context.Context, _ *emptypb.Empty, stream proto.RigWatchLibraryServerStream) error {
	return r.library.Watch(context, stream.Send)
}

func (r *Rig) Kinds(context.Context, *emptypb.Empty) (*proto.Catalog, error) { return catalog(), nil }

func catalog() *proto.Catalog {
	catalog := &proto.Catalog{}
	for _, known := range effect.Kinds() {
		kind := &proto.Kind{Name: known.Name, Title: known.Title, Group: known.Group, Files: known.Files, About: known.About}
		for _, parameter := range known.Parameters {
			kind.Params = append(kind.Params, &proto.Param{Name: parameter.Name, Title: parameter.Title, Unit: parameter.Unit,
				Min: parameter.Min, Max: parameter.Max, DefaultValue: parameter.Default, Choices: parameter.Choices, Log: parameter.Log,
				Live: parameter.Live, Treadle: parameter.Treadle, Heavy: parameter.Heavy,
				OffLeast: parameter.OffLeast, OffMost: parameter.OffMost})
		}
		catalog.Kinds = append(catalog.Kinds, kind)
	}
	return catalog
}

// version tells whether a message is the same as one that the app kept.
func version(message protobuf.Message) string {
	data, _ := protobuf.MarshalOptions{Deterministic: true}.Marshal(message)
	return fmt.Sprintf("%08x", crc32.ChecksumIEEE(data))
}
