<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.svg">
    <img alt="A Raspberry Pi 5 with a Pisound on top" src="assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">Turn a Raspberry Pi 5 into a guitar multi-effects pedal.</p>

<p align="center"><b>English</b> · <a href="translations/README.ko.md">한국어</a> · <a href="translations/README.ja.md">日本語</a> · <a href="translations/README.zh-CN.md">简体中文</a> · <a href="translations/README.zh-TW.md">繁體中文</a></p>

stompi is a guitar pedal you put together from two small boards. The Raspberry Pi 5 creates the effects, and your guitar and amp plug into the Pisound on top of it.

## Status

**stompi is at an early stage.** It starts up and blinks a light, but does not make any sound yet.

## What you need

| Part | What it is for |
|---|---|
| [Raspberry Pi 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | Creates the effects |
| [Pisound](https://blokas.io/pisound/) | Connects your guitar and amp |
| microSD card | Holds stompi |
| Power supply for the Raspberry Pi 5 | Powers both boards |
| Two guitar cables (6.35 mm, ¼″) | Guitar to Pisound, Pisound to amp |

## Install

1. Download [**stompi.img.xz**](https://github.com/jeonghyeon-net/stompi/releases/latest/download/stompi.img.xz). You do not need to unpack it.
2. Install [Raspberry Pi Imager](https://www.raspberrypi.com/software/) on your computer and put the microSD card in.
3. In Imager, choose **Raspberry Pi 5** as the device. For the operating system, choose **Use custom** at the bottom of the list and pick the file you downloaded.
4. Choose your microSD card and write it. If Imager offers to customise the settings, skip that.
5. Put the card in the Raspberry Pi 5 and turn on the power. The green light on the board blinks once a second when stompi is running.

> [!WARNING]
> Writing the card erases everything on it.

To update, download the newest file and write the card again.

## How it connects

```
Guitar  →  Pisound IN  →  Pisound OUT  →  Amp
```

The Pisound has two knobs: **GAIN** sets how loud your guitar goes in, and **VOLUME** sets how loud the sound comes out.

## Found a problem?

Write to [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net). stompi is a personal project: reports are welcome, but code contributions are not accepted.

Want to look inside? See the [development notes](docs/development.md).

## License

stompi is free to use, also on stage, under the [GPL-3.0](../LICENSE). If you pass on a changed version, you have to publish its source code under the same license. stompi comes without any warranty: you use it at your own risk.

---

<sub>Raspberry Pi is a trademark of Raspberry Pi Ltd, and Pisound is a product of Blokas. stompi is not affiliated with either company.</sub>
