// Package wifi puts the pedal into the Wi-Fi the phone chose.
package wifi

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"

	"connectrpc.com/connect/v2"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/wifi"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

// radio is a wifi.Device.
type radio interface {
	Scan(context.Context) ([]wifi.Network, error)
	Join(context context.Context, name, password string) error
	Leave() error
}

type Wifi struct {
	database *kv.DB
	radio    atomic.Pointer[radio]
	state    *service.State[*proto.WifiState]
	name     atomic.Pointer[string] // of the network that it is in, or goes to
	asked    atomic.Int32           // phones that wait for a network
	again    chan struct{}
}

func New(database *kv.DB) *Wifi {
	w := &Wifi{database: database, again: make(chan struct{}, 1)}
	known, _ := w.remembers()
	w.state = service.NewState(&proto.WifiState{Known: known.GetName()})
	return w
}

func (w *Wifi) remembers() (*proto.JoinRequest, error) {
	data, err := w.database.Get("wifi")
	if err != nil {
		return nil, nil // it knows none
	}
	known := &proto.JoinRequest{}
	return known, protobuf.Unmarshal(data, known)
}

func (w *Wifi) Watch(context context.Context, _ *emptypb.Empty, stream proto.WifiWatchServerStream) error {
	return w.state.Watch(context, stream.Send)
}

var errNoRadio = connect.NewError(connect.CodeFailedPrecondition, "the Wi-Fi of the pedal is not ready")

func (w *Wifi) Scan(context context.Context, _ *emptypb.Empty) (*proto.ScanResponse, error) {
	radio := w.radio.Load()
	if radio == nil {
		return nil, errNoRadio
	}
	found, err := (*radio).Scan(context)
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err.Error())
	}
	scanResponse := &proto.ScanResponse{}
	for _, network := range found {
		// a hidden network sends no name, or one of zero bytes
		if strings.Trim(network.SSID, "\x00 ") != "" && !slices.Contains(scanResponse.Names, network.SSID) {
			scanResponse.Names = append(scanResponse.Names, network.SSID)
		}
	}
	return scanResponse, nil
}

// Join also remembers the network, for the next start. If it fails, the pedal goes back to
// the one that it knows.
func (w *Wifi) Join(context context.Context, request *proto.JoinRequest) (*emptypb.Empty, error) {
	w.asked.Add(1)
	defer w.asked.Add(-1)
	if err := w.join(context, request); err != nil {
		w.rejoinSoon()
		return service.Answer(err)
	}
	data, err := protobuf.Marshal(request)
	if err == nil {
		err = w.database.Put("wifi", data)
	}
	w.state.Change(func(state *proto.WifiState) { state.Known = request.Name })
	return service.Answer(err)
}

func (w *Wifi) join(context context.Context, request *proto.JoinRequest) error {
	radio := w.radio.Load()
	if radio == nil {
		return errNoRadio
	}
	w.name.Store(&request.Name)
	switch err := (*radio).Join(context, request.Name, request.Password); {
	case errors.Is(err, wifi.ErrPassphrase):
		return errors.New("the password is wrong")
	case errors.Is(err, wifi.ErrNotFound):
		return errors.New("the pedal does not find this network")
	case err != nil:
		return errors.New(strings.TrimPrefix(err.Error(), "wifi: "))
	}
	return nil
}

// Forget leaves the network, and does not join it again.
func (w *Wifi) Forget(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	var batch kv.Batch
	batch.Delete("wifi")
	if err := w.database.Write(&batch); err != nil {
		return service.Answer(err)
	}
	w.state.Change(func(state *proto.WifiState) { state.Known = "" })
	if radio := w.radio.Load(); radio != nil {
		return service.Answer((*radio).Leave())
	}
	return service.Answer(nil)
}

// link tells the phones whether the pedal is in a network, which may go at any time.
func (w *Wifi) link(up bool) {
	name := ""
	if up {
		name = *w.name.Load()
	}
	w.state.Change(func(state *proto.WifiState) { state.Name = name })
}

func (w *Wifi) rejoinSoon() {
	select {
	case w.again <- struct{}{}:
	default:
	}
}

// rejoin goes to the network that the pedal knows, unless a phone asks for another one.
func (w *Wifi) rejoin() error {
	known, err := w.remembers()
	if err != nil || known == nil || w.state.Get().Name != "" || w.asked.Load() > 0 {
		return err
	}
	return w.join(context.Background(), known)
}
