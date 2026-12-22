//go:build tamago

package main

import (
	"log"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy"
	"github.com/jeonghyeon-net/stompi/firmware/internal/debug"
	"github.com/jeonghyeon-net/stompi/firmware/internal/rig"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/tuner"
	"github.com/jeonghyeon-net/stompi/firmware/internal/update"
	"github.com/jeonghyeon-net/stompi/firmware/internal/wifi"
)

// start brings up what needs the card: first the preset, so that the pedal
// plays, then the Wi-Fi, the phones, the controller and the updates.
func start(s *sound.Sound, r *rig.Rig, d *debug.Debug, b *bluetooth_low_energy.Bluetooth, t *tuner.Tuner) error {
	card, db, err := storage()
	if err != nil {
		return err
	}
	s.Start(db)
	w, u := wifi.New(db), update.New(version, card, db)
	if err := r.Start(db, files{card}); err != nil {
		log.Print("rig: ", err) // the pedal still plays, and can be mended
	}
	offline := w.Open(card)
	if err := b.Start(db, services(s, r, w, u, d, t), r.Receive); err != nil {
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
	return u.Daily(link, s.Silence)
}
