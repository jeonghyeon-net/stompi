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
	MkdirAll(name string, perm fs.FileMode) error
	Remove(name string) error
	Space() (free, total int64, err error)
}

type Rig struct {
	engine *effect.Engine
	bypass func()
	db     *kv.DB
	later  service.Later
	card   Card
	shelf  shelf
	filing sync.RWMutex // locked while the files move to another card

	mu      sync.Mutex // one change at a time
	state   *service.State[*proto.RigState]
	library *service.State[*proto.Library]
	presets [places]*proto.Preset // as in db, nil for none: replaced, not changed
	files   []*proto.File         // on the card, by folder and name: also replaced
	chain   *effect.Chain         // that plays
	ahead   map[int]*prepared     // presets that may be next
	looking *time.Timer           // until they are prepared
	last    uint32                // the id given last
	taps    []time.Time
	ticks   []time.Time // of MIDI clock
}

// New makes a rig that plays through engine. bypass switches the bypass for
// MIDI. It only answers MIDI until Start.
func New(engine *effect.Engine, bypass func()) *Rig {
	return &Rig{
		engine:  engine,
		bypass:  bypass,
		state:   service.NewState(&proto.RigState{Preset: -1, Tempo: 120, Catalog: version(catalog())}),
		library: service.NewState(&proto.Library{Presets: make([]string, places)}),
		chain:   &effect.Chain{},
		ahead:   map[int]*prepared{},
	}
}

// Start loads the preset loaded last, from db, and then lists the files on
// card.
func (r *Rig) Start(db *kv.DB, card Card) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.db, r.later.Database, r.card, r.shelf.card = db, db, card, card
	if err := r.readPresets(); err != nil {
		return err
	}
	var err error
	// a preset that was deleted leaves the chain empty
	if b, _ := db.Get("preset"); len(b) == 1 && b[0] < places && r.presets[b[0]] != nil {
		err = r.load(int(b[0]))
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

func (r *Rig) Watch(ctx context.Context, _ *emptypb.Empty, stream proto.RigWatchServerStream) error {
	return r.state.Watch(ctx, stream.Send)
}

func (r *Rig) WatchLibrary(ctx context.Context, _ *emptypb.Empty, stream proto.RigWatchLibraryServerStream) error {
	return r.library.Watch(ctx, stream.Send)
}

func (r *Rig) Kinds(context.Context, *emptypb.Empty) (*proto.Catalog, error) { return catalog(), nil }

func catalog() *proto.Catalog {
	c := &proto.Catalog{}
	for _, k := range effect.Kinds() {
		kind := &proto.Kind{Name: k.Name, Title: k.Title, Group: k.Group, Files: k.Files, About: k.About}
		for _, p := range k.Params {
			kind.Params = append(kind.Params, &proto.Param{Name: p.Name, Title: p.Title, Unit: p.Unit,
				Min: p.Min, Max: p.Max, DefaultValue: p.Default, Choices: p.Choices, Log: p.Log})
		}
		c.Kinds = append(c.Kinds, kind)
	}
	return c
}

// version tells whether a message is the same as one that the app kept.
func version(m protobuf.Message) string {
	b, _ := protobuf.MarshalOptions{Deterministic: true}.Marshal(m)
	return fmt.Sprintf("%08x", crc32.ChecksumIEEE(b))
}
