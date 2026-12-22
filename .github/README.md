<p align="center">
  <img alt="StomPi: a Raspberry Pi 5 with a Pisound, and StomPi Control on a phone" src="assets/banner.svg" width="800">
</p>

<p align="center">Turn a Raspberry Pi 5 into a guitar multi-effects pedal.</p>

<p align="center"><b>English</b> · <a href="translations/README.ko.md">한국어</a> · <a href="translations/README.ja.md">日本語</a> · <a href="translations/README.zh-CN.md">简体中文</a> · <a href="translations/README.zh-TW.md">繁體中文</a></p>

StomPi is a guitar pedal you put together from two small boards. The Raspberry Pi 5 creates the effects, and your guitar and amp plug into the Pisound on top of it.

## Status

StomPi is in development: the effects work, but have not been played on stage yet.

## What you need

| Part | What it is for |
|---|---|
| [Raspberry Pi 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | Creates the effects |
| [Pisound](https://blokas.io/pisound/) | Connects your guitar and amp |
| microSD card | Holds StomPi |
| Power supply for the Raspberry Pi 5 | Powers both boards |
| Two guitar cables (6.35 mm, ¼″) | Guitar to Pisound, Pisound to amp |

## Install

1. Download [**stompi.img.xz**](https://github.com/jeonghyeon-net/stompi/releases/latest/download/stompi.img.xz). You do not need to unpack it.
2. Install [Raspberry Pi Imager](https://www.raspberrypi.com/software/) on your computer and put the microSD card in.
3. In Imager, choose **Raspberry Pi 5** as the device. For the operating system, choose **Use custom** and pick the file you downloaded.
4. Choose your microSD card and write it. If Imager offers to customise the settings, skip that.
5. Put the card in the Raspberry Pi 5 and turn on the power.

To update, download the newest file and write the card again.

## How it connects

```
Guitar  →  Pisound IN  →  Pisound OUT  →  Amp
```

The Pisound has two knobs: **GAIN** sets how loud your guitar goes in, and **VOLUME** sets how loud the sound comes out.

## What it does

- 108 effects of its own: 17 drives and fuzzes, 8 amps and a speaker cabinet with a microphone to place, 13 delays, 14 reverbs, 17 modulations, 10 pitch effects and synths, 10 filters, 9 for dynamics, 4 equalizers, a looper and more.
- Models of real amps and pedals from [TONE3000](https://www.tone3000.com), in every format of Neural Amp Modeler (A1, A2 and custom), AIDA-X and Proteus, and impulse responses of cabinets and rooms, up to 30 seconds long.
- Up to 16 blocks in any order, and 128 presets.
- 1.3 ms from the converter to the converter, 0.7 ms more for each further core that a big rig takes.
- A tuner that finds any string by itself.
- Tap tempo: delays and modulation can follow it.

## Controls

- **Button**: press it to switch the effects on or off. Hold it for a second to pair a phone or a Bluetooth MIDI controller.
- **StomPi Control** on your phone: build the chain, turn the knobs, keep presets, find tones on TONE3000, and tune.
- **MIDI**, from the Pisound's MIDI input or a Bluetooth controller: Program Change loads a preset, Control Change 64 taps the tempo, MIDI clock sets it, and other presses switch the effects on or off.

## Found a problem?

Write to [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net). StomPi is a personal project: reports are welcome, but code contributions are not accepted.

Want to look inside? See the [development notes](docs/development.md).

## License

StomPi is free to use, also on stage, under the [GPL-3.0](../LICENSE). If you pass on a changed version, you have to publish its source code under the same license. StomPi comes without any warranty: you use it at your own risk.

---

<sub>Raspberry Pi is a trademark of Raspberry Pi Ltd, and Pisound is a product of Blokas. StomPi is not affiliated with either company.</sub>
