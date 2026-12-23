//go:build tamago

package main

import (
	"net/http"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/debug"
	"github.com/jeonghyeon-net/stompi/firmware/internal/identity"
	"github.com/jeonghyeon-net/stompi/firmware/internal/rig"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/tuner"
	"github.com/jeonghyeon-net/stompi/firmware/internal/update"
	"github.com/jeonghyeon-net/stompi/firmware/internal/wifi"
)

// services answers the calls of the app, which proto describes.
func services(identity *identity.Identity, sound *sound.Sound, rig *rig.Rig, wifi *wifi.Wifi, update *update.Update, debug *debug.Debug, tuner *tuner.Tuner) http.Handler {
	server, routes := connect.NewServer(), http.NewServeMux()
	proto.RegisterIdentityHandler(server, identity)
	proto.RegisterSoundHandler(server, sound)
	proto.RegisterRigHandler(server, rig)
	proto.RegisterControllersHandler(server, rig)
	proto.RegisterLooperHandler(server, rig.Looper())
	proto.RegisterWifiHandler(server, wifi)
	proto.RegisterUpdateHandler(server, update)
	proto.RegisterDebugHandler(server, debug)
	proto.RegisterTunerHandler(server, tuner)
	// a short answer would only grow, and take a packet more
	connecthttp.Mount(routes, server, connecthttp.WithCompressMinBytes(512))
	return routes
}
