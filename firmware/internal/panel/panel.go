//go:build tamago

// Package panel looks after the button and the light. A short press switches
// the bypass, a long one lets a new phone or controller in.
package panel

import (
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy"
	"github.com/jeonghyeon-net/stompi/firmware/internal/pisound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
)

// Watchdog restarts the pedal when the panel stops.
const Watchdog = 10 * time.Second

const (
	tick = 10 * time.Millisecond
	hold = 100 // ticks
)

func Run(sound *sound.Sound, bluetooth *bluetooth_low_energy.Bluetooth) error {
	button, err := pisound.OpenButton()
	if err != nil {
		return err
	}
	for n, held := 0, 0; ; n++ {
		if button.Down() {
			if held++; held == hold {
				bluetooth.Pair()
			}
		} else {
			if held > 1 && held < hold {
				sound.Switch()
			}
			held = 0
		}
		if bluetooth.Pairing() {
			board.ACTLED(n/10%2 == 0)
		} else {
			board.ACTLED(!sound.Bypassed())
		}
		board.Watchdog(Watchdog)
		time.Sleep(tick)
	}
}
