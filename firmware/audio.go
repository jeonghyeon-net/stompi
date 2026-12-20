//go:build tamago

package main

import (
	"github.com/jeonghyeon-net/go-raspi5/gpio"
	"github.com/jeonghyeon-net/go-raspi5/i2s"
)

// play sends the guitar through the Pisound to the amp.
func (p *pedal) play() error {
	// The converter reads its sample rate, 48 kHz, when it leaves the reset.
	const reset, osr0, osr1, osr2 = 12, 13, 26, 16
	for _, pin := range []struct {
		number int
		high   bool
	}{{reset, false}, {osr0, true}, {osr1, false}, {osr2, false}, {reset, true}} {
		g, err := gpio.Open(pin.number)
		if err != nil {
			return err
		}
		g.Set(pin.high)
		g.Output()
	}
	s, err := i2s.Open(i2s.Config{Slave: true})
	if err != nil {
		return err
	}
	block := make([]int32, 2*64)
	for {
		if err := s.Read(block); err != nil {
			return err
		}
		for i := 0; i < len(block); i += 2 {
			block[i+1] = block[i] // a guitar cable has the left channel only
		}
		if err := s.Write(block); err != nil {
			return err
		}
		p.dropouts.Store(s.Overruns() + s.Underruns())
	}
}
