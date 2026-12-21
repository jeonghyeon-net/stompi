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

func (w *Wifi) Watch(ctx context.Context, _ *emptypb.Empty, stream proto.WifiWatchServerStream) error {
	return w.state.Watch(ctx, stream.Send)
}

func (w *Wifi) Scan(ctx context.Context, _ *emptypb.Empty) (*proto.ScanResponse, error) {
	if w.radio == nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the Wi-Fi chip does not work")
	}
	found, err := w.radio.Scan(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeFailedPrecondition, err.Error())
	}
	r := &proto.ScanResponse{}
	for _, n := range found {
		// a hidden network sends no name, or one of zero bytes
		if strings.Trim(n.SSID, "\x00 ") != "" && !slices.Contains(r.Names, n.SSID) {
			r.Names = append(r.Names, n.SSID)
		}
	}
	return r, nil
}

// Join also remembers the network, for the next start.
func (w *Wifi) Join(ctx context.Context, r *proto.JoinRequest) (*emptypb.Empty, error) {
	if w.radio == nil {
		return service.Answer(errors.New("the Wi-Fi chip does not work"))
	}
	w.state.Change(func(n *proto.WifiState) { n.Name = "" })
	if err := w.radio.Join(ctx, r.Name, r.Password); err != nil {
		return service.Answer(err)
	}
	w.state.Change(func(n *proto.WifiState) { n.Name = r.Name })
	b, err := protobuf.Marshal(r)
	if err != nil {
		return service.Answer(err)
	}
	return service.Answer(w.db.Put("wifi", b))
}
