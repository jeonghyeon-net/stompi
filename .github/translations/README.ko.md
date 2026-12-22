<p align="center">
  <img alt="StomPi: Pisound를 끼운 라즈베리파이 5와 폰의 StomPi Control" src="../assets/banner.svg" width="800">
</p>

<p align="center">라즈베리파이 5로 만드는 기타 멀티 이펙터</p>

<p align="center"><a href="../README.md">English</a> · <b>한국어</b> · <a href="README.ja.md">日本語</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a></p>

StomPi는 작은 보드 두 개로 만드는 기타 페달입니다. 라즈베리파이 5가 이펙트 소리를 만들고, 그 위에 끼운 Pisound에 기타와 앰프를 연결합니다.

## 진행 상황

개발 중입니다. 이펙트는 동작하지만 아직 무대에서 연주해 보지는 않았습니다.

## 준비물

| 부품 | 용도 |
|---|---|
| [라즈베리파이 5](https://www.raspberrypi.com/products/raspberry-pi-5/) | 이펙트 소리를 만듭니다 |
| [Pisound](https://blokas.io/pisound/) | 기타와 앰프를 연결합니다 |
| microSD 카드 | StomPi를 담습니다 |
| 라즈베리파이 5용 전원 어댑터 | 두 보드에 전원을 공급합니다 |
| 기타 케이블 2개 (6.35mm) | 기타와 Pisound, Pisound와 앰프를 잇습니다 |

## 설치하기

1. [**stompi.img.xz**](https://github.com/jeonghyeon-net/stompi/releases/latest/download/stompi.img.xz)를 내려받습니다. 압축은 풀지 않아도 됩니다.
2. 컴퓨터에 [Raspberry Pi Imager](https://www.raspberrypi.com/software/)를 설치하고 microSD 카드를 꽂습니다.
3. Imager에서 장치로 **Raspberry Pi 5**를 고릅니다. 운영체제는 **사용자 정의 사용**을 누르고 내려받은 파일을 고릅니다.
4. microSD 카드를 골라 쓰기를 시작합니다. 설정을 바꾸겠냐고 물으면 건너뜁니다.
5. 카드를 라즈베리파이 5에 꽂고 전원을 켭니다.

새 버전이 나오면 파일을 다시 받아 카드에 한 번 더 쓰면 됩니다.

## 연결 방법

```
기타  →  Pisound IN  →  Pisound OUT  →  앰프
```

Pisound에는 노브가 두 개 있습니다. **GAIN**은 기타가 들어가는 크기를, **VOLUME**은 소리가 나오는 크기를 조절합니다.

## 할 수 있는 것

- 내장 이펙트 108종: 드라이브와 퍼즈 17종, 앰프 8종과 마이크를 옮길 수 있는 스피커 캐비닛, 딜레이 13종, 리버브 14종, 모듈레이션 17종, 피치와 신스 10종, 필터 10종, 다이내믹 9종, 이퀄라이저 4종, 루퍼 등
- [TONE3000](https://www.tone3000.com)에서 받는 실제 앰프와 페달 모델(Neural Amp Modeler의 A1, A2, 커스텀 전부와 AIDA-X, Proteus), 그리고 30초까지의 캐비닛·공간 임펄스 응답
- 블럭은 원하는 순서로 16개까지, 프리셋은 128개까지
- 컨버터에서 컨버터까지 1.3ms. 체인이 커서 코어를 더 쓰면 하나마다 0.7ms가 늘어납니다
- 어떤 줄이든 스스로 찾는 튜너
- 탭 템포: 딜레이와 모듈레이션이 템포를 따라갈 수 있습니다

## 조작

- **버튼**: 누르면 이펙트를 켜거나 끕니다. 1초 동안 누르고 있으면 폰이나 블루투스 MIDI 컨트롤러를 연결할 수 있습니다.
- 폰의 **StomPi Control**: 체인을 짜고, 노브를 돌리고, 프리셋을 저장하고, TONE3000에서 톤을 찾고, 튜닝합니다.
- Pisound의 MIDI 입력이나 블루투스 컨트롤러로 받는 **MIDI**: Program Change는 프리셋을 불러오고, Control Change 64는 템포를 탭하고, MIDI 클럭은 템포를 맞추고, 그 밖의 누름은 이펙트를 켜거나 끕니다.

## 문제를 발견했다면

[kim@jeonghyeon.net](mailto:kim@jeonghyeon.net)으로 알려 주세요. StomPi는 개인 프로젝트라 제보는 환영하지만 코드 기여는 받지 않습니다.

내부가 궁금하다면 [개발 문서](../docs/development.md)(영어)를 참고하세요.

## 라이선스

StomPi는 [GPL-3.0](../../LICENSE)을 따르며, 공연을 포함해 누구나 무료로 쓸 수 있습니다. 고친 버전을 배포하려면 그 소스 코드도 같은 라이선스로 공개해야 합니다. 어떤 보증도 하지 않으며, 사용에 따른 책임은 사용자에게 있습니다.

---

<sub>Raspberry Pi는 Raspberry Pi Ltd의 상표이고 Pisound는 Blokas의 제품입니다. StomPi는 두 회사와 관련이 없습니다.</sub>
