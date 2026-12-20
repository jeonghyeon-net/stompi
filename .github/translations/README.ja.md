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

**まだ初期段階です。** 今は起動してランプが点滅するだけで、音は出ません。

## 必要なもの

| 部品 | 役割 |
|---|---|
| [Raspberry Pi 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | エフェクトの音を作ります |
| [Pisound](https://blokas.io/pisound/) | ギターとアンプをつなぎます |
| microSD カード | stompi を入れます |
| Raspberry Pi 5 用の電源アダプター | 2 枚の基板に給電します |
| ギターケーブル 2 本（6.35 mm） | ギターと Pisound、Pisound とアンプをつなぎます |

## インストール

1. [**stompi.img.xz**](https://github.com/jeonghyeon-net/stompi/releases/latest/download/stompi.img.xz) をダウンロードします。解凍は不要です。
2. パソコンに [Raspberry Pi Imager](https://www.raspberrypi.com/software/) をインストールし、microSD カードを挿します。
3. Imager でデバイスに **Raspberry Pi 5** を選びます。OS は一覧の一番下にある**カスタムイメージを使う**を選び、ダウンロードしたファイルを指定します。
4. microSD カードを選んで書き込みます。設定のカスタマイズを聞かれたら、スキップしてください。
5. カードを Raspberry Pi 5 に挿して電源を入れます。基板の緑のランプが 1 秒に 1 回点滅すれば、正常に起動しています。

> [!WARNING]
> カードに入っていたデータはすべて消えます。

更新するときは、新しいファイルをダウンロードして、もう一度カードに書き込みます。

## つなぎ方

```
ギター  →  Pisound IN  →  Pisound OUT  →  アンプ
```

Pisound にはノブが 2 つあります。**GAIN** はギターの入力の大きさ、**VOLUME** は出力の大きさを調整します。

## 問題を見つけたら

[kim@jeonghyeon.net](mailto:kim@jeonghyeon.net) までお知らせください。stompi は個人プロジェクトのため、報告は歓迎しますが、コードの提供は受け付けていません。

中身に興味がある方は[開発ドキュメント](../docs/development.md)（英語）をご覧ください。

## ライセンス

stompi は [GPL-3.0](../../LICENSE) で公開しており、ステージでの演奏も含めて誰でも無料で使えます。改変したものを配布する場合は、そのソースコードも同じライセンスで公開する必要があります。いかなる保証もなく、使用は自己責任でお願いします。

---

<sub>Raspberry Pi は Raspberry Pi Ltd の商標、Pisound は Blokas の製品です。stompi は両社とは関係ありません。</sub>
