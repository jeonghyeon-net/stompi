package rig

import (
	"context"
	"errors"
	"fmt"

	"github.com/jeonghyeon-net/go-raspi5/kv"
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
	err := r.put(place, &proto.Preset{Name: q.Name, Chain: now.Chain, Tempo: now.Tempo})
	if err == nil {
		err = r.db.Put("preset", []byte{byte(place)})
	}
	if err != nil {
		return service.Answer(err)
	}
	r.state.Change(func(n *proto.RigState) { n.Preset, n.Changed = int32(place), false })
	return service.Answer(r.list())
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
	return service.Answer(r.list())
}

func (r *Rig) RenamePreset(_ context.Context, request *proto.SaveRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	presets, err := r.presets()
	if err != nil {
		return service.Answer(err)
	}
	if request.Place >= places || presets[request.Place] == nil || request.Name == "" {
		return service.Answer(errors.New("no such preset"))
	}
	preset := presets[request.Place]
	preset.Name = request.Name
	if err := r.put(int(request.Place), preset); err != nil {
		return service.Answer(err)
	}
	return service.Answer(r.list())
}

func (r *Rig) MovePreset(_ context.Context, request *proto.MovePresetRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return service.Answer(r.movePreset(int(request.From), int(request.To)))
}

func (r *Rig) movePreset(from, to int) error {
	presets, err := r.presets()
	if err != nil {
		return err
	}
	if from >= places || to >= places || presets[from] == nil || presets[to] == nil {
		return errors.New("no such preset")
	}
	step := 1
	if to < from {
		step = -1
	}
	var all kv.Batch
	now, loaded := int(r.state.Get().Preset), -1
	move := func(preset *proto.Preset, from, to int) error {
		if from == now {
			loaded = to
		}
		data, err := protobuf.Marshal(preset)
		all.Put(key(to), data)
		return err
	}
	free := from
	for place := from; place != to; {
		place += step
		if presets[place] == nil {
			continue
		}
		if err := move(presets[place], place, free); err != nil {
			return err
		}
		free = place
	}
	if err := move(presets[from], from, to); err != nil {
		return err
	}
	if loaded >= 0 {
		all.Put("preset", []byte{byte(loaded)})
	}
	if err := r.db.Write(&all); err != nil {
		return err
	}
	if loaded >= 0 {
		r.state.Change(func(n *proto.RigState) { n.Preset = int32(loaded) })
	}
	return r.list()
}

func (r *Rig) put(place int, p *proto.Preset) error {
	b, err := protobuf.Marshal(p)
	if err != nil {
		return err
	}
	return r.db.Put(key(place), b)
}

// presets reads them all, by place: nil for an empty one.
func (r *Rig) presets() ([]*proto.Preset, error) {
	all := make([]*proto.Preset, places)
	for k := range r.db.Keys("preset/") {
		var place int
		if _, err := fmt.Sscanf(k, "preset/%d", &place); err != nil || place >= places {
			continue
		}
		b, err := r.db.Get(k)
		if err != nil {
			return nil, err
		}
		all[place] = &proto.Preset{}
		if err := protobuf.Unmarshal(b, all[place]); err != nil {
			return nil, err
		}
	}
	return all, nil
}
