#!/bin/sh
# Makes out/stompi.img, ready to be written to an SD card: one FAT32 partition
# with stompi, the boot files of the Raspberry Pi 5 and the licenses.
# VERSION, if set, is written to version.txt on the card.
# Needs Go, curl and mtools.
set -eu
cd "$(dirname "$0")/../.."
card=$PWD/out/card img=$PWD/out/stompi.img
start=2048 size=129024 # sectors
rm -rf "$card" "$img"
mkdir -p "$card/licenses"
cp LICENSE "$card/licenses/stompi.txt"
cd firmware

go tool raspi5 build -o "$card" .
go tool raspi5 firmware -o "$card" boot >/dev/null

go list -e -deps -tags tamago -f '{{with .Module}}{{.Path}} {{.Dir}}{{end}}' . | sort -u |
while read -r path dir; do
	[ "$path" = github.com/jeonghyeon-net/stompi/firmware ] || cp "$dir/LICENSE" "$card/licenses/$(basename "$path").txt"
done
raw=https://raw.githubusercontent.com
curl -fsSL "$raw/golang/go/$(go env GOVERSION)/LICENSE" -o "$card/licenses/go.txt"
firmware=65b6a5a78b5b8e9e9f1832ade0bb8749bca72c98
curl -fsSL "$raw/raspberrypi/firmware/$firmware/boot/COPYING.linux" -o "$card/licenses/linux.txt"
cat > "$card/licenses/README.txt" <<END
The .dtb files come from Linux for the Raspberry Pi, under the license in
linux.txt. Their source: https://github.com/raspberrypi/linux
The files themselves: https://github.com/raspberrypi/firmware/tree/$firmware/boot
kernel_2712.img is stompi, under the license in stompi.txt. Its source:
https://github.com/jeonghyeon-net/stompi
The other files here are the licenses of the software it contains.
END
chmod -R u+w "$card"
echo "${VERSION:-development}" > "$card/version.txt"

dd if=/dev/zero of="$img" bs=512 count=0 seek=$((start + size)) 2>/dev/null
# partition table: one entry, type 0x0c (FAT32), from sector 2048, 129024 long
printf '\000\376\377\377\014\376\377\377\000\010\000\000\000\370\001\000' | dd of="$img" bs=1 seek=446 conv=notrunc 2>/dev/null
printf '\125\252' | dd of="$img" bs=1 seek=510 conv=notrunc 2>/dev/null
mformat -i "$img@@1M" -F -c 1 -T $size -H $start -h 255 -s 63 -v STOMPI ::
mcopy -i "$img@@1M" -s -Q "$card"/* ::
