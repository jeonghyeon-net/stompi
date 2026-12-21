package rig

import (
	"context"
	"errors"
	"fmt"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// places is how many presets there are, as many as MIDI programs.
const places = 128

func key(place int) string { return fmt.Sprintf("preset/%03d", place) }

func (r *Rig) Load(_ context.Context, q *proto.PresetRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return service.Answer(r.load(int(q.Place)))
}

func (r *Rig) load(place int) error {
	if r.db == nil || place >= places {
		return errors.New("no such preset")
	}
	b, err := r.db.Get(key(place))
	if err != nil {
		return err
	}
	var p proto.Preset
	if err := protobuf.Unmarshal(b, &p); err != nil {
		return err
	}
	r.slots = map[uint32]*effect.Slot{} // a new chain: nothing carries on
	if err := r.play(p.Chain, true); err != nil {
		return err
	}
	r.tempo(p.Tempo)
	r.state.Change(func(n *proto.RigState) {
		n.Preset, n.Changed = int32(place), false
	})
	return r.db.Put("preset", []byte{byte(place)})
}

func (r *Rig) Save(_ context.Context, q *proto.SaveRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	place := int(q.Place)
	if r.db == nil || place >= places || q.Name == "" {
		return service.Answer(errors.New("a preset needs a place and a name"))
	}
	now := r.state.Get()
	b, err := protobuf.Marshal(&proto.Preset{Name: q.Name, Chain: now.Chain, Tempo: now.Tempo})
	if err == nil {
		err = r.db.Put(key(place), b)
	}
	if err == nil {
		err = r.db.Put("preset", []byte{byte(place)})
	}
	if err != nil {
		return service.Answer(err)
	}
	r.state.Change(func(n *proto.RigState) { n.Preset, n.Changed = int32(place), false })
	r.library.Change(func(n *proto.Library) { n.Presets[place] = q.Name })
	return service.Answer(nil)
}

func (r *Rig) Delete(_ context.Context, q *proto.PresetRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	place := int(q.Place)
	if r.db == nil || place >= places {
		return service.Answer(errors.New("no such preset"))
	}
	if err := r.db.Delete(key(place)); err != nil {
		return service.Answer(err)
	}
	if r.state.Get().Preset == int32(place) {
		r.state.Change(func(n *proto.RigState) { n.Preset = -1 })
	}
	r.library.Change(func(n *proto.Library) { n.Presets[place] = "" })
	return service.Answer(nil)
}

// names reads the names of the presets.
func (r *Rig) names() ([]string, error) {
	names := make([]string, places)
	for k := range r.db.Keys("preset/") {
		var place int
		if _, err := fmt.Sscanf(k, "preset/%d", &place); err != nil || place >= places {
			continue
		}
		b, err := r.db.Get(k)
		if err != nil {
			return nil, err
		}
		var p proto.Preset
		if err := protobuf.Unmarshal(b, &p); err != nil {
			return nil, err
		}
		names[place] = p.Name
	}
	return names, nil
}
