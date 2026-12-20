<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.svg">
    <img alt="stompi：Pisound を載せた Raspberry Pi 5" src="assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">Raspberry Pi 5 で作るギター用マルチエフェクター。OS なし、Go だけで動きます。</p>

<p align="center"><a href="README.md">English</a> · <a href="README.ko.md">한국어</a> · <b>日本語</b> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a></p>

stompi は、Raspberry Pi 5 とオーディオボード [Pisound](https://blokas.io/pisound/) で作るギターペダルです。Linux の代わりに直接起動するので、音が OS を待つことはありません。[go-raspi5](https://github.com/jeonghyeon-net/go-raspi5) をベースにしています。

始まったばかりのプロジェクトです。今は起動してあいさつを表示するだけで、エフェクトはこれから追加します。

## はじめに

[Go](https://go.dev/dl/) とエミュレーターの [qemu-raspi5](https://github.com/jeonghyeon-net/qemu-raspi5) が必要です。ボードがなくても試せます。

```sh
git clone https://github.com/jeonghyeon-net/stompi && cd stompi
export QEMU=/path/to/qemu-raspi5/qemu-system-aarch64
go tool raspi5 run .
```

次のように表示されます。

```
Hello from stompi: go1.27.5, 4 cores, 45.5 °C
```

## Raspberry Pi 5 で動かす

Pi ですでに Linux が動いている場合は、root での SSH 接続で stompi を 1 回だけ起動できます。stompi の出力を表示したあと、Linux に戻ります。

```sh
go tool raspi5 try root@raspberrypi.local .
```

SD カードから起動するには、カードを FAT32 でフォーマットし、起動ファイルと stompi を書き込みます。<code>/Volumes/CARD</code> はカードのパスです。

```sh
go tool raspi5 firmware -o /Volumes/CARD boot
go tool raspi5 build -o /Volumes/CARD .
```

出力は、2 つの HDMI ポートの間にある小さなデバッグ UART コネクターに 115200 baud で出ます。

---

Raspberry Pi は Raspberry Pi Ltd の商標、Pisound は Blokas の製品です。このプロジェクトは両社とは関係ありません。
