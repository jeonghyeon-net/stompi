# Development notes

stompi is written in Go and runs without an operating system, on [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5).

## In the emulator

You need [Go](https://go.dev/dl/) and [qemu-raspi5](https://github.com/jeonghyeon-net/qemu-raspi5).

```sh
export QEMU=/path/to/qemu-raspi5/qemu-system-aarch64
go tool raspi5 run .
```

## Once on a Raspberry Pi 5 that runs Linux

```sh
go tool raspi5 try root@raspberrypi.local .
```

This prints what stompi wrote, and the Pi returns to Linux.

## From an SD card

Format the card as FAT32. `/Volumes/CARD` stands for the card.

```sh
go tool raspi5 firmware -o /Volumes/CARD boot
go tool raspi5 build -o /Volumes/CARD .
```

Messages appear on the debug UART, between the two HDMI ports, at 115200 baud.
