package rig

import (
	"context"
	"math"
	"slices"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	"google.golang.org/protobuf/types/known/emptypb"
)

// The tempo stays between these, in beats a minute.
const slowest, fastest = 40, 300

// Tap counts a tap of the tempo. The second tap already sets it; then the
// last four beats count, but only those within a fifth of their median, and
// a beat far from the others starts again from it. A pause of 2 s also
// starts again, and taps closer than 50 ms are a bouncing switch.
func (r *Rig) Tap(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tap(time.Now())
	return service.Answer(nil)
}

func (r *Rig) tap(now time.Time) {
	if count := len(r.taps); count > 0 {
		beat := now.Sub(r.taps[count-1])
		switch {
		case beat < 50*time.Millisecond:
			return
		case beat > 2*time.Second:
			r.taps = r.taps[:0]
		case count >= 3 && !near(beat, median(r.taps)):
			r.taps = r.taps[count-1:]
		}
	}
	r.taps = append(r.taps, now)
	if len(r.taps) > 5 {
		r.taps = r.taps[1:]
	}
	if len(r.taps) < 2 {
		return
	}
	m := median(r.taps)
	var sum time.Duration
	var count int
	for i := 1; i < len(r.taps); i++ {
		if beat := r.taps[i].Sub(r.taps[i-1]); near(beat, m) {
			sum += beat
			count++
		}
	}
	r.tempo(float32(time.Minute) / float32(sum/time.Duration(count)))
}

// median returns the median beat between taps.
func median(taps []time.Time) time.Duration {
	beats := make([]time.Duration, len(taps)-1)
	for i := range beats {
		beats[i] = taps[i+1].Sub(taps[i])
	}
	slices.Sort(beats)
	return beats[len(beats)/2]
}

func near(beat, to time.Duration) bool { return beat*5 >= to*4 && beat*5 <= to*6 }

func (r *Rig) SetTempo(_ context.Context, request *proto.SetTempoRequest) (*emptypb.Empty, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tempo(request.Tempo)
	return service.Answer(nil)
}

// tempo sets the tempo, which delays and modulations follow.
func (r *Rig) tempo(tempo float32) {
	tempo = inRange(tempo)
	r.engine.SetTempo(tempo)
	r.state.Change(func(state *proto.RigState) {
		state.Changed = state.Changed || state.Tempo != tempo
		state.Tempo = tempo
	})
}

func inRange(tempo float32) float32 {
	if tempo == 0 {
		tempo = 120 // presets from before the tempo
	}
	return float32(math.Round(float64(min(max(tempo, slowest), fastest))*100) / 100)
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
	tempo := float32(time.Minute) / float32(r.ticks[24-1].Sub(r.ticks[0])*24/23)
	if d := tempo - r.state.Get().Tempo; d > 0.5 || d < -0.5 {
		r.tempo(tempo)
	}
}
