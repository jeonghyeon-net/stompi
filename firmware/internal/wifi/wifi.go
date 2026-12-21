//go:build tamago

// Package wifi puts the pedal into the Wi-Fi the phone chose.
package wifi

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"slices"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/network"
	"github.com/jeonghyeon-net/go-raspi5/wifi"
	"github.com/jeonghyeon-net/stompi/firmware/internal/gen"
	"github.com/jeonghyeon-net/stompi/firmware/internal/state"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Wifi struct {
	db    *kv.DB
	radio *wifi.Device
	state *state.State[*gen.WifiState]
}

func New(db *kv.DB) *Wifi { return &Wifi{db: db, state: state.New(&gen.WifiState{})} }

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

// Online starts the network and keeps the pedal in the Wi-Fi it knows.
func (w *Wifi) Online() (*network.Interface, error) {
	link, err := network.Start(w.radio, network.Config{Hostname: "stompi"})
	if err != nil {
		return nil, err
	}
	go func() {
		for ; ; time.Sleep(time.Minute) {
			b, err := w.db.Get("wifi")
			if err != nil || w.state.Get().Name != "" {
				continue
			}
			var r gen.JoinRequest
			if err = proto.Unmarshal(b, &r); err == nil {
				_, err = w.Join(context.Background(), &r)
			}
			if err != nil {
				log.Print(err)
			}
		}
	}()
	return link, nil
}

func (w *Wifi) Watch(ctx context.Context, _ *emptypb.Empty, stream gen.WifiWatchServerStream) error {
	return w.state.Watch(ctx, stream.Send)
}

func (w *Wifi) Scan(ctx context.Context, _ *emptypb.Empty) (*gen.ScanResponse, error) {
	if w.radio == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the Wi-Fi chip does not work")
	}
	found, err := w.radio.Scan(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err.Error())
	}
	r := &gen.ScanResponse{}
	for _, n := range found {
		if n.SSID != "" && !slices.Contains(r.Names, n.SSID) {
			r.Names = append(r.Names, n.SSID)
		}
	}
	return r, nil
}

func (w *Wifi) Join(ctx context.Context, r *gen.JoinRequest) (*emptypb.Empty, error) {
	if w.radio == nil {
		return state.Answer(errors.New("the Wi-Fi chip does not work"))
	}
	w.state.Change(func(n *gen.WifiState) { n.Name = "" })
	if err := w.radio.Join(ctx, r.Name, r.Password); err != nil {
		return state.Answer(err)
	}
	w.state.Change(func(n *gen.WifiState) { n.Name = r.Name })
	b, err := proto.Marshal(r)
	if err != nil {
		return state.Answer(err)
	}
	return state.Answer(w.db.Put("wifi", b))
}
