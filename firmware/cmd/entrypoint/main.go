//go:build tamago

// Command entrypoint is the program of the pedal. It starts the parts in
// internal and connects them.
package main

import (
	"context"
	"io"
	"log"
	"os"
	"runtime"
	gc "runtime/debug"
	"runtime/goos"
	"runtime/metrics"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/fan"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy"
	"github.com/jeonghyeon-net/stompi/firmware/internal/debug"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/panel"
	"github.com/jeonghyeon-net/stompi/firmware/internal/pisound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/rig"
	"github.com/jeonghyeon-net/stompi/firmware/internal/sound"
	"github.com/jeonghyeon-net/stompi/firmware/internal/tuner"
	_ "golang.org/x/crypto/x509roots/fallback"
)

// version is set by the build: go tool raspi5 build -ldflags "-X main.version=…"
var version = "development"

// main starts what works without the card first: the sound, the fan, the
// MIDI of the Pisound and the panel.
func main() {
	goos.Exit = func(int32) { board.Reboot() }
	board.Watchdog(panel.Watchdog)
	// Go collects garbage only while nobody plays, see tidy, or when a good part of
	// the memory is used: it stops the sound's cores for a moment each time.
	gc.SetGCPercent(-1)
	gc.SetMemoryLimit(int64(board.Memory() / 2))
	engine := effect.NewEngine()
	t := tuner.New(engine.Mute)
	s := sound.New(engine, t.Listen)
	r := rig.New(engine, s.Switch)
	d := debug.New(s)
	log.SetOutput(io.MultiWriter(os.Stdout, d))
	log.Print("stompi ", version)
	go func() { log.Print("sound: ", s.Play()) }()
	go cool()
	go tidy(s)
	go r.Guard()
	go func() { log.Print("pisound: ", midi(r)) }()
	b := bluetooth_low_energy.New()
	go func() { log.Print(start(s, r, d, b, t)) }()
	log.Fatal(panel.Run(s, b))
}

// cool keeps the chip cool, with the fan of the Pi's case.
func cool() {
	f, err := fan.Open()
	if err != nil {
		log.Print("fan: ", err)
		return
	}
	log.Print("fan: ", f.Auto(context.Background()))
}

// tidy collects garbage while nobody plays and nothing rings on, once there is
// some. An amp that hisses is never silent, so a lot of garbage does not wait.
func tidy(s *sound.Sound) {
	memory := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/live:bytes"}}
	for ; ; time.Sleep(10 * time.Second) {
		metrics.Read(memory)
		garbage := int64(memory[0].Value.Uint64()) - int64(memory[1].Value.Uint64())
		if garbage > 64<<20 && s.Silence() > 10*time.Second || garbage > int64(board.Memory()/8) {
			runtime.GC()
		}
	}
}

// midi passes what comes into the MIDI port of the Pisound to the rig.
func midi(r *rig.Rig) error {
	mcu, err := pisound.OpenMCU()
	if err != nil {
		return err
	}
	log.Printf("pisound: %+v", mcu.Info)
	return mcu.Run(r.Receive)
}
