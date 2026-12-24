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

StomPi updates itself: on your Wi-Fi it downloads new versions, and uses them the next time you turn it on.

## How it connects

```
Guitar  →  Pisound IN  →  Pisound OUT  →  Amp
```

The Pisound has two knobs: **GAIN** sets how loud your guitar goes in, and **VOLUME** sets how loud the sound comes out.

## What it does

- 176 effects of its own: 30 drives and fuzzes, 27 amps and a speaker cabinet with two microphones to place, 20 delays, 20 reverbs, 23 modulations, 17 pitch effects and synths, 15 filters, 12 for dynamics, 5 equalizers, a looper and more.
- Models of real amps and pedals from [TONE3000](https://www.tone3000.com), in every format of Neural Amp Modeler (A1, A2 and custom), AIDA-X and Proteus, and impulse responses of cabinets and rooms, up to 30 seconds long.
- Up to 48 blocks in any order, and 128 presets with up to 8 scenes each.
- Three ways to play with your feet: switches that turn blocks on and off, choose scenes or load presets.
- About 2.2 ms from the input to the output, and up to 3.9 ms when a big rig takes more cores (calculated, not measured with a cable).
- A tuner that finds any string by itself.
- Tap tempo: delays and modulation can follow it.
- A looper for both hands on the guitar: it counts in or waits for your first note, closes the loop by itself after the bars you want, and plays on when you change the preset. Loops up to two minutes, with undo. A foot switch, a phone or the pedal's button works it.
- Several pedals side by side: each has its own name, and the app switches between them. Write a fresh card for each pedal instead of copying one that has been used.

## How much it can take

Measured on a Raspberry Pi 5 with 1 GB of memory, the smallest one. The percentages say how much of its time the pedal needs: at 100 % the sound would break up. The pedal refuses a block that would be too much, and the app shows how much is in use.

| One block | Needs | Most at once |
|---|---|---|
| Neural Amp Modeler A2 Full | 4.8 % | 13 |
| Neural Amp Modeler A2 Lite | 1.9 % | 16 |
| Neural Amp Modeler A1 Standard | 6.7 % | 12 |
| Neural Amp Modeler A1 Nano | 1.9 % | 16 |
| Neural Amp Modeler LSTM | 1.7 % | 16 |
| AIDA-X, Proteus | 1.4 % | 16 |
| Cabinet response of 0.3 seconds | 1.0 % | 16 |
| Reverb response of 3 seconds, stereo | 2.4 % | 14 |
| Reverb response of 10 seconds, stereo | 3.0 % | 12 |
| Reverb response of 30 seconds, stereo | 3.5 % | 6 |
| Built-in effect, on average | 0.7 % | 16 |

- These were measured when a chain had room for 16 blocks. It has room for 48 now, and new numbers follow. They are for different models, the hardest case.
- A model behind a stereo effect plays twice, once for each side, and counts twice. Put models before chorus, delay and reverb.
- Long reverb responses also need memory: 6 blocks of 30 seconds fit when they play the same file, 3 when each plays another one. With 2 GB of memory it should be 8 and 6 (calculated, not measured).

A usual rig of 8 blocks (gate, compressor, overdrive, A2 Full, cabinet, chorus, delay, reverb) needs 7.7 %. A big one of 12 blocks with four A2 Full needs 23.4 %.

No dropouts in any of these, not even with 12 A2 Full in the chain:

- changing presets, slowly or as fast as it goes (42 ms each)
- turning knobs, switching, moving, adding and removing blocks
- downloading models and updates while playing
- searching for Wi-Fi networks, opening the tuner, tapping the tempo
- 12 minutes of turning knobs without a break; the chip stayed at 60 °C or below

## Controls

- **Button**: press it to switch the effects on or off. Hold it for a second to pair a phone or a Bluetooth MIDI controller. It can work the looper instead: see its settings in the app.
- **StomPi Control** on your phone: build the chain, turn the knobs, keep presets, find tones on TONE3000, and tune.
- **MIDI controllers**, by USB, by Bluetooth or in the Pisound's MIDI input, also several at once: their switches load presets, turn blocks on and off or choose the scenes of a preset, and an expression pedal moves the wah or the volume. The usual ones work without any set-up. Control Change 64 taps the tempo, and MIDI clock sets it and keeps loops in time. Control Change 110 works the looper with one switch: press for the next step, twice to stop, hold to undo.

## Found a problem?

Write to [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net). StomPi is a personal project: reports are welcome, but code contributions are not accepted.

Want to look inside? See the [development notes](docs/development.md).

## License

StomPi is free to use, also on stage, under the [GPL-3.0](../LICENSE). If you pass on a changed version, you have to publish its source code under the same license. StomPi comes without any warranty: you use it at your own risk.

---

<sub>Raspberry Pi is a trademark of Raspberry Pi Ltd, and Pisound is a product of Blokas. StomPi is not affiliated with either company.</sub>
