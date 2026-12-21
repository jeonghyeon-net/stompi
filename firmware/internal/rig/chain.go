package rig

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// most is how many blocks a chain may have.
const most = 16

func (r *Rig) Add(_ context.Context, q *proto.AddRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := effect.Find(q.Kind)
	chain := r.state.Get().Chain
	if k == nil || len(chain) >= most {
		return service.Answer(fmt.Errorf("no room for a block of kind %q", q.Kind))
	}
	r.last++
	b := &proto.Block{Id: r.last, Kind: k.Name, On: true, Values: k.Defaults()}
	chain = slices.Insert(slices.Clone(chain), min(int(q.Place), len(chain)), b)
	return service.Answer(r.play(chain, false))
}

func (r *Rig) Remove(_ context.Context, q *proto.BlockRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	chain := r.state.Get().Chain
	i := find(chain, q.Id)
	if i < 0 {
		return service.Answer(errors.New("no such block"))
	}
	r.slots[q.Id].Switch(false)
	r.fadeOut()
	return service.Answer(r.play(slices.Delete(slices.Clone(chain), i, i+1), false))
}

func (r *Rig) Move(_ context.Context, q *proto.MoveRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	chain := slices.Clone(r.state.Get().Chain)
	i := find(chain, q.Id)
	if i < 0 {
		return service.Answer(errors.New("no such block"))
	}
	b := chain[i]
	chain = slices.Delete(chain, i, i+1)
	chain = slices.Insert(chain, min(int(q.Place), len(chain)), b)
	return service.Answer(r.play(chain, true))
}

func (r *Rig) Switch(_ context.Context, q *proto.SwitchRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.slots[q.Id]
	if s == nil {
		return service.Answer(errors.New("no such block"))
	}
	s.Switch(q.On)
	r.state.Change(func(n *proto.RigState) {
		n.Chain[find(n.Chain, q.Id)].On = q.On
		n.Changed = true
	})
	return service.Answer(nil)
}

func (r *Rig) Set(_ context.Context, q *proto.SetRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.slots[q.Id]
	if s == nil || int(q.Param) >= len(s.Kind.Params) {
		return service.Answer(errors.New("no such knob"))
	}
	s.Set(int(q.Param), q.Value)
	change := r.state.Quietly
	if !r.state.Get().Changed {
		change = r.state.Change
	}
	change(func(n *proto.RigState) {
		n.Chain[find(n.Chain, q.Id)].Values[q.Param] = s.Get(int(q.Param))
		n.Changed = true
	})
	return service.Answer(nil)
}

func (r *Rig) Choose(_ context.Context, q *proto.ChooseRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	chain := slices.Clone(r.state.Get().Chain)
	i := find(chain, q.Id)
	if i < 0 {
		return service.Answer(errors.New("no such block"))
	}
	b := protobuf.CloneOf(chain[i])
	b.File = q.File
	r.last++
	b.Id, chain[i] = r.last, b // a new block, which loads the file
	return service.Answer(r.play(chain, true))
}

// play makes the chain sound, with the slots of the blocks that stay. With
// dip it fades out and in, for a chain that changes too much to fade blocks.
func (r *Rig) play(chain []*proto.Block, dip bool) error {
	next := &effect.Chain{}
	slots := map[uint32]*effect.Slot{}
	for _, b := range chain {
		s := r.slots[b.Id]
		if s == nil {
			var err error
			if s, err = r.slot(b); err != nil {
				return err
			}
		}
		slots[b.Id] = s
		next.Slots = append(next.Slots, s)
	}
	for _, s := range next.Twins() {
		if s.Twin != nil {
			continue
		}
		var err error
		if s.Twin, err = r.block(s.Kind, chain[slices.Index(next.Slots, s)].File); err != nil {
			return err
		}
	}
	r.engine.Use(next, dip)
	r.slots = slots
	r.state.Change(func(n *proto.RigState) {
		n.Chain = chain
		n.Changed = true
	})
	return nil
}

// slot makes the block of a description, with the file it plays.
func (r *Rig) slot(b *proto.Block) (*effect.Slot, error) {
	k := effect.Find(b.Kind)
	if k == nil {
		return nil, fmt.Errorf("no kind %q", b.Kind)
	}
	r.last = max(r.last, b.Id)
	block, err := r.block(k, b.File)
	if err != nil {
		return nil, err
	}
	return effect.NewSlot(b.Id, k, block, b.On, b.Values), nil
}

func (r *Rig) block(k *effect.Kind, file string) (effect.Block, error) {
	block := k.New()
	if l, ok := block.(effect.Loader); ok && file != "" && k.Files != "" {
		data, err := fs.ReadFile(r.card, path.Join(k.Files, file))
		if err != nil {
			return nil, err
		}
		if err := l.Load(file, data); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}
	return block, nil
}

// fadeOut waits until the blocks switched off have faded out.
func (r *Rig) fadeOut() {
	for range 100 {
		if r.engine.Quiet() {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func find(chain []*proto.Block, id uint32) int {
	return slices.IndexFunc(chain, func(b *proto.Block) bool { return b.Id == id })
}
