<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.svg">
    <img alt="stompi: a Raspberry Pi 5 with a Pisound on top" src="assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">A guitar multi-effects pedal on a Raspberry Pi 5. No operating system, just Go.</p>

<p align="center"><b>English</b> · <a href="README.ko.md">한국어</a> · <a href="README.ja.md">日本語</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a></p>

stompi is a guitar pedal made of a Raspberry Pi 5 and a [Pisound](https://blokas.io/pisound/) audio board. It starts in place of Linux, so the sound never has to wait for an operating system. It is built on [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5).

The project is just getting started. Right now it boots and says hello. The effects come next.

## Get started

You need [Go](https://go.dev/dl/) and the emulator [qemu-raspi5](https://github.com/jeonghyeon-net/qemu-raspi5). No board is needed for this.

```sh
git clone https://github.com/jeonghyeon-net/stompi && cd stompi
export QEMU=/path/to/qemu-raspi5/qemu-system-aarch64
go tool raspi5 run .
```

It prints:

```
Hello from stompi: go1.27.5, 4 cores, 45.5 °C
```

## On a Raspberry Pi 5

If the Pi already runs Linux, you can start stompi once over SSH as root. The tool prints what stompi wrote, and the Pi returns to Linux:

```sh
go tool raspi5 try root@raspberrypi.local .
```

To start it from an SD card, format the card as FAT32 and put the boot files and stompi on it. <code>/Volumes/CARD</code> stands for the card:

```sh
go tool raspi5 firmware -o /Volumes/CARD boot
go tool raspi5 build -o /Volumes/CARD .
```

Messages appear on the debug UART, the small connector between the two HDMI ports, at 115200 baud.

---

Raspberry Pi is a trademark of Raspberry Pi Ltd, and Pisound is a product of Blokas. Neither company has a part in this project.
