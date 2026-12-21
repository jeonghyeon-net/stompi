//go:build tamago

package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"runtime/goos"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/disk"
	"github.com/jeonghyeon-net/go-raspi5/fan"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/sd"
	"github.com/jeonghyeon-net/stompi/firmware/internal/debug"
	"github.com/jeonghyeon-net/stompi/firmware/internal/gen"
	"github.com/jeonghyeon-net/stompi/firmware/internal/panel"
	"github.com/jeonghyeon-net/stompi/firmware/internal/phone"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/update"
	"github.com/jeonghyeon-net/stompi/firmware/internal/wifi"
	_ "golang.org/x/crypto/x509roots/fallback"
)

// version is set by the build: go tool raspi5 build -ldflags "-X main.version=…"
var version = "development"

func main() {
	goos.Exit = func(int32) { board.Reboot() }
	board.Watchdog(panel.Watchdog)
	s := sound.New()
	d := debug.New(s.Dropouts)
	log.SetOutput(io.MultiWriter(os.Stdout, d))
	log.Print("stompi ", version)
	if f, err := fan.Open(); err != nil {
		log.Print(err)
	} else {
		go func() { log.Print("fan: ", f.Auto(context.Background())) }()
	}
	go func() { log.Print("audio: ", s.Play()) }()
	p := phone.New()
	go func() { log.Print(start(s, d, p)) }()
	log.Fatal(panel.Run(s, p))
}

// start brings up everything but the sound, which works without it.
func start(s *sound.Sound, d *debug.Debug, p *phone.Phone) error {
	card, err := sd.Open()
	if err != nil {
		return err
	}
	fs, err := disk.Open(card)
	if err != nil {
		return err
	}
	if err := update.Try(fs); err != nil {
		return err
	}
	var files [2]*disk.File
	for i, name := range []string{"stompi.db", "stompi.db2"} {
		if files[i], err = fs.OpenFile(name, os.O_RDWR|os.O_CREATE, 0); err != nil {
			return err
		}
	}
	db, err := kv.Open(files[0], files[1])
	if err != nil {
		return err
	}
	w, u := wifi.New(db), update.New(version, fs, db)
	offline := w.Open(fs)

	server, mux := connect.NewServer(), http.NewServeMux()
	gen.RegisterSoundHandler(server, s)
	gen.RegisterWifiHandler(server, w)
	gen.RegisterUpdateHandler(server, u)
	gen.RegisterDebugHandler(server, d)
	connecthttp.Mount(mux, server)
	if err := p.Serve(db, mux); err != nil {
		return err
	}
	if err := u.Keep(); err != nil {
		return err
	}
	log.Print("ready")
	if offline != nil {
		return offline
	}
	link, err := w.Online()
	if err != nil {
		return err
	}
	return u.Daily(link)
}
