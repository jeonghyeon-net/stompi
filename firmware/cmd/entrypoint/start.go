//go:build tamago

package main

import (
	"log"

	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy"
	"github.com/jeonghyeon-net/stompi/firmware/internal/debug"
	"github.com/jeonghyeon-net/stompi/firmware/internal/rig"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/storage"
	"github.com/jeonghyeon-net/stompi/firmware/internal/tuner"
	"github.com/jeonghyeon-net/stompi/firmware/internal/update"
	"github.com/jeonghyeon-net/stompi/firmware/internal/wifi"
)

// start brings up what needs the card: first the preset, so that the pedal
// plays, then the Wi-Fi, the phones, the controller and the updates.
func start(s *sound.Sound, r *rig.Rig, d *debug.Debug, b *bluetooth_low_energy.Bluetooth, t *tuner.Tuner) error {
	card, db, err := open()
	if err != nil {
		return err
	}
	s.Start(db)
	w, u := wifi.New(db), update.New(version, card.Boot, db)
	if err := r.Start(db, card.Files()); err != nil {
		log.Print("rig: ", err) // the pedal still plays, and can be mended
	}
	offline := w.Open(card.Boot)
	if err := b.Start(db, services(s, r, w, u, d, t), r.Receive); err != nil {
		return err
	}
	if err := u.Keep(); err != nil {
		return err
	}
	log.Print("ready")
	go func() {
		if err := spread(card, r); err != nil {
			log.Print("storage: ", err)
		}
	}()
	if offline != nil {
		return offline
	}
	link, err := w.Online()
	if err != nil {
		return err
	}
	return u.Daily(link, s.Silence)
}

// spread gives the tones the whole card. It waits until the program is kept,
// since an older one would not find them there.
func spread(card *storage.Storage, r *rig.Rig) error {
	if err := card.Grow(); err != nil {
		return err
	}
	return r.ChangeCard(func(use func(rig.Card)) error {
		return card.Move(func(files storage.Files) { use(files) })
	})
}
