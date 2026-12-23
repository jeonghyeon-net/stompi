package rig

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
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
const most = 48

func (r *Rig) Add(_ context.Context, request *proto.AddRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	kind := effect.Find(request.Kind)
	if kind == nil {
		return service.Answer(fmt.Errorf("no kind %q", request.Kind))
	}
	chain := slices.Clone(r.state.Get().Chain)
	r.last++
	block := &proto.Block{Id: r.last, Kind: kind.Name, On: true, Values: kind.Defaults(), File: request.File, Second: request.Second}
	if id := request.Id; id > 0 && id < r.last && find(chain, id) < 0 {
		block.Id, block.On = id, r.on(id)
		delete(r.edited, id)
	}
	if i := find(chain, request.Replace); i >= 0 {
		chain[i] = block
		return service.Answer(r.change(chain, true))
	}
	if len(chain) >= most {
		return service.Answer(fmt.Errorf("a chain has at most %d blocks", most))
	}
	return service.Answer(r.change(slices.Insert(chain, min(int(request.Place), len(chain)), block), false))
}

func (r *Rig) Remove(_ context.Context, request *proto.BlockRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	chain := r.state.Get().Chain
	index := find(chain, request.Id)
	if index < 0 {
		return service.Answer(errors.New("no such block"))
	}
	r.fadeOut(r.chain.Slot(request.Id))
	return service.Answer(r.change(slices.Delete(slices.Clone(chain), index, index+1), false))
}

func (r *Rig) Move(_ context.Context, request *proto.MoveRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	chain := slices.Clone(r.state.Get().Chain)
	index := find(chain, request.Id)
	if index < 0 {
		return service.Answer(errors.New("no such block"))
	}
	block := chain[index]
	chain = slices.Delete(chain, index, index+1)
	chain = slices.Insert(chain, min(int(request.Place), len(chain)), block)
	return service.Answer(r.change(chain, true))
}

func (r *Rig) Switch(_ context.Context, request *proto.SwitchRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	slot := r.chain.Slot(request.Id)
	if slot == nil {
		return service.Answer(errors.New("no such block"))
	}
	slot.Switch(request.On)
	r.keepSwitch(request.Id, request.On, request.Reach)
	r.tell(func(state *proto.RigState) {
		state.Chain[find(state.Chain, request.Id)].On = request.On
		state.Changed = true
	})
	return service.Answer(nil)
}

func (r *Rig) Set(_ context.Context, request *proto.SetRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	slot := r.chain.Slot(request.Id)
	if slot == nil || int(request.Param) >= len(slot.Kind.Parameters) {
		return service.Answer(errors.New("no such knob"))
	}
	if looper, ok := slot.Block.(*effect.Looper); ok && request.Param == loopSwitch {
		press := effect.LooperPress(slot.Kind.Parameters[loopSwitch].Fit(request.Value))
		if r.isLooper(slot) {
			r.pressLooper(press, time.Now())
		} else {
			looper.Press(press, math.MaxInt)
			r.watchLoopers()
		}
		return service.Answer(nil)
	}
	before := slot.Get(int(request.Param))
	slot.Set(int(request.Param), request.Value)
	full := r.chain.Full() // which the size of a model changes
	if err := r.fits(r.chain); err != nil {
		slot.Set(int(request.Param), before)
		return service.Answer(err)
	}
	r.spare()
	marked := r.keepKnob(slot, request.Param, request.Reach)
	now := r.state.Get()
	at := find(now.Chain, request.Id)
	idle := r.chain.Idle(at) // which a switch changes
	change := r.state.Quietly
	if marked || !now.Changed || now.Full != full || !slices.Equal(idle, now.Chain[at].Idle) {
		change = r.tell
	}
	change(func(state *proto.RigState) {
		state.Chain[at].Values[request.Param], state.Chain[at].Idle = slot.Get(int(request.Param)), idle
		state.Changed, state.Full = true, full
	})
	if r.isLooper(slot) {
		r.tellLooper()
		r.watchLoopers()
	}
	return service.Answer(nil)
}

func (r *Rig) Choose(_ context.Context, request *proto.ChooseRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	chain := slices.Clone(r.state.Get().Chain)
	index := find(chain, request.Id)
	if index < 0 {
		return service.Answer(errors.New("no such block"))
	}
	block := protobuf.CloneOf(chain[index])
	if request.Second {
		block.Second = request.File
	} else {
		block.File = request.File
	}
	r.last++
	block.Id, chain[index] = r.last, block // a new block, which loads the file
	err := r.change(chain, true)
	if err == nil {
		r.inherit(request.Id, block.Id)
	}
	return service.Answer(err)
}

// change plays another chain, with the slots of the blocks that stay. With dip
// it fades out and in, for a chain that changes too much to fade blocks.
func (r *Rig) change(blocks []*proto.Block, dip bool) error {
	chain, err := r.build(blocks, r.chain, func(chain *effect.Chain) error {
		runtime.Gosched()
		return r.fits(chain)
	})
	if err == nil {
		err = r.fits(chain)
	}
	if err != nil {
		return err
	}
	r.play(chain, dip, func(state *proto.RigState) { state.Chain, state.Changed = blocks, true })
	r.hold()
	return nil
}

// fits refuses a chain that is too much for the pedal, unless it takes no more
// than the one that plays.
func (r *Rig) fits(chain *effect.Chain) error {
	if full := chain.Full(); full > 1 && full > r.state.Get().Full {
		return errFull
	}
	return nil
}

var errFull = errors.New("too much for the pedal: remove a block, or choose a smaller model or a shorter impulse response")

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
		r.state.Change(func(state *proto.RigState) { state.Late = late })
	}
}

func (r *Rig) play(chain *effect.Chain, dip bool, change func(*proto.RigState)) {
	r.engine.Use(chain, dip)
	r.chain = chain
	r.seat(r.state.Get().Chain)
	for _, slot := range chain.Slots {
		if r.edited[slot.ID] == nil {
			r.edited[slot.ID] = values(slot)
		}
	}
	r.spare()
	r.tell(func(state *proto.RigState) {
		state.Full = chain.Full()
		change(state)
	})
}

// build makes a chain that is ready to play, with the slots that it shares with
// another one. It changes nothing that sounds. After each step rest may end it,
// first when the block has its file, before it takes the memory to play that.
func (r *Rig) build(blocks []*proto.Block, shared *effect.Chain, rest func(*effect.Chain) error) (*effect.Chain, error) {
	chain := &effect.Chain{}
	// the first looper is that of the pedal, unless another one is already
	pedal := slices.ContainsFunc(blocks, func(block *proto.Block) bool {
		slot := shared.Slot(block.Id)
		return slot != nil && r.isLooper(slot)
	})
	for _, block := range blocks {
		slot, known := shared.Slot(block.Id), true
		if slot == nil {
			var err error
			if slot, err = r.slot(block, !pedal); err != nil {
				return nil, err
			}
			known, pedal = false, pedal || r.isLooper(slot)
		}
		chain.Slots = append(chain.Slots, slot)
		if !known {
			if err := rest(chain); err != nil {
				return nil, err
			}
		}
	}
	for _, slot := range chain.Twins() {
		if slot.Twin == nil {
			slot.Twin = r.block(slot.Kind, blocks[slices.Index(chain.Slots, slot)])
			if err := rest(chain); err != nil {
				return nil, err
			}
		}
	}
	for i, block := range blocks {
		if idle := chain.Idle(i); !slices.Equal(idle, block.Idle) {
			blocks[i] = protobuf.CloneOf(block) // the app may be reading the old one
			blocks[i].Idle = idle
		}
	}
	for _, slot := range chain.Slots {
		if shared.Slot(slot.ID) == nil {
			slot.Warm()
			if err := rest(chain); err != nil {
				return nil, err
			}
		}
	}
	return chain, nil
}

// slot makes the block of a description, with the file it plays. A looper may be that of the
// pedal.
func (r *Rig) slot(block *proto.Block, pedal bool) (*effect.Slot, error) {
	kind := effect.Find(block.Kind)
	if kind == nil {
		return nil, fmt.Errorf("no kind %q", block.Kind)
	}
	for i := len(block.Values); i < len(kind.Parameters); i++ { // the kind may have got more since it was saved
		block.Values = append(block.Values, kind.Parameters[i].Default)
	}
	made := effect.Block(r.engine.Looper)
	if kind.Name != r.engine.Knobs.Kind.Name || !pedal {
		made = r.block(kind, block)
	}
	return effect.NewSlot(block.Id, kind, made, block.On, block.Values), nil
}

// block makes a block of a kind, with the files of a description. One whose file is
// gone passes the sound through, so that the rest of its preset still plays.
func (r *Rig) block(kind *effect.Kind, description *proto.Block) effect.Block {
	block := kind.New()
	if loader, ok := block.(effect.Loader); ok {
		r.fill(kind, description.File, loader.Load)
	}
	if pair, ok := block.(effect.Pair); ok {
		r.fill(kind, description.Second, pair.LoadSecond)
	}
	return block
}

func (r *Rig) fill(kind *effect.Kind, file string, load func(string, []byte) error) {
	if file == "" || kind.Files == "" {
		return
	}
	data, err := r.shelf.read(path.Join(kind.Files, file))
	if err == nil {
		err = load(file, data)
	}
	if err != nil {
		log.Printf("rig: %s: %v", file, err)
	}
}

// fadeOut waits until a block that leaves has faded out.
func (r *Rig) fadeOut(slot *effect.Slot) {
	slot.Cut()
	for range 100 {
		if slot.Gone() {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func find(chain []*proto.Block, id uint32) int {
	return slices.IndexFunc(chain, func(block *proto.Block) bool { return block.Id == id })
}
