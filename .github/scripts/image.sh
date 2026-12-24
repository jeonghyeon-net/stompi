#!/bin/sh
# Makes .github/build/stompi.img, ready to be written to an SD card: one FAT32 partition
# with stompi, the boot files of the Raspberry Pi 5, the firmware of its Wi-Fi
# chip and the licenses. Also makes .github/build/stompi.update, stompi alone, for pedals
# that have it already. VERSION, if set, becomes the version.
# Needs Go, curl and mtools.
set -eu
cd "$(dirname "$0")/../.."
build=$PWD/.github/build card=$build/card image=$build/stompi.img
start=2048 size=129024 # sectors
rm -rf "$card" "$image"
mkdir -p "$card/licenses"
cp LICENSE "$card/licenses/stompi.txt"
cd firmware

go generate ./internal/circuit
go tool raspi5 build -ldflags "-X main.version=${VERSION:-development}" -o "$card" ./cmd/entrypoint
gzip -9nc "$card/kernel_2712.img" >"$build/stompi.update"
# Updates need the names that boot.go describes.
sed -i.old /^kernel=/d "$card/config.txt" && rm "$card/config.txt.old"
(cat "$card/config.txt" && echo kernel=kernel8.img) >"$card/tryboot.txt"
go tool raspi5 firmware -o "$card" boot >/dev/null
go tool raspi5 firmware -o "$card/wifi" wifi >/dev/null

go list -e -deps -tags tamago -f '{{with .Module}}{{.Path}} {{.Dir}}{{end}}' ./cmd/entrypoint | sort -u |
	while read -r path folder; do
		[ "$path" = github.com/jeonghyeon-net/stompi/firmware ] || cp "$folder"/LICENSE* "$card/licenses/$(echo "$path" | tr / -).txt"
	done
raw=https://raw.githubusercontent.com
curl -fsSL "$raw/golang/go/$(go env GOVERSION)/LICENSE" -o "$card/licenses/go.txt"
firmware=65b6a5a78b5b8e9e9f1832ade0bb8749bca72c98
curl -fsSL "$raw/raspberrypi/firmware/$firmware/boot/COPYING.linux" -o "$card/licenses/linux.txt"
wifi=323b1ec66b69c7b8f0f5cfa47e282d085b2e129e
curl -fsSL "$raw/RPi-Distro/firmware-nonfree/$wifi/debian/copyright" -o "$card/licenses/wifi.txt"
cat >"$card/licenses/README.txt" <<END
The .dtb files come from Linux for the Raspberry Pi, under the license in
linux.txt. Their source: https://github.com/raspberrypi/linux
The files themselves: https://github.com/raspberrypi/firmware/tree/$firmware/boot
The files in wifi are the firmware of the Wi-Fi chip, under the license of
Cypress in wifi.txt: https://github.com/RPi-Distro/firmware-nonfree/tree/$wifi
kernel_2712.img is stompi, under the license in stompi.txt. Its source:
https://github.com/jeonghyeon-net/stompi
The other files here are the licenses of the software it contains.
END
chmod -R u+w "$card"

dd if=/dev/zero of="$image" bs=512 count=0 seek=$((start + size)) 2>/dev/null
# partition table: one entry, type 0x0c (FAT32), from sector 2048, 129024 long
printf '\000\376\377\377\014\376\377\377\000\010\000\000\000\370\001\000' | dd of="$image" bs=1 seek=446 conv=notrunc 2>/dev/null
printf '\125\252' | dd of="$image" bs=1 seek=510 conv=notrunc 2>/dev/null
mformat -i "$image@@1M" -F -c 1 -T $size -H $start -h 255 -s 63 -v STOMPI ::
mcopy -i "$image@@1M" -s -Q "$card"/* ::
