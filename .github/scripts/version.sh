#!/bin/sh
# Reads the existing tags and prints the next version: the date in Korea and a
# hexadecimal number that starts at 1 every day, as in v2026.12.21-a.
set -eu
day=v$(TZ=Asia/Seoul date +%Y.%m.%d)
last=0
for number in $(sed -n "s/^$day-\([0-9a-f]\{1,\}\)\$/\1/p"); do
	[ $((0x$number)) -le $last ] || last=$((0x$number))
done
printf '%s-%x\n' "$day" $((last + 1))
