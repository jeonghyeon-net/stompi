// Package rig keeps the chain of blocks that the sound goes through: it
// changes it for the app and for MIDI, and keeps it in presets, with the
// files that blocks play.
package rig

import (
	"context"
	"fmt"
	"hash/crc32"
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
	WriteFile(name string, data []byte, perm fs.FileMode) error
	MkdirAll(name string, perm fs.FileMode) error
	Remove(name string) error
}

type Rig struct {
	engine *effect.Engine
	bypass func()
	db     *kv.DB
	card   Card

	mu      sync.Mutex // one change at a time
	state   *service.State[*proto.RigState]
	library *service.State[*proto.Library]
	slots   map[uint32]*effect.Slot
	last    uint32 // the id given last
	taps    []time.Time
	ticks   []time.Time // of MIDI clock
}

// New makes a rig that plays through engine. bypass switches the bypass for
// MIDI. It only answers MIDI until Start.
func New(engine *effect.Engine, bypass func()) *Rig {
	catalog, _ := protobuf.MarshalOptions{Deterministic: true}.Marshal(catalog())
	return &Rig{
		engine:  engine,
		bypass:  bypass,
		state:   service.NewState(&proto.RigState{Preset: -1, Tempo: 120, Catalog: fmt.Sprintf("%08x", crc32.ChecksumIEEE(catalog))}),
		library: service.NewState(&proto.Library{Presets: make([]string, places)}),
		slots:   map[uint32]*effect.Slot{},
	}
}

// Start loads the preset loaded last, from db, and the files on card.
func (r *Rig) Start(db *kv.DB, card Card) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.db, r.card = db, card
	if err := r.list(); err != nil {
		return err
	}
	if b, err := db.Get("preset"); err == nil && len(b) == 1 {
		if err := r.load(int(b[0])); err != kv.ErrNotFound {
			return err // a preset that was deleted leaves the chain empty
		}
	}
	return nil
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
