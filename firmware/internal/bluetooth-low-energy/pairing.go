//go:build tamago

package bluetooth_low_energy

import "time"

// Pair lets a new phone and a new controller in for a minute, from the last time on.
func (b *Bluetooth) Pair() {
	last := b.pairs.Add(1)
	b.newPhone.Store(true)
	b.newController.Store(true)
	time.AfterFunc(time.Minute, func() {
		if b.pairs.Load() == last {
			b.newPhone.Store(false)
			b.newController.Store(false)
		}
	})
}

func (b *Bluetooth) Pairing() bool { return b.newPhone.Load() || b.newController.Load() }
