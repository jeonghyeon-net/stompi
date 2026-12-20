# stompi

Guitar multi-effects pedal in Go, running bare metal on a Raspberry Pi 5 with Pisound.

Work in progress: for now it says hello.

```sh
export QEMU=/path/to/qemu-raspi5/qemu-system-aarch64
go tool raspi5 run .                               # in the emulator
go tool raspi5 try root@raspberrypi.local .        # once on a Pi that runs Linux
```

It is built on [go-raspi5](https://github.com/jeonghyeon-net/go-raspi5) and tested in [qemu-raspi5](https://github.com/jeonghyeon-net/qemu-raspi5).
