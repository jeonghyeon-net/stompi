<p align="center">
  <img alt="StomPi：装有 Pisound 的树莓派 5，以及手机上的 StomPi Control" src="../assets/banner.svg" width="800">
</p>

<p align="center">用树莓派 5 打造的吉他综合效果器</p>

<p align="center"><a href="../README.md">English</a> · <a href="README.ko.md">한국어</a> · <a href="README.ja.md">日本語</a> · <b>简体中文</b> · <a href="README.zh-TW.md">繁體中文</a></p>

StomPi 是一款由两块小电路板组成的吉他效果器。树莓派 5 负责生成效果，吉他和音箱则接到装在它上面的 Pisound。

## 项目进度

项目正在开发中：效果已经可以工作，但还没有在舞台上演奏过。

## 所需物品

| 部件 | 用途 |
|---|---|
| [树莓派 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | 生成效果 |
| [Pisound](https://blokas.io/pisound/) | 连接吉他和音箱 |
| microSD 卡 | 存放 StomPi |
| 树莓派 5 电源适配器 | 为两块电路板供电 |
| 两根吉他线（6.35 mm） | 连接吉他与 Pisound、Pisound 与音箱 |

## 安装

1. 下载 [**stompi.img.xz**](https://github.com/jeonghyeon-net/stompi/releases/latest/download/stompi.img.xz)，无需解压。
2. 在电脑上安装 [Raspberry Pi Imager](https://www.raspberrypi.com/software/)，并插入 microSD 卡。
3. 在 Imager 中将设备选为 **Raspberry Pi 5**，操作系统选择**使用自定义镜像**，然后选中下载的文件。
4. 选择 microSD 卡并开始写入。如果询问是否自定义设置，请跳过。
5. 将卡插入树莓派 5 并接通电源。

更新时，下载最新的文件并重新写入即可。

## 连接方法

```
吉他  →  Pisound IN  →  Pisound OUT  →  音箱
```

Pisound 上有两个旋钮：**GAIN** 调节吉他的输入大小，**VOLUME** 调节声音的输出大小。

## 功能

- 内置 108 种效果：17 种过载与法兹、8 种音箱头和可移动麦克风的箱体、13 种延迟、14 种混响、17 种调制、10 种音高与合成器、10 种滤波、9 种动态、4 种均衡、循环录音等。
- 来自 [TONE3000](https://www.tone3000.com) 的真实音箱与单块模型（支持 Neural Amp Modeler 的 A1、A2 和自定义模型，以及 AIDA-X 和 Proteus），以及最长 30 秒的箱体与空间脉冲响应。
- 最多 16 个模块，顺序随意；最多 128 个预设。
- 从转换器到转换器 1.3 ms；效果链较大时每多用一个核心增加 0.7 ms。
- 自动识别任何琴弦的调音器。
- Tap 速度：延迟和调制可以跟随速度。

## 操作

- **按钮**：按下即可开关效果。按住一秒可以配对手机或蓝牙 MIDI 控制器。
- 手机上的 **StomPi Control**：搭建效果链、调节旋钮、保存预设、在 TONE3000 上寻找音色，以及调音。
- 来自 Pisound MIDI 输入或蓝牙控制器的 **MIDI**：Program Change 载入预设，Control Change 64 拍击速度，MIDI 时钟设置速度，其他按键开关效果。

## 发现问题？

请发送邮件至 [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net)。StomPi 是个人项目，欢迎反馈问题，但不接受代码贡献。

想了解内部实现，请看[开发文档](../docs/development.md)（英文）。

## 许可证

StomPi 采用 [GPL-3.0](../../LICENSE) 许可证，任何人都可以免费使用，包括用于演出。如果分发修改后的版本，必须以相同的许可证公开其源代码。StomPi 不提供任何担保，使用风险由您自行承担。

---

<sub>Raspberry Pi 是 Raspberry Pi Ltd 的商标，Pisound 是 Blokas 的产品。StomPi 与这两家公司无关。</sub>
