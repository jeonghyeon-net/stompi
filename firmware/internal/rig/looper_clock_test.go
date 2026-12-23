package rig

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// drummer is a machine that plays a song and sends its clock, in packets as Bluetooth does.
type drummer struct {
	*gig
	tempo  float64
	packet time.Duration
	beat   float64 // of the song, now
	sent   int
}

// until plays up to a beat of the song.
func (d *drummer) until(beat float64) {
	for d.beat < beat {
		d.beat += effect.Frames * d.tempo / 60 / effect.Rate
		for ; float64(d.sent) <= d.beat*24; d.sent++ {
			at := d.now
			if d.packet > 0 {
				at = at.Truncate(d.packet).Add(d.packet)
			}
			d.obey(arrival{source: "drums", message: midi.Message{Status: 0xf8}, at: at})
		}
		d.pass(float64(effect.Frames)/effect.Rate, func(int) float64 { return 0 })
	}
}

// late is how long after the nearest beat of the song a beat of the loop comes, in milliseconds.
func (d *drummer) late() float64 {
	state := d.engine.Looper.State()
	if state.Beat == 0 {
		d.Fatalf("a loop without beats: %+v", state)
	}
	off := d.beat - float64(state.Position)/float64(state.Beat)
	return (off - math.Round(off)) * 60000 / d.tempo
}

// With a clock the count-in ends where a bar of the song begins, whenever the foot came, and
// the loop stays with the song, though its tempo is never quite what was thought.
func TestLooperFollowsTheClock(t *testing.T) {
	for _, way := range []struct {
		tempo       float64
		packet      time.Duration
		early, late float64 // ms
	}{{123.4, 0, 7, 7}, {87.65, 0, 7, 7}, {123.4, 15 * time.Millisecond, 7, 22}} {
		d := &drummer{gig: play(t, "level"), tempo: way.tempo, packet: way.packet}
		d.like(func(settings *proto.LooperSettings) {
			settings.Start, settings.Count, settings.Bars, settings.Beats = proto.LooperSettings_COUNTED, 1, 2, 4
		})
		d.obey(arrival{source: "drums", message: midi.Message{Status: 0xfa}, at: d.now})
		inTime := func(when string) {
			t.Helper()
			if late := d.late(); late > way.late || late < -way.early {
				t.Errorf("%v by %v, %s: %.1f ms late", way.tempo, way.packet, when, late)
			}
		}
		d.until(9.4)
		press := func(action proto.Target_Action) {
			if _, err := d.Do(context.Background(), target(action, 0)); err != nil {
				t.Fatal(err)
			}
		}
		press(proto.Target_LOOP)
		for d.engine.Looper.State().Mode != effect.LooperRecording {
			d.until(d.beat + 0.01)
		}
		if d.beat < 15.9 || d.beat > 16.1 {
			t.Fatalf("%v: it records from beat %v", way.tempo, d.beat)
		}
		d.until(25)
		inTime("the first time")
		d.tempo *= 1.002
		for round := range 20 {
			d.until(33 + 8*float64(round))
			inTime("later")
		}
		press(proto.Target_LOOP_PLAY)
		d.until(d.beat + 3.2)
		press(proto.Target_LOOP_PLAY)
		d.until(d.beat + 0.5)
		inTime("started a little late")
		jumps := d.engine.Looper.State().Jumps
		d.tempo *= 1.1
		d.until(d.beat + 40)
		if now := d.engine.Looper.State().Jumps; now != jumps {
			t.Errorf("a song of another tempo tore the loop %d times", now-jumps)
		}
	}
}
