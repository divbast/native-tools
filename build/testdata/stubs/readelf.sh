#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# Stands in for readelf in checks_test.go. Each binary the test hands
# check-elf is a file holding the name of a case under testdata/readelf/,
# or the absolute path of a directory laid out as one, whose h.txt, d.txt
# and lW.txt are what GNU readelf 2.44 printed for -h, -d and -lW of a
# binary built that way in DHI's Debian 13 toolchain, and rW.txt, for -rW,
# what it printed for an object file of a static archive.
set -euo pipefail

flag="${1#-}"
case "${flag}" in
h | d | lW | rW) ;;
*)
	echo "stub readelf: no answer for -${flag}" >&2
	exit 2
	;;
esac
answers=$(<"${2:?the binary to read}")
if [[ "${answers}" != /* ]]; then
	answers="${STUB_READELF:?the directory of readelf answers}/${answers}"
fi
cat "${answers}/${flag}.txt"
