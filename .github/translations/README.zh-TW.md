<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/banner-dark.svg">
    <img alt="裝上 Pisound 的樹莓派 5" src="../assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">用樹莓派 5 打造的吉他綜合效果器</p>

<p align="center"><a href="../README.md">English</a> · <a href="README.ko.md">한국어</a> · <a href="README.ja.md">日本語</a> · <a href="README.zh-CN.md">简体中文</a> · <b>繁體中文</b></p>

stompi 是由兩塊小電路板組成的吉他效果器。樹莓派 5 負責產生效果，吉他和音箱則接到裝在它上面的 Pisound。

## 專案進度

**專案仍在早期階段。** 目前只能啟動，還不會發出聲音，因此暫時沒有可安裝的版本。第一個可以演奏的版本完成後，安裝方法會寫在這裡。

## 所需物品

| 零件 | 用途 |
|---|---|
| [樹莓派 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | 產生效果 |
| [Pisound](https://blokas.io/pisound/) | 連接吉他和音箱 |
| microSD 卡 | 存放 stompi |
| 樹莓派 5 電源供應器 | 為兩塊電路板供電 |
| 兩條吉他導線（6.35 mm） | 連接吉他與 Pisound、Pisound 與音箱 |

## 連接方式

```
吉他  →  Pisound IN  →  Pisound OUT  →  音箱
```

Pisound 上有兩個旋鈕：**GAIN** 調整吉他的輸入大小，**VOLUME** 調整聲音的輸出大小。

## 發現問題？

請寄信至 [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net)。stompi 是個人專案，歡迎回報問題，但不接受程式碼貢獻。

想了解內部實作，請看[開發文件](../docs/development.md)（英文）。

---

<sub>Raspberry Pi 是 Raspberry Pi Ltd 的商標，Pisound 是 Blokas 的產品。stompi 與這兩家公司無關。</sub>
