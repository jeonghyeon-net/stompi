<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/banner-dark.svg">
    <img alt="stompi: Pisound를 끼운 라즈베리파이 5" src="assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">라즈베리파이 5로 만드는 기타 멀티 이펙터. 운영체제 없이 Go만으로 동작합니다.</p>

<p align="center"><a href="README.md">English</a> · <b>한국어</b> · <a href="README.ja.md">日本語</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a></p>

stompi는 라즈베리파이 5와 오디오 보드 [Pisound](https://blokas.io/pisound/)로 만드는 기타 페달입니다. 리눅스 대신 바로 시작하므로 소리가 운영체제를 기다릴 일이 없습니다. [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5)를 기반으로 합니다.

이제 막 시작한 프로젝트입니다. 지금은 부팅해서 인사만 하고, 이펙트는 앞으로 추가합니다.

## 시작하기

[Go](https://go.dev/dl/)와 에뮬레이터 [qemu-raspi5](https://github.com/jeonghyeon-net/qemu-raspi5)가 필요합니다. 보드가 없어도 됩니다.

```sh
git clone https://github.com/jeonghyeon-net/stompi && cd stompi
export QEMU=/path/to/qemu-raspi5/qemu-system-aarch64
go tool raspi5 run .
```

실행하면 이렇게 나옵니다.

```
Hello from stompi: go1.27.5, 4 cores, 45.5 °C
```

## 라즈베리파이 5에서 실행하기

라즈베리파이에 이미 리눅스가 설치되어 있다면 root SSH 접속으로 한 번만 실행해 볼 수 있습니다. stompi의 출력을 보여 준 뒤 다시 리눅스로 돌아갑니다.

```sh
go tool raspi5 try root@raspberrypi.local .
```

SD 카드로 시작하려면 카드를 FAT32로 포맷하고 부팅 파일과 stompi를 넣습니다. <code>/Volumes/CARD</code>는 카드의 경로입니다.

```sh
go tool raspi5 firmware -o /Volumes/CARD boot
go tool raspi5 build -o /Volumes/CARD .
```

출력은 두 HDMI 포트 사이에 있는 작은 디버그 UART 커넥터로 나옵니다. 속도는 115200 baud입니다.

---

Raspberry Pi는 Raspberry Pi Ltd의 상표이고 Pisound는 Blokas의 제품입니다. 이 프로젝트는 두 회사와 관련이 없습니다.
