package rig

import (
	"testing"
	"time"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
)

// An expression pedal that nobody taught may tell its position with two numbers.
func TestFinePositions(t *testing.T) {
	rig, _, _ := board(t, "overdrive")
	last := float32(2)
	for _, value := range []byte{127, 100, 80, 60, 40} {
		coarse := message(controlChange, 11, value)
		rig.obey(coarse)
		there := volume(rig)
		if there >= last {
			t.Errorf("at %d the volume is %v, after %v", value, there, last)
		}
		last = there
		for _, finer := range []byte{127 - value, 30} {
			fine := message(controlChange, 43, finer)
			fine.at = coarse.at.Add(2 * time.Millisecond)
			if rig.obey(fine); volume(rig) != there {
				t.Errorf("the finer position %d moves the volume from %v to %v", finer, there, volume(rig))
			}
		}
	}
}

// What an instrument sends beside its programs moves nothing.
func TestBanksAndModesAreNoFeet(t *testing.T) {
	check := check(t)
	rig, _, pedal := board(t, "overdrive")
	check(rig.Do(t.Context(), target(proto.Target_SET_MODE, int(proto.Mode_STOMP))))
	before := volume(rig)
	for _, number := range []byte{0, 32, 6, 38, 98, 99, 100, 101, 120, 121, 123, 127} {
		for _, value := range []byte{127, 40, 3, 0, 127} {
			rig.obey(message(controlChange, number, value))
		}
		if volume(rig) != before || pedal.Bypassed() {
			t.Errorf("control change %d: volume %v, bypassed %v", number, volume(rig), pedal.Bypassed())
		}
	}
}
