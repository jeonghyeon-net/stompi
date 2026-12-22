package rig

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path"
	"runtime"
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
	if k == nil {
		return service.Answer(fmt.Errorf("no kind %q", q.Kind))
	}
	chain := slices.Clone(r.state.Get().Chain)
	r.last++
	b := &proto.Block{Id: r.last, Kind: k.Name, On: true, Values: k.Defaults(), File: q.File}
	if i := find(chain, q.Replace); i >= 0 {
		chain[i] = b
		return service.Answer(r.change(chain, true))
	}
	if len(chain) >= most {
		return service.Answer(fmt.Errorf("a chain has at most %d blocks", most))
	}
	return service.Answer(r.change(slices.Insert(chain, min(int(q.Place), len(chain)), b), false))
}

func (r *Rig) Remove(_ context.Context, q *proto.BlockRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	chain := r.state.Get().Chain
	i := find(chain, q.Id)
	if i < 0 {
		return service.Answer(errors.New("no such block"))
	}
	r.chain.Slot(q.Id).Switch(false)
	r.fadeOut()
	return service.Answer(r.change(slices.Delete(slices.Clone(chain), i, i+1), false))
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
	return service.Answer(r.change(chain, true))
}

func (r *Rig) Switch(_ context.Context, q *proto.SwitchRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.chain.Slot(q.Id)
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
	s := r.chain.Slot(q.Id)
	if s == nil || int(q.Param) >= len(s.Kind.Params) {
		return service.Answer(errors.New("no such knob"))
	}
	before := s.Get(int(q.Param))
	s.Set(int(q.Param), q.Value)
	full := r.chain.Full() // which the size of a model changes
	if err := r.fits(r.chain); err != nil {
		s.Set(int(q.Param), before)
		return service.Answer(err)
	}
	now := r.state.Get()
	change := r.state.Quietly
	if !now.Changed || now.Full != full {
		change = r.state.Change
	}
	change(func(n *proto.RigState) {
		n.Chain[find(n.Chain, q.Id)].Values[q.Param] = s.Get(int(q.Param))
		n.Changed, n.Full = true, full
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
	return service.Answer(r.change(chain, true))
}

// change plays another chain, with the slots of the blocks that stay. With dip
// it fades out and in, for a chain that changes too much to fade blocks.
func (r *Rig) change(blocks []*proto.Block, dip bool) error {
	chain, err := r.build(blocks, r.chain, runtime.Gosched)
	if err == nil {
		err = r.fits(chain)
	}
	if err != nil {
		return err
	}
	r.play(chain, dip, func(n *proto.RigState) { n.Chain, n.Changed = blocks, true })
	return nil
}

// fits refuses a chain that is too much for the pedal, unless it takes no more
// than the one that plays.
func (r *Rig) fits(chain *effect.Chain) error {
	if full := chain.Full(); full > 1 && full > r.state.Get().Full {
		return errors.New("too much for the pedal: remove a block, or choose a smaller model")
	}
	return nil
}

// Guard tells the app while more than a tenth of the blocks come too late.
func (r *Rig) Guard() {
	before := r.engine.Late()
	for range time.Tick(3 * time.Second) {
		now := r.engine.Late()
		r.judge(now-before > 3*effect.Rate/effect.Frames/10)
		before = now
	}
}

func (r *Rig) judge(late bool) {
	if r.state.Get().Late != late {
		r.state.Change(func(n *proto.RigState) { n.Late = late })
	}
}

func (r *Rig) play(chain *effect.Chain, dip bool, change func(*proto.RigState)) {
	r.engine.Use(chain, dip)
	r.chain = chain
	r.state.Change(func(n *proto.RigState) {
		n.Full = chain.Full()
		change(n)
	})
}

// build makes a chain that is ready to play, with the slots that it shares with
// another one. It changes nothing that sounds, and rests after each block.
func (r *Rig) build(blocks []*proto.Block, shared *effect.Chain, rest func()) (*effect.Chain, error) {
	chain := &effect.Chain{}
	for _, b := range blocks {
		s := shared.Slot(b.Id)
		if s == nil {
			var err error
			if s, err = r.slot(b); err != nil {
				return nil, err
			}
			rest()
		}
		chain.Slots = append(chain.Slots, s)
	}
	for _, s := range chain.Twins() {
		if s.Twin == nil {
			s.Twin = r.block(s.Kind, blocks[slices.Index(chain.Slots, s)].File)
			rest()
		}
	}
	for _, s := range chain.Slots {
		if shared.Slot(s.ID) == nil {
			s.Warm()
			rest()
		}
	}
	return chain, nil
}

// slot makes the block of a description, with the file it plays.
func (r *Rig) slot(b *proto.Block) (*effect.Slot, error) {
	k := effect.Find(b.Kind)
	if k == nil {
		return nil, fmt.Errorf("no kind %q", b.Kind)
	}
	for i := len(b.Values); i < len(k.Params); i++ { // the kind may have got more since it was saved
		b.Values = append(b.Values, k.Params[i].Default)
	}
	return effect.NewSlot(b.Id, k, r.block(k, b.File), b.On, b.Values), nil
}

// block makes a block of a kind. One whose file is gone passes the sound
// through, so that the rest of its preset still plays.
func (r *Rig) block(k *effect.Kind, file string) effect.Block {
	block := k.New()
	l, ok := block.(effect.Loader)
	if !ok || file == "" || k.Files == "" {
		return block
	}
	data, err := r.shelf.read(path.Join(k.Files, file))
	if err == nil {
		err = l.Load(file, data)
	}
	if err != nil {
		log.Printf("rig: %s: %v", file, err)
	}
	return block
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
