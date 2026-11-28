#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# check-ffmpeg BINDIR EXPECT [mka]: the check an ffmpeg variant's build
# must pass, run in the variant's stage on BINDIR, which holds the ffmpeg
# and ffprobe it built. ffmpeg's lists of what it was built with,
# demuxers, decoders, encoders, muxers, protocols, filters and bitstream
# filters, must be exactly EXPECT, the variant's variants/<variant>.expect;
# if those protocols hold tls, ffprobe's TLS must verify the peer's
# certificate by default; and with mka, ffmpeg must write a file named
# .mka.
#
# Each list is printed by a run of its own, in that order: ffmpeg prints
# the first list it is asked for, takes the next word as that option's
# argument, and exits. EXPECT is those runs' output, one after the other.
# On a difference it prints the unified diff from EXPECT to what was
# built, which applies to EXPECT as a patch: read each line of it first.
#
# The .mka file is the matroska_audio muxer's, which ffmpeg picks by that
# file name alone, as ffsubsync's audio copy names its output. EXPECT
# cannot show it: it prints as matroska, a name the Matroska muxer has
# too, and so does ffmpeg -h. So the stage of a variant whose app writes
# one passes mka, and nothing in the lists can drop the check. A second
# of silence, raw from /dev/zero, is copied into it.
set -euo pipefail
export LC_ALL=C

FAILED=0

fail() {
	echo "ERROR: ${1}" >&2
	FAILED=1
}

if (($# < 2 || $# > 3)) || [[ $# == 3 && "${3}" != mka ]]; then
	echo "ERROR: usage: check-ffmpeg BINDIR EXPECT [mka], BINDIR holding the built ffmpeg and ffprobe" >&2
	exit 2
fi
bindir="${1}"
expect="${2}"
mka="${3-}"
work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT

if [[ ! -f "${expect}" ]]; then
	fail "${expect} does not exist: the variant's lists are checked against variants/<variant>.expect"
fi

tls=
for list in -demuxers -decoders -encoders -muxers -protocols -filters -bsfs; do
	if ! "${bindir}/ffmpeg" -hide_banner "${list}" >"${work}/list"; then
		fail "ffmpeg ${list} failed"
	fi
	cat "${work}/list" >>"${work}/built"
	if [[ "${list}" == -protocols ]] && grep -Eq '^ +tls$' "${work}/list"; then
		tls=yes
	fi
done
if ((FAILED == 0)) && ! diff -u --label "${expect}" --label built "${expect}" "${work}/built" >&2; then
	fail "ffmpeg's lists, diffed above, are not ${expect}: a list or FFmpeg itself changed what is built"
fi

if [[ -n "${mka}" ]] && { ! "${bindir}/ffmpeg" -hide_banner -loglevel error -nostdin -f s16le -ar 8000 -ac 1 -t 1 -i /dev/zero \
	-c:a copy "${work}/copy.mka" || [[ ! -s "${work}/copy.mka" ]]; }; then
	fail "ffmpeg has no muxer for a .mka file name: matroska_audio, which ffsubsync's audio copy needs, is not built"
fi

if [[ -n "${tls}" ]]; then
	if ! "${bindir}/ffprobe" -hide_banner -h protocol=tls >"${work}/tls"; then
		fail "ffprobe -h protocol=tls failed"
	elif ! grep -qE '^ +-tls_verify +<boolean> .* \(default true\)$' "${work}/tls"; then
		fail "ffprobe's tls_verify does not default to true: TLS would accept any certificate"
	fi
fi

exit "${FAILED}"
