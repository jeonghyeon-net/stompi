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

**stompi is at an early stage.** It starts up but does not make any sound yet, so there is nothing to install for now. Setup instructions will appear here together with the first version you can play.

## What you need

| Part | What it is for |
|---|---|
| [Raspberry Pi 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | Creates the effects |
| [Pisound](https://blokas.io/pisound/) | Connects your guitar and amp |
| microSD card | Holds stompi |
| Power supply for the Raspberry Pi 5 | Powers both boards |
| Two guitar cables (6.35 mm, ¼″) | Guitar to Pisound, Pisound to amp |

## How it connects

```
Guitar  →  Pisound IN  →  Pisound OUT  →  Amp
```

The Pisound has two knobs: **GAIN** sets how loud your guitar goes in, and **VOLUME** sets how loud the sound comes out.

## Found a problem?

Write to [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net). stompi is a personal project: reports are welcome, but code contributions are not accepted.

Want to look inside? See the [development notes](docs/development.md).

---

<sub>Raspberry Pi is a trademark of Raspberry Pi Ltd, and Pisound is a product of Blokas. stompi is not affiliated with either company.</sub>
