//go:build tamago

package main

import (
	"net/http"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/debug"
	"github.com/jeonghyeon-net/stompi/firmware/internal/rig"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/update"
	"github.com/jeonghyeon-net/stompi/firmware/internal/wifi"
)

// services answers the calls of the app, which proto describes.
func services(s *sound.Sound, r *rig.Rig, w *wifi.Wifi, u *update.Update, d *debug.Debug) http.Handler {
	server, mux := connect.NewServer(), http.NewServeMux()
	proto.RegisterSoundHandler(server, s)
	proto.RegisterRigHandler(server, r)
	proto.RegisterWifiHandler(server, w)
	proto.RegisterUpdateHandler(server, u)
	proto.RegisterDebugHandler(server, d)
	connecthttp.Mount(mux, server)
	return mux
}
