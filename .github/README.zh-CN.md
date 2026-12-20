<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.svg">
    <img alt="stompi：装有 Pisound 的树莓派 5" src="assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">用树莓派 5 打造的吉他综合效果器。没有操作系统，只有 Go。</p>

<p align="center"><a href="README.md">English</a> · <a href="README.ko.md">한국어</a> · <a href="README.ja.md">日本語</a> · <b>简体中文</b> · <a href="README.zh-TW.md">繁體中文</a></p>

stompi 是一款由树莓派 5 和 [Pisound](https://blokas.io/pisound/) 声卡组成的吉他效果器。它取代 Linux 直接启动，声音无需等待操作系统。项目基于 [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5)。

项目刚刚起步，目前只会启动并打个招呼，接下来会加入效果器。

## 快速开始

需要 [Go](https://go.dev/dl/) 和模拟器 [qemu-raspi5](https://github.com/jeonghyeon-net/qemu-raspi5)，没有开发板也可以运行。

```sh
git clone https://github.com/jeonghyeon-net/stompi && cd stompi
export QEMU=/path/to/qemu-raspi5/qemu-system-aarch64
go tool raspi5 run .
```

运行后会显示：

```
Hello from stompi: go1.27.5, 4 cores, 45.5 °C
```

## 在树莓派 5 上运行

如果树莓派已经装有 Linux，可以通过 root SSH 连接临时运行一次 stompi。工具会显示 stompi 的输出，随后树莓派回到 Linux：

```sh
go tool raspi5 try root@raspberrypi.local .
```

如需从 SD 卡启动，请将卡格式化为 FAT32，并写入启动文件和 stompi。<code>/Volumes/CARD</code> 是卡的路径：

```sh
go tool raspi5 firmware -o /Volumes/CARD boot
go tool raspi5 build -o /Volumes/CARD .
```

输出位于两个 HDMI 接口之间的小型调试 UART 接口，波特率为 115200。

---

Raspberry Pi 是 Raspberry Pi Ltd 的商标，Pisound 是 Blokas 的产品。本项目与这两家公司无关。
