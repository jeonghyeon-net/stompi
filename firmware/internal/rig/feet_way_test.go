package rig

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

func toVolume(from, to float32) *proto.Target {
	return &proto.Target{Action: proto.Target_VOLUME, From: from, To: to}
}

// The app sets the volume and never turns it to the other side as a switch does, whatever
// else may move it.
func TestVolumeOfTheApp(t *testing.T) {
	context := context.Background()
	slot := target(proto.Target_SWITCH, 3)
	for name, prepare := range map[string]func(*testing.T, *Rig){
		"alone": func(*testing.T, *Rig) {},
		"with a switch of the preset": func(t *testing.T, rig *Rig) {
			bind(t, rig, false, &proto.Binding{Slot: slot, Targets: []*proto.Target{toVolume(1, 0.6)}})
		},
		"with a switch everywhere": func(t *testing.T, rig *Rig) {
			bind(t, rig, true, &proto.Binding{Slot: slot, Targets: []*proto.Target{toVolume(0.8, 1)}})
		},
		"with a learned switch": func(t *testing.T, rig *Rig) {
			learned := &proto.Control{Triggers: []*proto.Trigger{{Channel: 1, Number: 50, Value: 127}}, Target: toVolume(0, 1), Press: proto.Control_REPEATS, Pressed: 127}
			check(t)(rig.Configure(context, &proto.Controls{Controls: []*proto.Control{learned}}))
		},
		"with a pedal at its heel": func(t *testing.T, rig *Rig) {
			for _, value := range []byte{127, 60, 0} {
				rig.obey(message(controlChange, 7, value))
			}
			if volume(rig) != 0 {
				t.Fatalf("the pedal leaves the volume at %v", volume(rig))
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			ok := check(t)
			rig, _, _ := board(t, "overdrive")
			ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
			prepare(t, rig)
			for _, before := range []float32{0, 0.6, 1} {
				ok(rig.Do(context, toVolume(0, before)))
				if state := rig.state.Get().Stage.Volume; volume(rig) != before || state != before {
					t.Errorf("asked for %v, it is %v, and the app sees %v", before, volume(rig), state)
				}
				for press := range 4 {
					ok(rig.Do(context, toVolume(0, 1)))
					if state := rig.state.Get().Stage.Volume; volume(rig) != 1 || state != 1 {
						t.Errorf("from %v, press %d leaves the volume at %v, and the app sees %v", before, press, volume(rig), state)
					}
				}
			}
			if stomp(rig, 3); name == "with a switch of the preset" {
				if volume(rig) != 0.6 {
					t.Errorf("the switch makes it %v", volume(rig))
				}
				for range 2 {
					if ok(rig.Do(context, toVolume(0, 1))); volume(rig) != 1 {
						t.Errorf("after the switch it is %v", volume(rig))
					}
				}
			}
			for _, wrong := range []float32{-1, 2} {
				if _, err := rig.Do(context, toVolume(0, wrong)); err == nil {
					t.Errorf("took the volume %v", wrong)
				}
			}
		})
	}
}

// What one controller taught leaves another alone that sends the same number on another
// channel, also when both are pressed at once.
func TestTwoChannels(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, _ := board(t, "overdrive", "delay", "chorus")
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	at := began
	send := func(channel, value byte, after time.Duration) {
		one := message(controlChange|channel-1, 20, value)
		at = at.Add(after)
		one.source, one.at = fmt.Sprint("controller ", channel), at
		rig.obey(one)
	}
	press := func(channel byte, want string) {
		t.Helper()
		send(channel, 127, time.Second)
		if send(channel, 0, time.Second); rig.stands() != want {
			t.Errorf("channel %d: %s, want %s", channel, rig.stands(), want)
		}
	}
	press(1, ".||")
	press(2, "|||")
	learned := &proto.Control{Triggers: []*proto.Trigger{{Channel: 1, Number: 20, Value: 127}, {Channel: 3, Number: 20, Value: 127}},
		Target: target(proto.Target_SWITCH, 2), Press: proto.Control_HOLDS, Pressed: 127}
	ok(rig.Configure(context, &proto.Controls{Controls: []*proto.Control{learned}}))
	press(1, "||.")
	press(2, ".|.")
	press(2, "||.")
	press(3, "||.") // it only comes with the first
	press(1, "|||")
	send(1, 127, time.Second)
	send(2, 127, 10*time.Millisecond)
	send(1, 0, 10*time.Millisecond)
	if send(2, 0, 10*time.Millisecond); rig.stands() != ".|." {
		t.Errorf("both at once: %s", rig.stands())
	}
	// taught for all channels, it is the same switch on each
	learned.Triggers = []*proto.Trigger{{Number: 20, Value: 127}}
	ok(rig.Configure(context, &proto.Controls{Controls: []*proto.Control{learned}}))
	press(2, ".||")
	press(1, ".|.")
}

// A note is a press however hard it is hit.
func TestSoftNotes(t *testing.T) {
	context := context.Background()
	for _, press := range []proto.Control_Press{proto.Control_HOLDS, proto.Control_REPEATS} {
		ok := check(t)
		rig, _, _ := board(t, "overdrive")
		ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
		note := func(velocity uint32) *proto.Control {
			return &proto.Control{Triggers: []*proto.Trigger{{Sort: proto.Trigger_NOTE, Channel: 1, Number: 36, Value: velocity}},
				Target: target(proto.Target_SWITCH, 0), Press: press, Pressed: velocity}
		}
		ok(rig.Configure(context, &proto.Controls{Controls: []*proto.Control{note(100), note(80)}}))
		if known := len(rig.controls.Controls); known != 1 {
			t.Errorf("%v: one note is %d switches", press, known)
		}
		for i, velocity := range []byte{100, 70, 45, 30, 1, 127} {
			rig.obey(message(noteOn, 36, velocity))
			if want := []string{".", "|"}[i%2]; rig.stands() != want {
				t.Errorf("%v at velocity %d: %s, want %s", press, velocity, rig.stands(), want)
			}
			off := message(0x80, 36, 64)
			if i%2 == 0 {
				off = message(noteOn, 36, 0)
			}
			before := rig.stands()
			if rig.obey(off); rig.stands() != before {
				t.Errorf("%v: letting go of the note is a press", press)
			}
		}
	}
	// two hits without a release are no switch that holds
	lesson, at := &lesson{}, time.Now()
	for i, velocity := range []uint32{100, 70} {
		lesson.hear(heard{"pad", trigger{proto.Trigger_NOTE, 1, 36, velocity}, at.Add(time.Duration(i) * 100 * time.Millisecond)})
	}
	if lesson.settle(); lesson.step != proto.Learning_DONE || lesson.control.Press != proto.Control_TURNS {
		t.Errorf("two hits are learned as %v", lesson.control)
	}
}

// Program changes reach every scene, also with four switches.
func TestProgramsAndScenes(t *testing.T) {
	context, ok := context.Background(), check(t)
	rig, _, _ := board(t, "level")
	scenes := func(count int) {
		request := &proto.SetScenesRequest{}
		for range count {
			request.Scenes = append(request.Scenes, &proto.SceneFrom{})
		}
		ok(rig.SetScenes(context, request))
	}
	ok(rig.Do(context, target(proto.Target_SET_MODE, int(proto.Mode_SCENE))))
	expect := func(program byte, want uint32) {
		t.Helper()
		if rig.obey(message(programChange, program)); rig.state.Get().Stage.Scene != want {
			t.Errorf("program %d chooses scene %d, want %d", program, rig.state.Get().Stage.Scene, want)
		}
	}
	scenes(8)
	for program := range byte(8) {
		expect(program, uint32(program))
	}
	expect(9, 1)
	expect(9, 1) // it does not go back
	scenes(6)
	expect(5, 5)
	expect(6, 2) // there is no seventh
	scenes(2)
	expect(5, 1)
	expect(4, 0)
	expect(7, 0) // the last switch has no scene
}
