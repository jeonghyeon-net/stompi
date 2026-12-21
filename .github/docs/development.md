# Development notes

StomPi is written in Go and runs without an operating system, on [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5).

## Folders

```
proto/      what the phone and the pedal say to each other
firmware/   the program on the pedal, in Go
  cmd/entrypoint/  starts the parts in internal and connects them
  internal/        a folder for each part:
    sound/                  passes the guitar through, and the bypass
    pisound/                the converters, MIDI and button of the Pisound
    bluetooth-low-energy/   the phones, and MIDI controllers; proto/ is generated
    wifi/  update/  debug/  panel/
    midi/  service/         shared by the parts above
control/    StomPi Control, the phone app, in Flutter
  ui/         its screens, in SolidJS and TypeScript
```

`proto` is the contract, a file for each part of the pedal. Go and TypeScript code is generated from it, so a call that one side does not know, or a message that does not fit, does not compile. Pedals and phones are updated apart, so a change must also be understood by the older versions: `mise run generate` refuses one that is not.

The calls are [Connect](https://connectrpc.com) over HTTP/2 and TLS, and these over two Bluetooth characteristics: `firmware/internal/bluetooth-low-energy` is one end, `control/lib/link.dart` the other.

A part only uses the parts below it in `firmware/.go-arch-lint.yml`, so no two parts need each other. A folder of two words is written with `-` and its package with `_`: `bluetooth-low-energy` is `package bluetooth_low_energy`. `mise run lint` checks both, and [cspell](https://cspell.org) catches words written together.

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

`.github/scripts/image.sh` makes `.github/build/stompi.img` for SD cards and `.github/build/stompi.update` for the app. It needs [mtools](https://www.gnu.org/software/mtools/).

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

The first time, hold the pedal's button until its light blinks.

Without a pedal, `npm --prefix ui run dev` alone and http://localhost:5173/?mock show the screens with made-up data, from `ui/src/mock.ts`.

While it runs, a pedal in the same Wi-Fi gets every new `.github/build/stompi.update`, from `.github/scripts/image.sh`, and starts again with it.

## Updates

A pedal that is in a Wi-Fi network looks for a new release every day, the app can also send one over Bluetooth. The pedal runs it at the next start. If it does not work, the old version comes back by itself: see `firmware/update.go`.

## Releases

Every change of the pedal's program on `main` is released by `.github/workflows/release.yml`, so test before you push. The version is the date in Korea and a hexadecimal number that starts at 1 every day: `v2026.12.21-1`, then `-2`, up to `-f`, then `-10`.
