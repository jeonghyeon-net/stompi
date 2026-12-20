<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../assets/banner-dark.svg">
    <img alt="Pisound를 끼운 라즈베리파이 5" src="../assets/banner-light.svg" width="800">
  </picture>
</p>

<p align="center">라즈베리파이 5로 만드는 기타 멀티 이펙터</p>

<p align="center"><a href="../README.md">English</a> · <b>한국어</b> · <a href="README.ja.md">日本語</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a></p>

stompi는 작은 보드 두 개로 만드는 기타 페달입니다. 라즈베리파이 5가 이펙트 소리를 만들고, 그 위에 끼운 Pisound에 기타와 앰프를 연결합니다.

## 진행 상황

**아직 초기 단계입니다.** 지금은 켜지기만 하고 소리는 나지 않아서 설치할 것이 없습니다. 연주할 수 있는 첫 버전이 나오면 설치 방법을 이곳에 안내하겠습니다.

## 준비물

| 부품 | 용도 |
|---|---|
| [라즈베리파이 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | 이펙트 소리를 만듭니다 |
| [Pisound](https://blokas.io/pisound/) | 기타와 앰프를 연결합니다 |
| microSD 카드 | stompi를 담습니다 |
| 라즈베리파이 5용 전원 어댑터 | 두 보드에 전원을 공급합니다 |
| 기타 케이블 2개 (6.35mm) | 기타와 Pisound, Pisound와 앰프를 잇습니다 |

## 연결 방법

```
기타  →  Pisound IN  →  Pisound OUT  →  앰프
```

Pisound에는 노브가 두 개 있습니다. **GAIN**은 기타가 들어가는 크기를, **VOLUME**은 소리가 나오는 크기를 조절합니다.

## 문제를 발견했다면

[kim@jeonghyeon.net](mailto:kim@jeonghyeon.net)으로 알려 주세요. stompi는 개인 프로젝트라 제보는 환영하지만 코드 기여는 받지 않습니다.

내부가 궁금하다면 [개발 문서](../docs/development.md)(영어)를 참고하세요.

---

<sub>Raspberry Pi는 Raspberry Pi Ltd의 상표이고 Pisound는 Blokas의 제품입니다. stompi는 두 회사와 관련이 없습니다.</sub>
