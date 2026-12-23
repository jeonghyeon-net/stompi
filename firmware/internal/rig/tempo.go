package rig

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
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
	if request.Tempo != request.Tempo {
		return service.Answer(errors.New("the tempo is not a number"))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tempo(request.Tempo)
	return service.Answer(nil)
}

// tempo sets the tempo, which delays and modulations follow.
func (r *Rig) tempo(tempo float32) {
	tempo = inRange(tempo)
	r.engine.SetTempo(tempo)
	r.tell(func(state *proto.RigState) {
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

// beat is the MIDI clock that a controller sends, 24 ticks to a beat.
type beat struct {
	source string
	ticks  []time.Time
	tempo  float32

	at    int  // ticks since the start of the song
	known bool // because it was told
	plays bool
}

// hears takes the clock of the controller that began first. After a second without one it
// may be another.
func (c *beat) hears(source string, now time.Time) bool {
	if n := len(c.ticks); n > 0 && now.Sub(c.ticks[n-1]) >= time.Second {
		c.ticks = c.ticks[:0]
	}
	if len(c.ticks) == 0 && c.source != source {
		c.source, c.known, c.plays = source, false, false
	}
	return c.source == source
}

// song starts, stops or goes on with the song that a controller plays, or goes elsewhere in it.
func (r *Rig) song(source string, message midi.Message, now time.Time) {
	c := &r.beat
	if !c.hears(source, now) {
		return
	}
	switch message.Status {
	case 0xf2:
		c.at, c.known = 6*(int(message.Data[0])|int(message.Data[1])<<7), true
	case 0xfa:
		c.at, c.known, c.plays = 0, true, true
	case 0xfb:
		c.plays = true
	case 0xfc:
		c.plays = false
	}
	r.engine.Follow(0, now, 0)
}

// runs says whether the clock sets the tempo.
func (c *beat) runs(now time.Time) bool {
	return len(c.ticks) > 24 && now.Sub(c.ticks[len(c.ticks)-1]) < time.Second
}

// tick follows the clock of the controller that began first. The tempo is that of the last
// four beats together, as Bluetooth brings a tick up to 15 ms late, or of the last beat alone
// once that goes another way. It is not a change of the board, which has a tempo of its own.
func (r *Rig) tick(source string, now time.Time) {
	c := &r.beat
	if !c.hears(source, now) {
		return
	}
	c.ticks = append(c.ticks, now)
	place := c.at
	if c.plays {
		c.at++
	}
	if len(c.ticks)%24 != 1 || len(c.ticks) == 1 {
		return
	}
	last, all := pace(c.ticks[len(c.ticks)-25:]), pace(c.ticks)
	if change := last/all - 1; change > 0.06 || change < -0.06 {
		c.ticks, all = c.ticks[len(c.ticks)-25:], last
	} else if len(c.ticks) > 4*24 {
		c.ticks = c.ticks[24:]
	}
	if c.plays && c.known {
		r.engine.Follow(float64(place)/24, line(c.ticks, all), time.Duration(24*all*float64(time.Second)))
	}
	c.tempo = inRange(float32(math.Round(600/(24*all)) / 10))
	if d := c.tempo - r.state.Get().Tempo; d > 0.15 || d < -0.15 {
		r.engine.SetTempo(c.tempo)
		r.tell(func(state *proto.RigState) { state.Tempo = c.tempo })
	}
}

// pace is the time between ticks in seconds, by the straight line that is nearest to all.
func pace(ticks []time.Time) float64 {
	var above, below float64
	for i, tick := range ticks {
		from := float64(i) - float64(len(ticks)-1)/2
		above += from * tick.Sub(ticks[0]).Seconds()
		below += from * from
	}
	return above / below
}

// line is when the last tick was due by that line.
func line(ticks []time.Time, pace float64) time.Time {
	var sum float64
	for _, tick := range ticks {
		sum += tick.Sub(ticks[0]).Seconds()
	}
	last := sum/float64(len(ticks)) + pace*float64(len(ticks)-1)/2
	return ticks[0].Add(time.Duration(last * float64(time.Second)))
}
