//go:build tamago

package main

import (
	"log"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy"
	"github.com/jeonghyeon-net/stompi/firmware/internal/debug"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/update"
	"github.com/jeonghyeon-net/stompi/firmware/internal/wifi"
)

// start brings up what needs the card: the phones, the controller, the Wi-Fi
// and the updates.
func start(s *sound.Sound, d *debug.Debug, b *bluetooth_low_energy.Bluetooth) error {
	card, db, err := storage()
	if err != nil {
		return err
	}
	w, u := wifi.New(db), update.New(version, card, db)
	offline := w.Open(card)
	if err := b.Start(db, services(s, w, u, d), s.Receive); err != nil {
		return err
	}
	if err := u.Keep(); err != nil {
		return err
	}
	log.Print("ready")
	if offline != nil {
		return offline
	}
	link, err := w.Online()
	if err != nil {
		return err
	}
	return u.Daily(link)
}
