//go:build tamago

// Package wifi puts the pedal into the Wi-Fi the phone chose.
package wifi

import (
	"io/fs"

	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/wifi"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
)

type Wifi struct {
	database *kv.DB
	radio    *wifi.Device
	state    *service.State[*proto.WifiState]
}

func New(database *kv.DB) *Wifi {
	return &Wifi{database: database, state: service.NewState(&proto.WifiState{})}
}

// Open starts the chip with its firmware from the card.
func (w *Wifi) Open(card fs.FS) error {
	var files [3][]byte
	for i, name := range []string{"cyfmac43455-sdio-standard.bin", "brcmfmac43455-sdio.txt", "cyfmac43455-sdio.clm_blob"} {
		var err error
		if files[i], err = fs.ReadFile(card, "wifi/"+name); err != nil {
			return err
		}
	}
	radio, err := wifi.Open(wifi.Config{Firmware: files[0], NVRAM: files[1], CLM: files[2]})
	if err != nil {
		return err
	}
	w.radio = radio
	return nil
}
