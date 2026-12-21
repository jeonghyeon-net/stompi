//go:build tamago

// Package panel looks after the button and the light. A short press switches
// the bypass, a long one lets a new phone in.
package panel

import (
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/gpio"
	"github.com/jeonghyeon-net/stompi/firmware/internal/phone"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
)

// Watchdog restarts the pedal when the panel stops.
const Watchdog = 10 * time.Second

const (
	tick = 10 * time.Millisecond
	hold = 100 // ticks
)

func Run(s *sound.Sound, p *phone.Phone) error {
	button, err := gpio.Open(17)
	if err != nil {
		return err
	}
	button.Input(gpio.PullUp)
	for n, held := 0, 0; ; n++ {
		if !button.Get() {
			if held++; held == hold {
				p.Pair()
			}
		} else {
			if held > 1 && held < hold {
				s.Switch()
			}
			held = 0
		}
		if p.Pairing() {
			board.ACTLED(n/10%2 == 0)
		} else {
			board.ACTLED(!s.Bypassed())
		}
		board.Watchdog(Watchdog)
		time.Sleep(tick)
	}
}
