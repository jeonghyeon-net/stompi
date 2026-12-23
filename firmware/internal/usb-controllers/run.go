//go:build tamago

package usb_controllers

import "github.com/jeonghyeon-net/go-raspi5/usb"

// Run turns the ports on and passes what the controllers send to the rig.
func Run(rig Rig) error {
	devices, err := usb.Open()
	if err != nil {
		return err
	}
	serve(devices, rig)
	return nil
}
