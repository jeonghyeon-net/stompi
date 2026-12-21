<p align="center">
  <img alt="StomPi：裝上 Pisound 的樹莓派 5，以及手機上的 StomPi Control" src="../assets/banner.svg" width="800">
</p>

<p align="center">用樹莓派 5 打造的吉他綜合效果器</p>

<p align="center"><a href="../README.md">English</a> · <a href="README.ko.md">한국어</a> · <a href="README.ja.md">日本語</a> · <a href="README.zh-CN.md">简体中文</a> · <b>繁體中文</b></p>

StomPi 是由兩塊小電路板組成的吉他效果器。樹莓派 5 負責產生效果，吉他和音箱則接到裝在它上面的 Pisound。

## 專案進度

專案正在開發中：效果已經可以運作，但還沒有在舞台上演奏過。

## 所需物品

| 零件 | 用途 |
|---|---|
| [樹莓派 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | 產生效果 |
| [Pisound](https://blokas.io/pisound/) | 連接吉他和音箱 |
| microSD 卡 | 存放 StomPi |
| 樹莓派 5 電源供應器 | 為兩塊電路板供電 |
| 兩條吉他導線（6.35 mm） | 連接吉他與 Pisound、Pisound 與音箱 |

## 安裝

1. 下載 [**stompi.img.xz**](https://github.com/jeonghyeon-net/stompi/releases/latest/download/stompi.img.xz)，不需要解壓縮。
2. 在電腦上安裝 [Raspberry Pi Imager](https://www.raspberrypi.com/software/)，並插入 microSD 卡。
3. 在 Imager 中將裝置選為 **Raspberry Pi 5**，作業系統選擇**使用自訂映像檔**，然後選取下載的檔案。
4. 選擇 microSD 卡並開始寫入。如果詢問是否自訂設定，請略過。
5. 將卡片插入樹莓派 5 並接上電源。

更新時，下載最新的檔案並重新寫入即可。

## 連接方式

```
吉他  →  Pisound IN  →  Pisound OUT  →  音箱
```

Pisound 上有兩個旋鈕：**GAIN** 調整吉他的輸入大小，**VOLUME** 調整聲音的輸出大小。

## 功能

- 效果模組：噪音閘、壓縮、增益提升、破音、失真、法茲、EQ、合唱、噴射、相位、顫音、抖音、哇哇、八度、延遲和殘響。
- Neural Amp Modeler 的 `.nam` 格式音箱頭模型（A1 和 A2），以及由 `.wav` 脈衝響應構成的箱體。
- 最多 16 個模組，順序隨意；最多 128 個預設。
- 適用於吉他和貝斯的調音器。
- Tap 速度：延遲和調變可以跟隨速度。

## 操作

- **按鈕**：按下即可開關效果。按住一秒可以配對手機或藍牙 MIDI 控制器。
- 手機上的 **StomPi Control**：組合效果鏈、調整旋鈕、儲存預設、上傳模型和箱體，以及調音。
- 來自 Pisound MIDI 輸入或藍牙控制器的 **MIDI**：Program Change 載入預設，Control Change 64 拍擊速度，MIDI 時鐘設定速度，其他按鍵開關效果。

## 發現問題？

請寄信至 [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net)。StomPi 是個人專案，歡迎回報問題，但不接受程式碼貢獻。

想了解內部實作，請看[開發文件](../docs/development.md)（英文）。

## 授權條款

StomPi 採用 [GPL-3.0](../../LICENSE) 授權，任何人都可以免費使用，包括用於演出。如果散布修改後的版本，必須以相同的授權公開其原始碼。StomPi 不提供任何擔保，使用風險由您自行承擔。

---

<sub>Raspberry Pi 是 Raspberry Pi Ltd 的商標，Pisound 是 Blokas 的產品。StomPi 與這兩家公司無關。</sub>
