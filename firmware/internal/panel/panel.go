//go:build tamago

package panel

import (
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy"
	"github.com/jeonghyeon-net/stompi/firmware/internal/pisound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/rig"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
)

// Watchdog restarts the pedal when the panel stops.
const Watchdog = 10 * time.Second

func Run(sound *sound.Sound, rig *rig.Rig, bluetooth *bluetooth_low_energy.Bluetooth) error {
	pin, err := pisound.OpenButton()
	if err != nil {
		return err
	}
	button := button{push: rig.Push, bypass: sound.Switch, pair: bluetooth.Pair}
	for {
		now := time.Now()
		button.look(pin.Down(), now)
		if bluetooth.Pairing() {
			board.ACTLED(now.UnixMilli()/100%2 == 0)
		} else {
			board.ACTLED(!sound.Bypassed())
		}
		board.Watchdog(Watchdog)
		time.Sleep(tick)
	}
}
