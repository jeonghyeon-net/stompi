package bluetooth_low_energy

import (
	"encoding/hex"
	"slices"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
)

// service is what phones look for.
var service = bluetooth.MustUUID("5f7a0001-8d4e-4b0f-9c57-73746f6d7069")

// advertisement is what the pedal tells everyone around it.
type advertisement struct {
	id, name string
	taken    bool // a phone uses it, so no other one can connect
}

// packets returns the advertisement and the answer to a phone that asks for more,
// of 31 bytes at most each: fields of a length, a type and data. The number of the
// company is the one for those without a number, control/lib/pedals.dart reads what
// follows it: the identity, and whether the pedal is taken.
func (a advertisement) packets() (first, answer []byte, err error) {
	const flags, services, name, company = 0x01, 0x07, 0x09, 0xff
	field := func(kind byte, data ...byte) []byte { return append([]byte{byte(len(data) + 1), kind}, data...) }
	id, err := hex.DecodeString(a.id)
	if err != nil {
		return nil, nil, err
	}
	taken := byte(0)
	if a.taken {
		taken = 1
	}
	uuid := service.BytesLittleEndian()
	first = slices.Concat(field(flags, 0x06), field(services, uuid[:]...),
		field(company, slices.Concat([]byte{0xff, 0xff}, id, []byte{taken})...))
	return first, field(name, []byte(a.name)...), nil
}
