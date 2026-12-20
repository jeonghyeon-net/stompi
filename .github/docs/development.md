# Development notes

stompi is written in Go and runs without an operating system, on [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5).

## Folders

```
proto/              what the phone and the pedal say to each other
firmware/           the program on the pedal, in Go
  device/pisound      sound in and out, the button, MIDI
  audio/chain         the order of the effects, bypass
  audio/effect        the effects
  storage/preset      saved sounds
  storage/model       amp models and cabinets
  network/bluetooth   the connection to the phone
  network/wifi        the connection to the internet
  network/tone3000    finding and downloading tones
  rpc                 the pedal's answers to what proto/ defines
  update              new versions, from the phone or from GitHub
mobile/             the phone app, in Flutter
  lib                 start of the app, the web view, the bridge to web/
  ios, android        the native projects
  plugins             native add-ons in Swift and Kotlin, such as Bluetooth
web/                the screens inside the app, in SolidJS and TypeScript
```

## In the emulator

You need [Go](https://go.dev/dl/) and [qemu-raspi5](https://github.com/jeonghyeon-net/qemu-raspi5). Run the commands in `firmware`.

```sh
export QEMU=/path/to/qemu-raspi5/qemu-system-aarch64
go tool raspi5 run .
```

## Once on a Raspberry Pi 5 that runs Linux

```sh
go tool raspi5 try root@raspberrypi.local .
```

This prints what stompi wrote, and the Pi returns to Linux after three minutes at most.

## An SD card image

```sh
.github/scripts/image.sh
```

This writes `out/stompi.img` and needs [mtools](https://www.gnu.org/software/mtools/). Messages appear on the debug UART, between the two HDMI ports, at 115200 baud.

## Releases

Every change of the program on `main` is built, started in the emulator and released by `.github/workflows/release.yml`. The version is the date in Korea and a hexadecimal number that starts at 1 every day: `v2026.12.21-1`, then `-2`, up to `-f`, then `-10`.
