<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.svg">
    <img alt="stompi：裝上 Pisound 的樹莓派 5" src="assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">用樹莓派 5 打造的吉他綜合效果器。沒有作業系統，只有 Go。</p>

<p align="center"><a href="README.md">English</a> · <a href="README.ko.md">한국어</a> · <a href="README.ja.md">日本語</a> · <a href="README.zh-CN.md">简体中文</a> · <b>繁體中文</b></p>

stompi 是由樹莓派 5 和 [Pisound](https://blokas.io/pisound/) 音效卡組成的吉他效果器。它取代 Linux 直接啟動，聲音不必等待作業系統。專案以 [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5) 為基礎。

專案才剛起步，目前只會啟動並打聲招呼，接下來會加入效果器。

## 快速開始

需要 [Go](https://go.dev/dl/) 和模擬器 [qemu-raspi5](https://github.com/jeonghyeon-net/qemu-raspi5)，沒有開發板也能執行。

```sh
git clone https://github.com/jeonghyeon-net/stompi && cd stompi
export QEMU=/path/to/qemu-raspi5/qemu-system-aarch64
go tool raspi5 run .
```

執行後會顯示：

```
Hello from stompi: go1.27.5, 4 cores, 45.5 °C
```

## 在樹莓派 5 上執行

如果樹莓派已經裝有 Linux，可以透過 root SSH 連線暫時執行一次 stompi。工具會顯示 stompi 的輸出，隨後樹莓派回到 Linux：

```sh
go tool raspi5 try root@raspberrypi.local .
```

若要從 SD 卡啟動，請將卡片格式化為 FAT32，並放入開機檔案和 stompi。<code>/Volumes/CARD</code> 是卡片的路徑：

```sh
go tool raspi5 firmware -o /Volumes/CARD boot
go tool raspi5 build -o /Volumes/CARD .
```

輸出位於兩個 HDMI 連接埠之間的小型除錯 UART 接頭，鮑率為 115200。

---

Raspberry Pi 是 Raspberry Pi Ltd 的商標，Pisound 是 Blokas 的產品。本專案與這兩家公司無關。
