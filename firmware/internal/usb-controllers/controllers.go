// Package usb_controllers listens to the MIDI controllers in the USB ports of the Pi, also
// behind hubs, that come and go while the pedal plays.
package usb_controllers

import (
	"cmp"
	"fmt"
	"log"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/usb"
	ports "github.com/jeonghyeon-net/go-raspi5/usb/midi"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
)

// Rig is what the controllers are for.
type Rig interface {
	Present(controller *proto.Controller)
	Absent(id string)
	Receive(source string, message midi.Message)
}

// serve takes the devices as they are plugged in.
func serve(devices <-chan *usb.Device, rig Rig) {
	for device := range devices {
		if device.Err != nil {
			log.Printf("usb: %v: %v", device, device.Err)
		}
		for i, function := range device.Functions {
			if port, ok := function.(*ports.Port); ok {
				log.Printf("usb: %v", device)
				go listen(port, device.Gone(), &proto.Controller{Id: fmt.Sprintf("usb %s %d", device.Path, i), Input: proto.Controller_USB,
					Name: cmp.Or(device.Name, device.Manufacturer, "USB controller"), Connected: true}, rig)
			}
		}
	}
}

// receiver is the MIDI port of a device.
type receiver interface {
	Receive() (cable int, message []byte, err error)
}

// patience is how often a device may fail in a row.
const patience = 20

// listen passes on what a controller sends until it is unplugged.
func listen(port receiver, gone <-chan struct{}, controller *proto.Controller, rig Rig) {
	rig.Present(controller)
	defer rig.Absent(controller.Id)
	var parser midi.Parser
	for failures := 0; failures < patience; {
		_, data, err := port.Receive()
		if err != nil {
			failures++
			select {
			case <-gone:
				return
			case <-time.After(50 * time.Millisecond):
			}
			if failures == patience {
				log.Printf("usb: %s: %v", controller.Name, err)
			}
			continue
		}
		failures = 0
		for _, value := range data {
			if message, ok := parser.Feed(value); ok {
				rig.Receive(controller.Id, message)
			}
		}
	}
}
