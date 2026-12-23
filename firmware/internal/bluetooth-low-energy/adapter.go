//go:build tamago

package bluetooth_low_energy

import (
	"context"

	"github.com/jeonghyeon-net/go-raspi5/bluetooth"
)

// chip is the radio of the pedal.
type chip struct{ adapter *bluetooth.Adapter }

func (c chip) scan(context context.Context, seen func(bluetooth.ScanResult)) error {
	return c.adapter.Scan(context, seen)
}

func (c chip) connect(context context.Context, to bluetooth.Address, receive func([]byte)) (link, error) {
	device, err := c.adapter.Connect(context, to)
	if err != nil {
		return nil, err
	}
	characteristic, err := device.Characteristic(midiService, midiIO)
	if err == nil {
		err = characteristic.Subscribe(receive)
	}
	if err != nil {
		_ = device.Close()
		return nil, err
	}
	return connected{device}, nil
}

// connected is a controller at the other end.
type connected struct{ *bluetooth.Device }

func (c connected) name() string {
	characteristic, err := c.Characteristic(bluetooth.UUID16(0x1800), bluetooth.UUID16(0x2a00)) // generic access
	if err != nil {
		return ""
	}
	name, _ := characteristic.Read()
	return string(name)
}
