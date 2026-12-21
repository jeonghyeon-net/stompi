package rig

import (
	"context"
	"math"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	"google.golang.org/protobuf/types/known/emptypb"
)

// The tempo stays between these, in beats a minute.
const slowest, fastest = 40, 300

// Tap counts a tap of the tempo: the tempo is the mean of the last taps, and
// a pause of 2 s starts again.
func (r *Rig) Tap(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tap(time.Now())
	return service.Answer(nil)
}

func (r *Rig) tap(now time.Time) {
	if n := len(r.taps); n > 0 && now.Sub(r.taps[n-1]) > 2*time.Second {
		r.taps = r.taps[:0]
	}
	r.taps = append(r.taps, now)
	if len(r.taps) > 5 {
		r.taps = r.taps[1:]
	}
	if n := len(r.taps); n >= 2 {
		beat := r.taps[n-1].Sub(r.taps[0]) / time.Duration(n-1)
		r.tempo(float32(time.Minute) / float32(beat))
	}
}

func (r *Rig) SetTempo(_ context.Context, q *proto.SetTempoRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tempo(q.Tempo)
	return service.Answer(nil)
}

// tempo sets the tempo, which delays and modulations follow.
func (r *Rig) tempo(bpm float32) {
	if bpm == 0 {
		bpm = 120 // presets from before the tempo
	}
	bpm = float32(math.Round(float64(min(max(bpm, slowest), fastest))*100) / 100)
	r.engine.SetTempo(bpm)
	r.state.Change(func(n *proto.RigState) {
		n.Changed = n.Changed || n.Tempo != bpm
		n.Tempo = bpm
	})
}

// tick counts a MIDI clock, 24 to a beat: the tempo follows the last beat.
func (r *Rig) tick(now time.Time) {
	if n := len(r.ticks); n > 0 && now.Sub(r.ticks[n-1]) > time.Second {
		r.ticks = r.ticks[:0]
	}
	r.ticks = append(r.ticks, now)
	if len(r.ticks) <= 24 {
		return
	}
	r.ticks = r.ticks[1:]
	bpm := float32(time.Minute) / float32(r.ticks[24-1].Sub(r.ticks[0])*24/23)
	if d := bpm - r.state.Get().Tempo; d > 0.5 || d < -0.5 {
		r.tempo(bpm)
	}
}
