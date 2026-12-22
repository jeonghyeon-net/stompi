//go:build tamago

package wifi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/service"
	protobuf "google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

func (w *Wifi) Watch(context context.Context, _ *emptypb.Empty, stream proto.WifiWatchServerStream) error {
	return w.state.Watch(context, stream.Send)
}

func (w *Wifi) Scan(context context.Context, _ *emptypb.Empty) (*proto.ScanResponse, error) {
	if w.radio == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the Wi-Fi chip does not work")
	}
	found, err := w.radio.Scan(context)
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

// Join also remembers the network, for the next start.
func (w *Wifi) Join(context context.Context, request *proto.JoinRequest) (*emptypb.Empty, error) {
	if w.radio == nil {
		return service.Answer(errors.New("the Wi-Fi chip does not work"))
	}
	w.state.Change(func(state *proto.WifiState) { state.Name = "" })
	if err := w.radio.Join(context, request.Name, request.Password); err != nil {
		return service.Answer(err)
	}
	w.state.Change(func(state *proto.WifiState) { state.Name = request.Name })
	data, err := protobuf.Marshal(request)
	if err != nil {
		return service.Answer(err)
	}
	return service.Answer(w.database.Put("wifi", data))
}
