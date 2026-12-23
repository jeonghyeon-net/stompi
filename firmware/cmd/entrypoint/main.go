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
	garbage "runtime/debug"
	"runtime/goos"
	"runtime/metrics"
	"sync"
	"time"

	"github.com/jeonghyeon-net/go-raspi5/board"
	"github.com/jeonghyeon-net/go-raspi5/fan"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy"
	"github.com/jeonghyeon-net/stompi/firmware/internal/bluetooth-low-energy/proto"
	"github.com/jeonghyeon-net/stompi/firmware/internal/debug"
	"github.com/jeonghyeon-net/stompi/firmware/internal/effect"
	"github.com/jeonghyeon-net/stompi/firmware/internal/midi"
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
	// the memory is used: it stops the sound's cores for a moment each time. What
	// may be in use lies far below the limit, see effect.Held, or the runtime would
	// collect without end. Above it there is room for memory in pieces that are too
	// small: without any left the program ends, and the pedal starts again.
	garbage.SetGCPercent(-1)
	garbage.SetMemoryLimit(int64(board.Memory() / 4 * 3))
	engine := effect.NewEngine()
	tuner := tuner.New(engine.Mute)
	sound := sound.New(engine, tuner.Listen)
	rig := rig.New(engine, pedal{sound, tuner})
	debug := debug.New(sound)
	log.SetOutput(io.MultiWriter(os.Stdout, debug))
	log.Printf("stompi %s, %d MB of memory", version, board.Memory()>>20)
	go func() { log.Print("sound: ", sound.Play()) }()
	go cool()
	go tidy(sound)
	go rig.Guard()
	go func() { log.Print("bypass: ", sound.Follow(rig.Refresh)) }()
	go func() { log.Print("pisound: ", listen(rig)) }()
	bluetooth := bluetooth_low_energy.New()
	go func() { log.Print(start(sound, rig, debug, bluetooth, tuner)) }()
	log.Fatal(panel.Run(sound, rig, bluetooth))
}

// cool keeps the chip cool, with the fan of the Pi's case.
func cool() {
	fan, err := fan.Open()
	if err != nil {
		log.Print("fan: ", err)
		return
	}
	log.Print("fan: ", fan.Auto(context.Background()))
}

// tidy collects garbage while nobody plays and nothing rings on, once there is
// some. An amp that hisses is never silent, so a lot of garbage does not wait.
func tidy(sound *sound.Sound) {
	memory := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/gc/heap/live:bytes"}}
	for ; ; time.Sleep(10 * time.Second) {
		metrics.Read(memory)
		garbage := int64(memory[0].Value.Uint64()) - int64(memory[1].Value.Uint64())
		if garbage > 64<<20 && sound.Silence() > 10*time.Second || garbage > int64(board.Memory()/8) {
			runtime.GC()
		}
	}
}

// listen passes what comes into the MIDI port of the Pisound to the rig.
func listen(rig *rig.Rig) error {
	microcontroller, err := pisound.OpenMicrocontroller()
	if err != nil {
		return err
	}
	log.Printf("pisound: %+v", microcontroller.Information)
	const input = "input"
	present := sync.OnceFunc(func() {
		go rig.Present(&proto.Controller{Id: input, Name: "MIDI input", Input: proto.Controller_DIN, Connected: true})
	})
	return microcontroller.Run(func(message midi.Message) {
		present() // a cable alone does not tell
		rig.Receive(input, message)
	})
}

// pedal is what the feet reach besides the chain.
type pedal struct {
	*sound.Sound
	tuner *tuner.Tuner
}

func (p pedal) Tune(on bool) { p.tuner.Hold(on) }
