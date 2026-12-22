//go:build tamago

package bluetooth_low_energy

import (
	"context"
	"log"
	"slices"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// A controller offers MIDI over Bluetooth LE, as the MIDI Association specifies.
var (
	midiService = bluetooth.MustUUID("03b80e5a-ede8-4b33-a751-6ce34ec4c700")
	midiIO      = bluetooth.MustUUID("7772e5db-3868-4112-a1a9-f2669d106bf3")
)

// controllers stays connected to the controller it knows, which may be
// switched off for a while, and learns a new one while pairing.
func (b *Bluetooth) controllers(receive func(midi.Message)) {
	for ; ; time.Sleep(5 * time.Second) {
		if err := b.controller(receive); err != nil {
			log.Print("controller: ", err)
		}
	}
}

func (b *Bluetooth) controller(receive func(midi.Message)) error {
	known, _ := b.database.Get("controller")
	if known == nil && !b.newController.Load() {
		return nil
	}
	lifetime, found := context.WithTimeout(context.Background(), 5*time.Second)
	defer found()
	var to bluetooth.Address
	err := b.adapter.Scan(lifetime, func(result bluetooth.ScanResult) {
		if to == (bluetooth.Address{}) && (result.Address.String() == string(known) ||
			result.Connectable && slices.Contains(result.Services, midiService) && b.newController.Load()) {
			to = result.Address
			found()
		}
	})
	if err != nil || to == (bluetooth.Address{}) {
		return err
	}
	lifetime, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	device, err := b.adapter.Connect(lifetime, to)
	if err != nil {
		return err
	}
	defer device.Close()
	characteristic, err := device.Characteristic(midiService, midiIO)
	if err != nil {
		return err
	}
	if err := characteristic.Subscribe((&packets{receive: receive}).read); err != nil {
		return err
	}
	if to.String() != string(known) {
		if err := b.database.Put("controller", []byte(to.String())); err != nil {
			return err
		}
		b.newController.Store(false)
	}
	log.Print("controller connected")
	<-device.Done()
	return device.Err()
}
