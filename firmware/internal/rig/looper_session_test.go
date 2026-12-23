package rig

import (
	"context"
	"math"
	"testing"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
)

// riff is a plucked note on each beat at 120 beats a minute, from a frame on, a little
// louder on the one. Every bar begins on another string.
func riff(from int, pitch, level float64) func(int) float64 {
	const beat = effect.Rate / 2
	return func(frame int) float64 {
		at := frame - from
		if at < 0 {
			return 0
		}
		age, number := float64(at%beat)/effect.Rate, at/beat
		loud := level * math.Exp(-6*age) * min(1, age*1000)
		if number%4 > 0 {
			loud *= 0.7
		}
		hertz := pitch * []float64{1, 1.5, 1.25, 2}[(number+number/4)%4]
		return loud * (math.Sin(2*math.Pi*hertz*age) + 0.4*math.Sin(4*math.Pi*hertz*age))
	}
}

func nothing(int) float64 { return 0 }

// closest finds where one sound is in another that begins some frames before it, and how much
// of it is something else, in dB.
func closest(sound, other []float64, before int) (at int, rest float64) {
	rest = math.Inf(1)
	for lag := range 2 * before {
		if lag+len(sound) > len(other) {
			break
		}
		var difference, all float64
		for i := 0; i < len(sound); i++ {
			difference += (sound[i] - other[lag+i]) * (sound[i] - other[lag+i])
			all += sound[i] * sound[i]
		}
		if off := 10 * math.Log10(difference/all+1e-12); off < rest {
			at, rest = lag-before, off
		}
	}
	return at, rest
}

// A player makes music with one switch, from the first count to the end, and never takes a
// hand off the guitar. The other one taps the phone once, and then has both hands free.
func TestLooperSession(t *testing.T) {
	const bar = 4 * effect.Rate / 2
	for _, way := range []string{"one foot switch", "one tap on the phone"} {
		t.Run(way, func(t *testing.T) {
			context, ok := context.Background(), check(t)
			g := play(t, "level", "looper")
			ok(g.Save(context, &proto.SaveRequest{Place: 0, Name: "Clean"}))
			ok(g.Save(context, &proto.SaveRequest{Place: 1, Name: "Lead"}))
			ok(g.Load(context, &proto.PresetRequest{Place: 0}))
			g.like(func(settings *proto.LooperSettings) {
				settings.Start, settings.Count, settings.Bars, settings.Beats = proto.LooperSettings_COUNTED, 1, 4, 4
			})
			g.pass(1, nothing)
			begin := g.frame
			tell := func(format string, more ...any) {
				t.Logf("%6.2f s  "+format, append([]any{float64(g.frame-begin) / effect.Rate}, more...)...)
			}
			phone := way != "one foot switch"
			press := func() { // the player goes on playing
				if phone {
					ok(g.Do(context, target(proto.Target_LOOP, 0)))
					return
				}
				g.send("usb", 0xb0, 110, 127)
			}
			release := func() {
				if !phone {
					g.send("usb", 0xb0, 110, 0)
				}
			}

			press()
			start := g.frame
			clicks := g.pass(0.1, nothing)
			release()
			tell("%s: %v", way, g.is("press", proto.LooperState_COUNTING).Mode)
			clicks = append(clicks, g.pass(1.9, nothing)...)
			for beat := range 4 {
				var loud float64
				for _, v := range clicks[beat*bar/4 : beat*bar/4+bar/16] {
					loud = max(loud, math.Abs(v))
				}
				if loud < 0.05 {
					t.Errorf("click %d is as loud as %.3f", beat+1, loud)
				}
			}
			tell("four clicks were heard, and now it is the one")
			one := start + bar
			first := riff(one, 110, 0.2)
			live := g.pass(8, first) // and no foot at all at the end
			tell("four bars were played, and nobody touches anything")
			again := g.pass(8, nothing)
			state := g.is("after four bars", proto.LooperState_PLAYING)
			if math.Abs(float64(state.Length)-8) > 1e-4 {
				t.Errorf("the loop is %v long", state.Length)
			}
			lag, rest := closest(live[4800:4800+bar], again[4800-400:], 400)
			if lag < -120 || lag > 0 || rest > -40 {
				t.Errorf("it comes back %d frames beside where it was, with %.0f dB of something else", lag, rest)
			}
			tell("it closed by itself after %.4f s: %v. It repeats what was played, %.1f ms off, with %.0f dB of anything else", state.Length, state.Mode, float64(lag)/effect.Rate*1000, rest)

			second := riff(one+16*effect.Rate, 220, 0.1)
			if phone {
				g.like(func(settings *proto.LooperSettings) { settings.Overdub = proto.LooperSettings_PLAYED })
				g.pass(1, nothing)
				press()
				g.pass(2, nothing)
				if state := g.is("armed", proto.LooperState_PLAYING); !state.Waits {
					t.Error("it does not wait for the guitar")
				}
				tell("one more tap, two seconds before playing: it waits for the guitar")
				second = riff(one+20*effect.Rate, 220, 0.1)
				g.pass(1, nothing)
				g.pass(8, second)
			} else {
				press()
				g.pass(0.1, second)
				release()
				g.pass(7.9, second)
			}
			if state := g.is("overdub", proto.LooperState_OVERDUBBING); state.Layers != 1 {
				t.Errorf("overdub: %v", state)
			}
			tell("the second part was played over it: %v", g.loopState.Get().Mode)
			press()
			g.pass(0.1, nothing)
			release()
			g.pass(0.9, nothing)
			g.is("after the overdub", proto.LooperState_PLAYING)
			both := g.pass(8, nothing)
			tell("press: %v, as loud as %.2f", g.loopState.Get().Mode, g.loud[0])

			ok(g.Load(context, &proto.PresetRequest{Place: 1}))
			g.pass(8, nothing)
			later := g.pass(8, nothing)
			if _, rest := closest(both[:bar], later, 1); rest > -60 {
				t.Errorf("another preset changes the loop by %.0f dB", rest)
			}
			tell("another preset for the solo: the loop goes on as it was")
			g.pass(8, riff(g.frame, 440, 0.2))
			tell("a solo over it")

			if phone {
				ok(g.Do(context, target(proto.Target_LOOP_UNDO, 1)))
			} else {
				press()
				g.pass(1.1, nothing)
				release()
			}
			g.pass(8, nothing)
			if state := g.is("undone", proto.LooperState_PLAYING); state.Layers != 0 || state.Undone != 1 {
				t.Errorf("undone: %v", state)
			}
			tell("undo, for the foot by holding the switch for a second: the second part is gone, as loud as %.2f", g.loud[0])
			press()
			g.pass(0.1, nothing)
			release()
			g.pass(0.1, nothing)
			press()
			g.pass(0.1, nothing)
			release()
			g.pass(0.2, nothing)
			if g.pass(1, nothing); g.loud[0] > 1e-5 {
				t.Errorf("stopped, it is as loud as %.4f", g.loud[0])
			}
			g.is("the end", proto.LooperState_STOPPED)
			tell("pressed twice: silence")
			press()
			g.pass(0.1, nothing)
			release()
			g.pass(0.5, nothing)
			g.is("once more", proto.LooperState_PLAYING)
			tell("press: it plays again from the start")
			for range 2 {
				press()
				g.pass(0.1, nothing)
				release()
				g.pass(0.1, nothing)
			}
			g.pass(0.6, nothing)
			for range 2 {
				press()
				g.pass(0.1, nothing)
				release()
				g.pass(0.1, nothing)
			}
			g.is("cleared", proto.LooperState_EMPTY)
			tell("pressed twice, and twice again: stopped and cleared, ready for the next song")
		})
	}
}
