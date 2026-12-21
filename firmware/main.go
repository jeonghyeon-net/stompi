//go:build tamago

package main

import (
	_ "embed"
	"io"
	"log"
	"os"
	"runtime/goos"
	"strings"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/disk"
	"github.com/jeonghyeon-net/go-raspi5/fan"
	"github.com/jeonghyeon-net/go-raspi5/gpio"
	"github.com/jeonghyeon-net/go-raspi5/kv"
	"github.com/jeonghyeon-net/go-raspi5/sd"
	_ "golang.org/x/crypto/x509roots/fallback"
)

//go:embed version.txt
var version string

func main() {
	goos.Exit = func(int32) { board.Reboot() }
	board.Watchdog(watchdog)
	version = strings.TrimSpace(version)
	p := newPedal(version)
	log.SetOutput(io.MultiWriter(os.Stdout, p))
	log.Print("stompi ", version)
	if f, err := fan.Open(); err != nil {
		log.Print(err)
	} else {
		f.Set(255)
		time.AfterFunc(3*time.Second, func() { log.Print("fan: ", f.RPM(), " rpm") })
	}
	go func() { log.Print("audio: ", p.play()) }()
	go func() {
		if err := p.start(); err != nil {
			log.Print(err)
		}
	}()
	log.Fatal(p.panel())
}

// start brings up everything but the sound, which works without it.
func (p *pedal) start() error {
	card, err := sd.Open()
	if err != nil {
		return err
	}
	if p.card, err = disk.Open(card); err != nil {
		return err
	}
	if err := p.tryUpdate(); err != nil {
		return err
	}
	var files [2]*disk.File
	for i, name := range []string{"stompi.db", "stompi.db2"} {
		if files[i], err = p.card.OpenFile(name, os.O_RDWR|os.O_CREATE, 0); err != nil {
			return err
		}
	}
	if p.db, err = kv.Open(files[0], files[1]); err != nil {
		return err
	}
	offline := p.openWifi()
	if err := p.serve(); err != nil {
		return err
	}
	if err := p.keepUpdate(); err != nil {
		return err
	}
	log.Print("ready")
	if offline != nil {
		return offline
	}
	return p.online()
}

const (
	watchdog = 10 * time.Second
	tick     = 10 * time.Millisecond
	hold     = 100 // ticks
)

// panel looks after the button and the light. A short press switches the
// bypass, a long one lets a new phone in.
func (p *pedal) panel() error {
	button, err := gpio.Open(17)
	if err != nil {
		return err
	}
	button.Input(gpio.PullUp)
	for n, held := 0, 0; ; n++ {
		if !button.Get() {
			if held++; held == hold {
				p.pair()
			}
		} else {
			if held > 1 && held < hold {
				p.setBypass(!p.now().Sound.Bypass)
			}
			held = 0
		}
		if p.pairing.Load() {
			board.ACTLED(n/10%2 == 0)
		} else {
			board.ACTLED(!p.now().Sound.Bypass)
		}
		board.Watchdog(watchdog)
		time.Sleep(tick)
	}
}
