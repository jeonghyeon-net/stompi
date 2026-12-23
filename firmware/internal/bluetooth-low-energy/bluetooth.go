//go:build tamago

// Package bluetooth_low_energy lets the phones the pedal knows call it, and
// connects to MIDI controllers with foot switches.
package bluetooth_low_energy

import (
	"net/http"
	"sync"
	"sync/atomic"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/stompi/firmware/internal/identity"
)

type Bluetooth struct {
	adapter  *bluetooth.Adapter
	database *kv.DB
	identity *identity.Identity
	*controllers
	trusted sync.Map // the secrets of phones that were looked up in the database
	// set by Pair, for a minute or until one is learned
	newPhone, newController atomic.Bool
	pairs                   atomic.Uint32 // how often the pedal began to pair
}

func New() *Bluetooth { return &Bluetooth{} }

// Start answers the phones with handler and passes what the controllers send to the
// rig. The database holds the phones and the controllers it knows.
func (b *Bluetooth) Start(database *kv.DB, identity *identity.Identity, handler http.Handler, rig Rig) error {
	b.database, b.identity = database, identity
	// A phone that was connected remembers this name, which cannot change while the
	// pedal runs. The one that the user gave is only in what the pedal advertises.
	adapter, err := bluetooth.Open(bluetooth.Config{Name: "StomPi"})
	if err != nil {
		return err
	}
	b.adapter = adapter
	b.controllers = newControllers(antenna{adapter}, database, rig, &b.newController)
	if err := b.phones(handler); err != nil {
		return err
	}
	go b.run()
	return nil
}
