//go:build tamago

package wifi

import (
	"io/fs"
	"log"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/network"
	"github.com/jeonghyeon-net/go-raspi5/wifi"
)

// Open starts the chip with its firmware from the card.
func (w *Wifi) Open(card fs.FS) error {
	var files [3][]byte
	for i, name := range []string{"cyfmac43455-sdio-standard.bin", "brcmfmac43455-sdio.txt", "cyfmac43455-sdio.clm_blob"} {
		var err error
		if files[i], err = fs.ReadFile(card, "wifi/"+name); err != nil {
			return err
		}
	}
	device, err := wifi.Open(wifi.Config{Firmware: files[0], NVRAM: files[1], CLM: files[2]})
	if err != nil {
		return err
	}
	var radio radio = device
	w.radio.Store(&radio)
	return nil
}

// heard is a device of which the pedal hears too whether it is in a network.
type heard struct {
	*wifi.Device
	links chan bool
}

func (h heard) Link() <-chan bool { return h.links }

// Online starts the network and keeps the pedal in the Wi-Fi it knows. The router
// calls the pedal hostname.
func (w *Wifi) Online(hostname string) (*network.Interface, error) {
	device := (*w.radio.Load()).(*wifi.Device)
	links := make(chan bool)
	link, err := network.Start(heard{device, links}, network.Config{Hostname: hostname})
	if err != nil {
		return nil, err
	}
	go func() {
		for up := range device.Link() {
			w.link(up)
			links <- up
		}
		close(links)
	}()
	go func() {
		for {
			if err := w.rejoin(); err != nil {
				log.Print("wifi: ", err)
			}
			select {
			case <-w.again:
			case <-time.After(time.Minute):
			}
		}
	}()
	return link, nil
}
