//go:build tamago

package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/jeonghyeon-net/go-raspi5/network"
	"github.com/jeonghyeon-net/go-raspi5/wifi"
	"github.com/jeonghyeon-net/stompi/firmware/gen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// openWifi starts the Wi-Fi chip with its firmware from the card.
func (p *pedal) openWifi() error {
	var files [3][]byte
	for i, name := range []string{"cyfmac43455-sdio-standard.bin", "brcmfmac43455-sdio.txt", "cyfmac43455-sdio.clm_blob"} {
		var err error
		if files[i], err = fs.ReadFile(p.card, "wifi/"+name); err != nil {
			return err
		}
	}
	radio, err := wifi.Open(wifi.Config{Firmware: files[0], NVRAM: files[1], CLM: files[2]})
	if err != nil {
		return err
	}
	p.radio = radio
	return nil
}

func (p *pedal) ScanWifi(ctx context.Context, _ *emptypb.Empty) (*gen.ScanWifiResponse, error) {
	if p.radio == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the Wi-Fi chip does not work")
	}
	found, err := p.radio.Scan(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err.Error())
	}
	r := &gen.ScanWifiResponse{}
	for _, n := range found {
		if n.SSID != "" && !slices.Contains(r.Names, n.SSID) {
			r.Names = append(r.Names, n.SSID)
		}
	}
	return r, nil
}

func (p *pedal) JoinWifi(ctx context.Context, r *gen.JoinWifiRequest) (*emptypb.Empty, error) {
	if p.radio == nil {
		return answer(errors.New("the Wi-Fi chip does not work"))
	}
	p.change(func(s *gen.State) { s.Wifi = "" })
	if err := p.radio.Join(ctx, r.Name, r.Password); err != nil {
		return answer(err)
	}
	p.change(func(s *gen.State) { s.Wifi = r.Name })
	b, err := proto.Marshal(r)
	if err != nil {
		return answer(err)
	}
	return answer(p.db.Put("wifi", b))
}

// online keeps the pedal in the network it knows, and up to date.
func (p *pedal) online() error {
	link, err := network.Start(p.radio, network.Config{Hostname: "stompi"})
	if err != nil {
		return err
	}
	for ; ; time.Sleep(time.Minute) {
		if b, err := p.db.Get("wifi"); err == nil && p.now().Wifi == "" {
			var r gen.JoinWifiRequest
			if err = proto.Unmarshal(b, &r); err == nil {
				_, err = p.JoinWifi(context.Background(), &r)
			}
			if err != nil {
				log.Print(err)
			}
		}
		if link.Wait(time.Minute) != nil {
			continue
		}
		if _, err := p.Download(context.Background(), nil); err != nil {
			log.Print(err)
			continue
		}
		time.Sleep(24 * time.Hour)
	}
}
