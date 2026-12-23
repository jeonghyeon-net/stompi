//go:build tamago

package wifi

import (
	"context"
	"log"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/network"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	protobuf "google.golang.org/protobuf/proto"
)

// Online starts the network and keeps the pedal in the Wi-Fi it knows. The router
// calls the pedal hostname.
func (w *Wifi) Online(hostname string) (*network.Interface, error) {
	link, err := network.Start(w.radio, network.Config{Hostname: hostname})
	if err != nil {
		return nil, err
	}
	go func() {
		for ; ; time.Sleep(time.Minute) {
			if err := w.rejoin(); err != nil {
				log.Print(err)
			}
		}
	}()
	return link, nil
}

func (w *Wifi) rejoin() error {
	data, err := w.database.Get("wifi")
	if err != nil || w.state.Get().Name != "" {
		return nil // none known, or in it
	}
	var joinRequest proto.JoinRequest
	if err := protobuf.Unmarshal(data, &joinRequest); err != nil {
		return err
	}
	_, err = w.Join(context.Background(), &joinRequest)
	return err
}
