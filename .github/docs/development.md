# Development notes

StomPi is written in Go and runs without an operating system, on [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5).

## Folders

```
proto/      what the phone and the pedal say to each other
firmware/   the program on the pedal, in Go
  cmd/entrypoint/  starts the parts in internal and connects them
  internal/        a folder for each part:
    rig/                    the chain of blocks, presets, scenes, MIDI, tap tempo and files
    tuner/                  finds the note that is played
    sound/                  the audio loop, and the bypass
    effect/                 the engine and every kind of block
    neural-amp-modeler/     runs the models of Neural Amp Modeler, AIDA-X and Proteus
    signal/                 filters, delays, convolution and the like
    pisound/                the converters, MIDI and button of the Pisound
    bluetooth-low-energy/   the phones, and MIDI controllers; proto/ is generated
    identity/               which one this pedal is among several, and its name
    usb-controllers/        MIDI controllers in the USB ports
    storage/                the partitions of the SD card
    wifi/  update/  debug/  panel/
    midi/  service/  shared/  gentle/   for the parts above
control/    StomPi Control, the phone app, in Flutter
  ui/         its screens, in SolidJS and TypeScript
```

`proto` is the contract, a file for each part of the pedal. Go and TypeScript code is generated from it, so a call that one side does not know, or a message that does not fit, does not compile. Pedals and phones are updated apart, so a change must also be understood by the older versions: `mise run generate` refuses one that is not.

The calls are [Connect](https://connectrpc.com) over HTTP/2 and TLS, and these over two Bluetooth characteristics: `firmware/internal/bluetooth-low-energy` is one end, `control/lib/link.dart` the other.

Several pedals can be in one room. Each has an identity, which follows from the serial number of its board: a card that is copied or moved does not take it along (`firmware/internal/identity`). A card from before pedals had one has to start once in its own pedal before it is copied: otherwise the copy keeps the key, the phones and the controller of the first. The pedal tells everyone around it its identity, its name, and for whom it is closed because a phone uses it. One phone at a time speaks with a pedal. One that has just connected has 8 seconds to show that the pedal knows it. One that the pedal knows keeps its turn for two minutes after its app left the screen, then gives way to another one that the pedal knows; a new phone gets the pedal from it only while pairing (`bluetooth-low-energy/turns.go`). Until one comes it stays connected, so the app goes on at once when it is back. The next phone shows who it is by the server name in its TLS handshake, a hash of its secret, before the pedal lets the other one go. The chip has room for four connections: these two phones, and two MIDI controllers. `control/lib/pedals.dart` finds the pedals, takes the one used last, and lets the user choose; the page asks it at `/pedals`. What the page keeps of a pedal it keeps with `memorize` of `ui/src/pedals.ts`, apart from that of other pedals.

The sound goes through blocks of 32 frames at 48 kHz, 0.7 ms, and comes out two blocks after it went in. A chain that is too much for one core is cut into stages for up to three, each a block later than the one before (`effect/crew.go`). Each kind of block is plain Go in `effect`, with no plugin layer between it and the audio loop: the chain is swapped whole when it changes, knobs are numbers that the blocks read and smooth, and changes fade over 10 ms so they do not click. A block that is off goes on listening, so that its lines are filled when a scene turns it on: turning blocks off spares the pedal nothing, which it plans for anyway. The heavy loops of `neural-amp-modeler` and `signal` are in NEON assembly, each with a test against the same in Go. `go test ./internal/effect` puts every kind of block through the same checks, and `-args -render DIR` writes what each makes of a guitar as WAV files.

A MIDI message goes from any input into one queue (`rig/queue.go`), and from there to a target: a block, a knob, a scene, a preset, or a switch by its number. What a switch does depends on the mode and on what the preset binds it to (`rig/bindings.go`), so presets know nothing of control change numbers. `rig/usual.go` lists what usual controllers send, and what the app has learned comes before that. A scene is only which blocks are on and what some knobs are at: choosing one makes no new chain. The app edits scenes. What a foot changes is heard, and gone with the next scene (`edited` in `rig/scenes.go` remembers what the app set). Saving keeps it in the scene that plays, and only there. The volume by foot belongs to no scene: `rig/volume.go`.

There is one looper, `effect.Looper`, which belongs to the engine and not to a chain, so its loop goes on through all presets. It plays at the place of the first looper on the board, or else after the last block. A press has the time at which it came, and the engine turns that into a frame (`Engine.Press`): the looper always knows the last seconds of its input, so it can begin a recording or an overdub a little in the past. It writes an overdub to a copy of the loop, and undo goes back to the one before. `rig/looper.go` turns targets and the button into presses, and tells the app what the looper does. With a MIDI clock whose song was started, `rig/tempo.go` tells the engine the place in the song, so that a count-in ends on a bar of it and a loop goes back to its beat when it is more than 5 ms off.

What keeps the sound even:

- The audio loop and its helpers have cores of their own (`board.Reserve`). The garbage collector is off while somebody plays: `tidy` in `cmd/entrypoint/main.go` collects in the pauses, and what plays allocates nothing.
- The models that play have to stay in the caches, so nothing else goes through much memory at once: `gentle` does it in pieces of 64 KB with rests. A new chain is fetched into the caches during the short silence between two chains.
- `Chain.Full` in `effect/crew.go` tells how much of the time, the caches and the memory a chain takes, and one that takes too much is refused. Its limits come from measurements on the pedal.
- `mise run profile` writes `cmd/entrypoint/default.pgo`, which tells the compiler what plays most. Run it after larger changes of the effects.

A part only uses the parts below it in `firmware/.go-arch-lint.yml`, so no two parts need each other. A folder of two words is written with `-` and its package with `_`: `bluetooth-low-energy` is `package bluetooth_low_energy`. `mise run lint` checks both, and [cspell](https://cspell.org) refuses abbreviations and words written together: every name is made of whole words. Presets that were saved with older names are translated when they are read.

## Tools

[mise](https://mise.jdx.dev) installs the versions in `mise.toml`. Once:

```sh
mise install
npm --prefix control/ui install
```

Then `mise run generate` after a change of `proto`, `mise run format`, and `mise run lint` before a push.

## The pedal

Run the commands in `firmware`. In the emulator, [qemu-raspi5](https://github.com/jeonghyeon-net/qemu-raspi5):

```sh
export QEMU=/path/to/qemu-raspi5/qemu-system-aarch64
go tool raspi5 run .
```

Once on a Raspberry Pi 5 that runs Linux, whose SD card it then uses:

```sh
go tool raspi5 try root@raspberrypi.local .
```

This prints what StomPi wrote, and the Pi returns to Linux after three minutes at most. Messages also appear on the debug UART, between the two HDMI ports, at 115200 baud, and in the app under Debug.

`.github/scripts/image.sh` makes `.github/build/stompi.img` for SD cards and `.github/build/stompi.update` for pedals that have it already. It needs [mtools](https://www.gnu.org/software/mtools/).

## The app

Run this in `control`:

```sh
npm --prefix ui run build
flutter run --release
```

The screens can also be worked on in a browser on a Mac, with the Mac's Bluetooth in place of the phone's. Run these in `control`, each in its own terminal, then open http://localhost:5173:

```sh
dart dev/main.dart
npm --prefix ui run dev
```

The first time, hold the pedal's button until its light blinks. `dart dev/main.dart 8090` takes another port than 8080, which `ui/vite.config.ts` then needs too.

`flutter test` tries the choice between pedals with made-up ones.

Without a pedal, `npm --prefix ui run dev` alone and http://localhost:5173/?mock show the screens with made-up data, from `ui/src/mock.ts`; `?mock=several` has more pedals than one.

While it runs, the pedal that is connected gets every new `.github/build/stompi.update`, from `.github/scripts/image.sh`, over the Wi-Fi, and starts again with it.

## Updates

A pedal that is in a Wi-Fi network looks for a new release every day. The pedal runs it at the next start. If it does not work, the old version comes back by itself: see `firmware/internal/update/boot.go`.

## Releases

Every change of the pedal's program on `main` is released by `.github/workflows/release.yml`, so test before you push. The version is the date in Korea and a hexadecimal number that starts at 1 every day: `v2026.12.21-1`, then `-2`, up to `-f`, then `-10`.
