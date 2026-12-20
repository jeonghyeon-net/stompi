<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/banner-dark.svg">
    <img alt="Pisound を載せた Raspberry Pi 5" src="../assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">Raspberry Pi 5 で作るギター用マルチエフェクター</p>

<p align="center"><a href="../README.md">English</a> · <a href="README.ko.md">한국어</a> · <b>日本語</b> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a></p>

stompi は、2 枚の小さな基板で作るギターペダルです。Raspberry Pi 5 がエフェクトの音を作り、その上に載せた Pisound にギターとアンプをつなぎます。

## 開発状況

**まだ初期段階です。** 今は起動するだけで音は出ないため、インストールできるものはありません。演奏できる最初のバージョンができたら、ここで導入方法を案内します。

## 必要なもの

| 部品 | 役割 |
|---|---|
| [Raspberry Pi 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | エフェクトの音を作ります |
| [Pisound](https://blokas.io/pisound/) | ギターとアンプをつなぎます |
| microSD カード | stompi を入れます |
| Raspberry Pi 5 用の電源アダプター | 2 枚の基板に給電します |
| ギターケーブル 2 本（6.35 mm） | ギターと Pisound、Pisound とアンプをつなぎます |

## つなぎ方

```
ギター  →  Pisound IN  →  Pisound OUT  →  アンプ
```

Pisound にはノブが 2 つあります。**GAIN** はギターの入力の大きさ、**VOLUME** は出力の大きさを調整します。

## 問題を見つけたら

[kim@jeonghyeon.net](mailto:kim@jeonghyeon.net) までお知らせください。stompi は個人プロジェクトのため、報告は歓迎しますが、コードの提供は受け付けていません。

中身に興味がある方は[開発ドキュメント](../docs/development.md)（英語）をご覧ください。

---

<sub>Raspberry Pi は Raspberry Pi Ltd の商標、Pisound は Blokas の製品です。stompi は両社とは関係ありません。</sub>
