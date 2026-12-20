<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/banner-dark.svg">
    <img alt="装有 Pisound 的树莓派 5" src="../assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">用树莓派 5 打造的吉他综合效果器</p>

<p align="center"><a href="../README.md">English</a> · <a href="README.ko.md">한국어</a> · <a href="README.ja.md">日本語</a> · <b>简体中文</b> · <a href="README.zh-TW.md">繁體中文</a></p>

stompi 是一款由两块小电路板组成的吉他效果器。树莓派 5 负责生成效果，吉他和音箱则接到装在它上面的 Pisound。

## 项目进度

**项目仍处于早期阶段。** 目前只能启动，还不会发出声音，因此暂时没有可安装的版本。第一个可以演奏的版本完成后，安装方法会写在这里。

## 所需物品

| 部件 | 用途 |
|---|---|
| [树莓派 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | 生成效果 |
| [Pisound](https://blokas.io/pisound/) | 连接吉他和音箱 |
| microSD 卡 | 存放 stompi |
| 树莓派 5 电源适配器 | 为两块电路板供电 |
| 两根吉他线（6.35 mm） | 连接吉他与 Pisound、Pisound 与音箱 |

## 连接方法

```
吉他  →  Pisound IN  →  Pisound OUT  →  音箱
```

Pisound 上有两个旋钮：**GAIN** 调节吉他的输入大小，**VOLUME** 调节声音的输出大小。

## 发现问题？

请发送邮件至 [kim@jeonghyeon.net](mailto:kim@jeonghyeon.net)。stompi 是个人项目，欢迎反馈问题，但不接受代码贡献。

想了解内部实现，请看[开发文档](../docs/development.md)（英文）。

---

<sub>Raspberry Pi 是 Raspberry Pi Ltd 的商标，Pisound 是 Blokas 的产品。stompi 与这两家公司无关。</sub>
