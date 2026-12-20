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

**專案仍在早期階段。** 目前只會啟動並閃爍指示燈，還不會發出聲音。

## 所需物品

| 零件 | 用途 |
|---|---|
| [樹莓派 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | 產生效果 |
| [Pisound](https://blokas.io/pisound/) | 連接吉他和音箱 |
| microSD 卡 | 存放 stompi |
| 樹莓派 5 電源供應器 | 為兩塊電路板供電 |
| 兩條吉他導線（6.35 mm） | 連接吉他與 Pisound、Pisound 與音箱 |

## 安裝

1. 下載 [**stompi.img.xz**](https://github.com/jeonghyeon-net/stompi/releases/latest/download/stompi.img.xz)，不需要解壓縮。
2. 在電腦上安裝 [Raspberry Pi Imager](https://www.raspberrypi.com/software/)，並插入 microSD 卡。
3. 在 Imager 中將裝置選為 **Raspberry Pi 5**，作業系統選擇清單最下方的**使用自訂映像檔**，然後選取下載的檔案。
4. 選擇 microSD 卡並開始寫入。如果詢問是否自訂設定，請略過。
5. 將卡片插入樹莓派 5 並接上電源。電路板上的綠燈每秒閃爍一次，就表示 stompi 已正常執行。

> [!WARNING]
> 寫入會清除卡片上的所有內容。

更新時，下載最新的檔案並重新寫入即可。

## 連接方式

```
吉他  →  Pisound IN  →  Pisound OUT  →  音箱
```

Pisound 上有兩個旋鈕：**GAIN** 調整吉他的輸入大小，**VOLUME** 調整聲音的輸出大小。

## 發現問題？

請寄信至 [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net)。stompi 是個人專案，歡迎回報問題，但不接受程式碼貢獻。

想了解內部實作，請看[開發文件](../docs/development.md)（英文）。

## 授權條款

stompi 採用 [GPL-3.0](../../LICENSE) 授權，任何人都可以免費使用，包括用於演出。如果散布修改後的版本，必須以相同的授權公開其原始碼。stompi 不提供任何擔保，使用風險由您自行承擔。

---

<sub>Raspberry Pi 是 Raspberry Pi Ltd 的商標，Pisound 是 Blokas 的產品。stompi 與這兩家公司無關。</sub>
