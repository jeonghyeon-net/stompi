# Development notes

stompi is written in Go and runs without an operating system, on [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5).

## Folders

| Folder | What it is for |
|---|---|
| `firmware/` | The program on the pedal, in Go |
| `firmware/pisound` | Sound in and out, the button, MIDI |
| `firmware/effect` | The effects |
| `firmware/chain` | The order of the effects, bypass |
| `firmware/preset` | Saving and loading sounds |
| `firmware/remote` | Control from the phone over Bluetooth |
| `firmware/tone3000` | Finding and downloading tones |
| `firmware/update` | New versions, over Bluetooth or from GitHub |
| `app/shell` | The phone app around the web view, in Flutter: Bluetooth and other native functions |
| `app/web` | The screens of the app, in SolidJS and TypeScript |
| `protocol/` | The messages between the phone and the pedal |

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
