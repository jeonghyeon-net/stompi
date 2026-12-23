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

StomPi 會自動更新：連上 Wi-Fi 後會下載新版本，並在下次開機時啟用。

## 連接方式

```
吉他  →  Pisound IN  →  Pisound OUT  →  音箱
```

Pisound 上有兩個旋鈕：**GAIN** 調整吉他的輸入大小，**VOLUME** 調整聲音的輸出大小。

## 功能

- 內建 108 種效果：17 種破音與法茲、8 種音箱頭和可移動麥克風的箱體、13 種延遲、14 種殘響、17 種調變、10 種音高與合成器、10 種濾波、9 種動態、4 種等化、循環錄音等。
- 來自 [TONE3000](https://www.tone3000.com) 的真實音箱與單顆模型（支援 Neural Amp Modeler 的 A1、A2 和自訂模型，以及 AIDA-X 和 Proteus），以及最長 30 秒的箱體與空間脈衝響應。
- 最多 16 個模組，順序隨意；最多 128 個預設。
- 從轉換器到轉換器 1.3 ms；效果鏈較大時每多用一個核心增加 0.7 ms。
- 自動辨識任何琴弦的調音器。
- 雙手不離琴也能用的循環器：先數拍，或等你彈出第一個音再開始錄音，到設定的小節數自動閉合循環，切換預設時繼續播放。循環最長兩分鐘，疊錄可以復原。可用腳踏開關、手機或踏板上的按鈕操作。
- Tap 速度：延遲和調變可以跟隨速度。

## 能承受多少

在記憶體最小的 1 GB 樹莓派 5 上測得。百分比表示效果器占用的時間，達到 100 % 時聲音會中斷。超出能力的模組會被拒絕，目前的占用顯示在應用程式中。

| 一個模組 | 占用 | 同時最多 |
|---|---|---|
| Neural Amp Modeler A2 Full | 4.8 % | 13 |
| Neural Amp Modeler A2 Lite | 1.9 % | 16 |
| Neural Amp Modeler A1 Standard | 6.7 % | 12 |
| Neural Amp Modeler A1 Nano | 1.9 % | 16 |
| Neural Amp Modeler LSTM | 1.7 % | 16 |
| AIDA-X、Proteus | 1.4 % | 16 |
| 0.3 秒箱體脈衝響應 | 1.0 % | 16 |
| 3 秒立體聲殘響脈衝響應 | 2.4 % | 14 |
| 10 秒立體聲殘響脈衝響應 | 3.0 % | 12 |
| 30 秒立體聲殘響脈衝響應 | 3.5 % | 6 |
| 內建效果（平均） | 0.7 % | 16 |

- 效果鏈最多 16 個模組。表中數字是最吃力的情況：每個模型都不相同。
- 放在立體聲效果之後的模型要為左右聲道各執行一次，算作兩個。請把模型放在合唱、延遲和殘響之前。
- 較長的殘響響應還會占用記憶體：30 秒的響應，使用同一檔案時最多 6 個，各用不同檔案時最多 3 個。記憶體為 2 GB 時預計分別為 8 個和 6 個（計算值，未實測）。

常見的 8 模組效果鏈（噪音閘、壓縮、破音、A2 Full、箱體、合唱、延遲、殘響）占用 7.7 %。包含四個 A2 Full 的 12 模組效果鏈占用 23.4 %。

以下情況即使效果鏈中有 12 個 A2 Full，聲音也從未中斷：

- 切換預設，無論慢慢切換還是以最快速度切換（每次 42 ms）
- 轉動旋鈕，開關、移動、加入和移除模組
- 邊演奏邊下載模型和更新
- 搜尋 Wi-Fi、開啟調音器、拍擊速度
- 連續轉動旋鈕 12 分鐘（晶片溫度不超過 60 °C）

## 操作

- **按鈕**：按下即可開關效果。按住一秒可以配對手機或藍牙 MIDI 控制器。也可以在應用程式的循環器設定中改為用它操作循環器。
- 手機上的 **StomPi Control**：組合效果鏈、調整旋鈕、儲存預設、在 TONE3000 上尋找音色，以及調音。
- **MIDI 控制器**：透過 USB、藍牙或 Pisound 的 MIDI 輸入連接，也可以同時使用多個。踏釘可以載入預設、開關效果或選擇預設中的場景，表情踏板控制哇音或音量。常見的控制器無需設定即可使用。Control Change 64 拍擊速度，MIDI 時鐘設定速度，並讓循環保持合拍。Control Change 110 用一個開關操作循環器：按一下進入下一步，按兩下停止，按住復原。

## 發現問題？

請寄信至 [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net)。StomPi 是個人專案，歡迎回報問題，但不接受程式碼貢獻。

想了解內部實作，請看[開發文件](../docs/development.md)（英文）。

## 授權條款

StomPi 採用 [GPL-3.0](../../LICENSE) 授權，任何人都可以免費使用，包括用於演出。如果散布修改後的版本，必須以相同的授權公開其原始碼。StomPi 不提供任何擔保，使用風險由您自行承擔。

---

<sub>Raspberry Pi 是 Raspberry Pi Ltd 的商標，Pisound 是 Blokas 的產品。StomPi 與這兩家公司無關。</sub>
