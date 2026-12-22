#!/bin/sh
# Each package is named after its folder, with _ for the - between the words:
# internal/bluetooth-low-energy is package bluetooth_low_energy. cspell finds
# words written together. Needs the environment of TamaGo, as mise run lint
# gives it.
set -eu
cd "$(dirname "$0")/../../firmware"
go list -f '{{.Dir}} {{.Name}}' ./... | while read -r path name; do
	folder=$(basename "$path")
	case $folder in *[!a-z0-9-]*)
		echo "$path: a folder name has only a-z, 0-9 and -" >&2
		exit 1
		;;
	esac
	want=$(echo "$folder" | tr - _)
	if [ "$name" != main ] && [ "$name" != "$want" ]; then
		echo "$path: package $name, but the folder asks for $want" >&2
		exit 1
	fi
done
