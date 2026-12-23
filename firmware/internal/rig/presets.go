package rig

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"runtime"
	"slices"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// places is how many presets there are, as many as MIDI programs.
const places = 128

// tolerance is how full a preset may make the pedal: one that was just not too
// much must load again, though the time that its blocks take is never quite the same.
const tolerance = 1.05

func key(place int) string { return fmt.Sprintf("preset/%03d", place) }

func (r *Rig) Load(_ context.Context, request *proto.PresetRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return service.Answer(r.load(int(request.Place)))
}

func (r *Rig) load(place int) error {
	if place >= places || r.presets[place] == nil {
		return errors.New("no such preset")
	}
	next := r.ahead[place]
	if next == nil || next.preset != r.presets[place] {
		var err error
		if next, err = r.prepare(r.presets[place], bearable); err != nil {
			return err
		}
	}
	if err := bearable(next.chain); err != nil {
		return err
	}
	delete(r.ahead, place) // from now on it changes
	r.leave()
	r.last = 0
	for _, block := range next.blocks {
		r.last = max(r.last, block.Id)
	}
	r.unpack(next.preset, next.blocks)
	r.begin(next, place, false)
	return nil
}

// begin plays a prepared chain in place of the whole board.
func (r *Rig) begin(next *prepared, place int, changed bool) {
	tempo := inRange(next.preset.Tempo)
	if r.beat.runs(time.Now()) {
		tempo = r.beat.tempo
	}
	r.engine.SetTempo(tempo)
	r.boards++
	r.forget()
	if place >= 0 {
		r.bank = place / r.count()
		r.later.Put("preset", []byte{byte(place)})
	}
	r.takeLoop(next)
	r.play(next.chain, true, func(state *proto.RigState) {
		state.Chain, state.Tempo, state.Preset, state.Changed = next.blocks, tempo, int32(place), changed
	})
	r.hold()
	r.lookAheadSoon()
}

// takeLoop has the loop go on in the looper of the next chain, or wait for one that has it.
func (r *Rig) takeLoop(next *prepared) {
	slot, _ := r.looper()
	if slot == nil {
		if slot = r.looped; slot == nil {
			return
		}
		slot.Set(0, loopStop)
	}
	r.looped = slot
	if at := slices.IndexFunc(next.blocks, func(block *proto.Block) bool { return block.Kind == slot.Kind.Name }); at >= 0 {
		next.chain.Slots[at].TakeLoop(slot)
		next.blocks[at].Values[0], next.blocks[at].Loop = slot.Get(0), loopOf(slot)
	}
}

// unsaved is the board that a preset was loaded over last, while it was not saved.
type unsaved struct {
	count  uint32
	scenes scenes
	state  *proto.RigState // or nil once it is back
	last   uint32
}

// leave keeps a board that was not saved, as it is without a foot on a switch.
func (r *Rig) leave() {
	now := protobuf.CloneOf(r.state.Get())
	if !now.Changed || len(now.Chain) == 0 {
		return
	}
	for i, slot := range r.chain.Slots {
		now.Chain[i].On, now.Chain[i].Values = r.standing(slot)
	}
	r.unsaved = unsaved{r.unsaved.count + 1, r.scenes, now, r.last}
}

// Recover brings the board back that was not saved. One that it takes the place of can
// come back in turn.
func (r *Rig) Recover(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	board := r.unsaved
	if board.state == nil {
		return service.Answer(errors.New("there is no board to bring back"))
	}
	next, err := r.prepare(&proto.Preset{Chain: board.state.Chain, Tempo: board.state.Tempo}, bearable)
	if err != nil {
		return service.Answer(err)
	}
	r.unsaved.state = nil
	r.leave()
	r.scenes, r.last = board.scenes, board.last
	r.begin(next, int(board.state.Preset), true)
	return service.Answer(nil)
}

func bearable(chain *effect.Chain) error {
	runtime.Gosched()
	if chain.Full() > tolerance {
		return errors.New("this preset is too much for the pedal")
	}
	return nil
}

// prepared is the chain of a preset, ready to play.
type prepared struct {
	preset *proto.Preset
	blocks []*proto.Block
	chain  *effect.Chain
}

func (r *Rig) prepare(preset *proto.Preset, rest func(*effect.Chain) error) (*prepared, error) {
	next := &prepared{preset: preset, blocks: protobuf.CloneOf(preset).Chain}
	var err error
	next.chain, err = r.build(next.blocks, &effect.Chain{}, rest)
	return next, err
}

// lookAheadSoon looks ahead once nothing has changed for a moment, so that no
// chains are made for somebody who steps through many presets.
func (r *Rig) lookAheadSoon() {
	const pause = 300 * time.Millisecond
	if r.looking == nil {
		r.looking = time.AfterFunc(pause, r.lookAhead)
	} else {
		r.looking.Reset(pause)
	}
}

// near are the presets that may be next: those that the switches have, and those before
// and after the one that plays.
func (r *Rig) near() (all []int) {
	if r.mode == proto.Mode_PRESET {
		for place := r.bank * r.count(); place < min((r.bank+1)*r.count(), places); place++ {
			all = append(all, place)
		}
	}
	if place := int(r.state.Get().Preset); place >= 0 {
		all = append(all, (place+1)%places, (place+places-1)%places)
	}
	return all
}

// lookAhead prepares the presets that may be next, so that the step to them takes no
// time.
func (r *Rig) lookAhead() {
	r.mu.Lock()
	place, beside := r.state.Get().Preset, r.near()
	maps.DeleteFunc(r.ahead, func(at int, old *prepared) bool {
		return !slices.Contains(beside, at) || old.preset != r.presets[at]
	})
	r.mu.Unlock()
	for _, next := range beside {
		r.mu.Lock()
		preset, files := r.presets[next], r.files
		wanted := func() bool {
			return r.state.Get().Preset == place && slices.Contains(r.near(), next) && r.presets[next] == preset && r.ahead[next] == nil
		}
		needed := preset != nil && wanted() && int32(next) != place
		r.mu.Unlock()
		if !needed {
			continue
		}
		made, err := r.prepare(preset, func(chain *effect.Chain) error {
			time.Sleep(2 * time.Millisecond)
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.held(chain) > 1 {
				return errFull
			}
			return nil
		})
		r.mu.Lock()
		if err == nil && wanted() && slices.Equal(files, r.files) {
			r.ahead[next] = made
		}
		r.mu.Unlock()
	}
}

// held is how much of the memory for a chain take the one that plays, those that
// are ready and another: no more than one may, which leaves as much for a chain
// that nobody foresaw.
func (r *Rig) held(chain *effect.Chain) float32 {
	all := []*effect.Chain{r.chain, chain}
	for _, next := range r.ahead {
		all = append(all, next.chain)
	}
	return effect.Held(all...)
}

// spare lets go of the chains that are ready when there is no more room for them.
func (r *Rig) spare() {
	if r.held(r.chain) > 1 {
		clear(r.ahead)
	}
}

func (r *Rig) Save(_ context.Context, request *proto.SaveRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	place := int(request.Place)
	if r.database == nil || place >= places || request.Name == "" {
		return service.Answer(errors.New("a preset needs a place and a name"))
	}
	preset := r.pack()
	preset.Name = request.Name
	if err := r.put(map[int]*proto.Preset{place: preset}); err != nil {
		return service.Answer(err)
	}
	r.later.Put("preset", []byte{byte(place)})
	r.sync(func(state *proto.RigState) { state.Preset, state.Changed = int32(place), false })
	r.publish()
	return service.Answer(nil)
}

func (r *Rig) Delete(_ context.Context, request *proto.PresetRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	place := int(request.Place)
	if r.database == nil || place >= places {
		return service.Answer(errors.New("no such preset"))
	}
	if err := r.database.Delete(key(place)); err != nil {
		return service.Answer(err)
	}
	r.presets[place] = nil
	if board := r.unsaved.state; board != nil && board.Preset == int32(place) {
		board.Preset = -1
	}
	if r.state.Get().Preset == int32(place) {
		r.tell(func(state *proto.RigState) { state.Preset = -1 })
	}
	r.publish()
	return service.Answer(nil)
}

func (r *Rig) RenamePreset(_ context.Context, request *proto.SaveRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if request.Place >= places || r.presets[request.Place] == nil || request.Name == "" {
		return service.Answer(errors.New("no such preset"))
	}
	preset := protobuf.CloneOf(r.presets[request.Place])
	preset.Name = request.Name
	if err := r.put(map[int]*proto.Preset{int(request.Place): preset}); err != nil {
		return service.Answer(err)
	}
	r.publish()
	return service.Answer(nil)
}

func (r *Rig) MovePreset(_ context.Context, request *proto.MovePresetRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return service.Answer(r.movePreset(int(request.From), int(request.To)))
}

func (r *Rig) movePreset(from, to int) error {
	if from >= places || to >= places || r.presets[from] == nil || r.presets[to] == nil {
		return errors.New("no such preset")
	}
	step := 1
	if to < from {
		step = -1
	}
	changed, moved := map[int]*proto.Preset{}, map[int32]int32{}
	move := func(from, to int) { changed[to], moved[int32(from)] = r.presets[from], int32(to) }
	free := from
	for place := from; place != to; {
		if place += step; r.presets[place] != nil {
			move(place, free)
			free = place
		}
	}
	move(from, to)
	if err := r.put(changed); err != nil {
		return err
	}
	if board := r.unsaved.state; board != nil {
		if to, ok := moved[board.Preset]; ok {
			board.Preset = to
		}
	}
	if loaded, ok := moved[r.state.Get().Preset]; ok {
		r.later.Put("preset", []byte{byte(loaded)})
		r.tell(func(state *proto.RigState) { state.Preset = loaded })
	}
	r.publish()
	return nil
}

// put keeps presets, all of them or none when the power fails.
func (r *Rig) put(changed map[int]*proto.Preset) error {
	var batch kv.Batch
	for place, preset := range changed {
		data, err := protobuf.Marshal(preset)
		if err != nil {
			return err
		}
		batch.Put(key(place), data)
	}
	if err := r.database.Write(&batch); err != nil {
		return err
	}
	for place, preset := range changed {
		r.presets[place] = preset
	}
	return nil
}

// renamed are the names of kinds that presets were saved with, and what they are now.
var renamed = map[string]string{
	"amp":         "neural-amp-modeler",
	"cabinet":     "impulse-response",
	"space":       "impulse-response-reverb",
	"speaker":     "speaker-cabinet",
	"eq":          "graphic-equalizer",
	"parametric":  "parametric-equalizer",
	"filterdelay": "filter-delay",
	"lofi":        "low-fidelity-delay",
	"lofi-reverb": "low-fidelity-reverb",
	"multitap":    "multi-tap",
	"pingpong":    "ping-pong",
	"octafuzz":    "octave-fuzz",
	"fet":         "transistor-compressor",
	"opto":        "optical-compressor",
	"multiband":   "multi-band-compressor",
	"gate":        "noise-gate",
	"autowah":     "auto-wah",
	"talkbox":     "talk-box",
	"wavesynth":   "wave-synthesizer",
	"synth":       "synthesizer",
	"polyoctave":  "polyphonic-octave",
}

func (r *Rig) readPresets() error {
	for k := range r.database.Keys("preset/") {
		var place int
		if _, err := fmt.Sscanf(k, "preset/%d", &place); err != nil || place >= places {
			continue
		}
		data, err := r.database.Get(k)
		if err != nil {
			return err
		}
		preset := &proto.Preset{}
		if err := protobuf.Unmarshal(data, preset); err != nil {
			return err
		}
		for _, block := range preset.Chain {
			block.Kind = cmp.Or(renamed[block.Kind], block.Kind)
		}
		renew(preset)
		r.presets[place] = preset
	}
	return nil
}
