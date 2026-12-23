//go:build tamago

package main

import (
	"log"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy"
	"github.com/jeonghyeon-net/stompi/firmware/internal/clock"
	"github.com/jeonghyeon-net/stompi/firmware/internal/debug"
	"github.com/jeonghyeon-net/stompi/firmware/internal/identity"
	"github.com/jeonghyeon-net/stompi/firmware/internal/rig"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/storage"
	"github.com/jeonghyeon-net/stompi/firmware/internal/tuner"
	"github.com/jeonghyeon-net/stompi/firmware/internal/update"
	"github.com/jeonghyeon-net/stompi/firmware/internal/usb-controllers"
	"github.com/jeonghyeon-net/stompi/firmware/internal/wifi"
)

// start brings up what needs the card: first the preset, so that the pedal
// plays, then the Wi-Fi, the phones, the controllers and the updates.
func start(sound *sound.Sound, rig *rig.Rig, debug *debug.Debug, bluetooth *bluetooth_low_energy.Bluetooth, tuner *tuner.Tuner) error {
	card, database, err := open()
	if err != nil {
		return err
	}
	identity, err := identity.New(database, serial())
	if err != nil {
		return err
	}
	log.Printf("identity: %s, %s", identity.Get().Id, identity.Get().Name)
	sound.Start(database)
	tuner.Start(database)
	wifi, update := wifi.New(database), update.New(version, card.Boot, database)
	if err := rig.Start(database, card.Files()); err != nil {
		log.Print("rig: ", err) // the pedal still plays, and can be mended
	}
	opened := make(chan error, 1)
	go func() { opened <- wifi.Open(card.Boot) }()
	rig.Radio = bluetooth
	if err := bluetooth.Start(database, identity, services(identity, sound, rig, wifi, update, debug, tuner), rig); err != nil {
		return err
	}
	offline := <-opened
	if err := update.Keep(); err != nil {
		return err
	}
	log.Print("ready")
	go func() { log.Print("usb: ", usb_controllers.Run(rig)) }()
	go func() {
		if err := spread(card, rig); err != nil {
			log.Print("storage: ", err)
		}
	}()
	if offline != nil {
		return offline
	}
	link, err := wifi.Online(identity.Hostname())
	if err != nil {
		return err
	}
	go clock.Set(link)
	return update.Daily(link, sound.Silence)
}

// spread gives the tones the whole card. It waits until the program is kept,
// since an older one would not find them there.
func spread(card *storage.Storage, tones *rig.Rig) error {
	if err := card.Grow(); err != nil {
		return err
	}
	return tones.ChangeCard(func(use func(rig.Card)) error {
		return card.Move(func(files storage.Files) { use(files) })
	})
}

// serial is the number that the board got in the factory, or without one the
// address of its network.
func serial() (number uint64) {
	const boardSerial, boardAddress = 0x10004, 0x10003 // questions to the firmware of the Pi
	for _, question := range []uint32{boardSerial, boardAddress} {
		if answer := board.Firmware(question, 0, 0); len(answer) == 2 && number == 0 {
			number = uint64(answer[1])<<32 | uint64(answer[0])
		}
	}
	return number
}
