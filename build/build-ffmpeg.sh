#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# build-ffmpeg [SWITCH...]: configures, builds and installs FFmpeg from
# the source in the working directory, as every ffmpeg variant's stage
# does, with that stage's own configure switches, SWITCH: the libraries
# it installed, the licence they need, and what it turns off.
#
# Its inputs are the stage's ARGs, which a RUN sees in its environment:
#
#   TARGETARCH             amd64 or arm64
#   FFMPEG_VERSION         the release tag, nX.Y, that both programs
#                          must name
#   FFMPEG_ENABLE_<LIST>   the variant's lists, each of configure's names
#                          joined by commas, for DEMUXERS, DECODERS,
#                          ENCODERS, MUXERS, PARSERS, BSFS, FILTERS and
#                          PROTOCOLS
#
# It writes ffmpeg and ffprobe, which make writes stripped, to OUT/bin
# (OUT is /out unless set), FFmpeg's LICENSE.md and the COPYING file of
# the licence configure reports to OUT/doc/ffmpeg, and that licence's
# SPDX identifier to the file SPDX (/tmp/spdx unless set).
#
# Everything is off, nothing is found by autodetection, and there are no
# devices, so nothing is built but what a list or a SWITCH names, and
# what that needs. Each name goes to configure as an option of its own,
# since configure warns of a name it does not know only when nothing else
# in its list matches, and any warning fails the build: a component a new
# FFmpeg renamed, dropped or gated would otherwise vanish without a word.
# An empty list fails too, as a variant that left a family out.
# --toolchain=hardened is FFmpeg's own FORTIFY_SOURCE, stack protector,
# PIE and full RELRO; its FORTIFY_SOURCE is level 2, which the CFLAGS read
# after it raise to 3, as unrar's build sets. nasm is not in DHI's
# repository, so amd64 builds without FFmpeg's x86 assembly; arm64's needs
# none. Both programs must name the release they were built from.
set -euo pipefail
shopt -s extglob

OUT="${OUT:-/out}"
SPDX="${SPDX:-/tmp/spdx}"

fail() {
	echo "ERROR: ${1}" >&2
	exit 1
}

version="${FFMPEG_VERSION-}"
version="${version#n}"
if [[ ! "${version}" =~ ^[0-9]+(\.[0-9]+)*$ ]]; then
	fail "FFMPEG_VERSION is \"${FFMPEG_VERSION-}\", not a release tag such as n9.1"
fi

case "${TARGETARCH-}" in
amd64) asm=(--disable-x86asm) ;;
arm64) asm=() ;;
*) fail "no FFmpeg build for TARGETARCH \"${TARGETARCH-}\": amd64 and arm64 only" ;;
esac

opts=()
for family in demuxer decoder encoder muxer parser bsf filter protocol; do
	list="FFMPEG_ENABLE_${family^^}S"
	if [[ -z "${!list-}" ]]; then
		fail "the variant enables no ${family}: ${list} is empty or unset"
	fi
	IFS=, read -ra names <<<"${!list}"
	for name in "${names[@]}"; do
		opts+=("--enable-${family}=${name}")
	done
done

./configure \
	--disable-everything --disable-autodetect --disable-avdevice \
	--disable-programs --enable-ffmpeg --enable-ffprobe --disable-doc --disable-debug \
	--enable-static --disable-shared \
	"$@" \
	"${opts[@]}" \
	--toolchain=hardened \
	"--extra-cflags=-U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3" \
	"${asm[@]}" |
	tee configure.log
if grep -n '^WARNING' configure.log >&2; then
	fail "configure warned, above: a component it names is not built. Fix the variant's lists for this FFmpeg."
fi

# The licence configure reports is the one the SBOM and the notices give,
# by its SPDX id and FFmpeg's COPYING file for it.
reported=$(sed -n 's/^License: //p' configure.log)
case "${reported}" in
"GPL version 3 or later") spdx=GPL-3.0-or-later copying=COPYING.GPLv3 ;;
"GPL version 2 or later") spdx=GPL-2.0-or-later copying=COPYING.GPLv2 ;;
"LGPL version 3 or later") spdx=LGPL-3.0-or-later copying=COPYING.LGPLv3 ;;
"LGPL version 2.1 or later") spdx=LGPL-2.1-or-later copying=COPYING.LGPLv2.1 ;;
*) fail "configure reports the licence \"${reported}\", which this script does not ship the notices of" ;;
esac

jobs=$(nproc)
make -j"${jobs}"
install -D -m 0755 -t "${OUT}/bin" ffmpeg ffprobe
install -D -m 0644 -t "${OUT}/doc/ffmpeg" LICENSE.md "${copying}"
# Each program's banner, with the year its copyright starts in.
for program in ffmpeg:2000 ffprobe:2007; do
	since="${program#*:}"
	program="${program%:*}"
	banner=$("${OUT}/bin/${program}" -hide_banner -version | sed -n 1p)
	if [[ "${banner}" != "${program} version ${version} Copyright (c) ${since}-"+([0-9])" the FFmpeg developers" ]]; then
		fail "${program} -version prints \"${banner}\", not ${program} version ${version}"
	fi
done
echo "${spdx}" >"${SPDX}"
