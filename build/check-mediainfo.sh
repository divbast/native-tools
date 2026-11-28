#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# check-mediainfo BINDIR LIBDIR VERSION: the check a mediainfo variant's
# build must pass, run in the mediainfo stage on BINDIR, which holds the
# mediainfo it built, and LIBDIR, which holds its libmediainfo.so.0.
# VERSION is MediaInfoLib's release, 26.10 for its tag v26.10.
#
# Bazarr's knowit reads media files through either: it loads
# libmediainfo.so.0 through ctypes first, and runs mediainfo when it
# cannot. So mediainfo --Version must name MediaInfoLib at VERSION, which
# the program is built with; and python3 must load the library through
# ctypes, as knowit does, get a handle from MediaInfo_New, and the library
# must report the same version through MediaInfo_Option, as knowit asks it.
#
# Both must also read a real file: a WAV this writes, a tenth of a second
# of 8 kHz mono 16-bit PCM silence, 1644 bytes. mediainfo --Output=JSON,
# as knowit runs it, must find the Wave format and an Audio track in PCM,
# and the library must open it and read that track's Format as PCM.
set -euo pipefail
export LC_ALL=C

FAILED=0

fail() {
	echo "ERROR: ${1}" >&2
	FAILED=1
}

if (($# != 3)); then
	echo "ERROR: usage: check-mediainfo BINDIR LIBDIR VERSION, BINDIR holding the built mediainfo and LIBDIR its libmediainfo.so.0" >&2
	exit 2
fi
bindir="${1}"
lib="${2}/libmediainfo.so.0"
want="MediaInfoLib - v${3}"
work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT

# RIFF, the WAVE fmt chunk (PCM, 1 channel, 8000 Hz, 16000 bytes a
# second, 2-byte frames, 16 bits) and a data chunk of 1600 bytes.
sample="${work}/sample.wav"
printf 'RIFF\x64\x06\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x40\x1f\x00\x00\x80\x3e\x00\x00\x02\x00\x10\x00data\x40\x06\x00\x00' >"${sample}"
head -c 1600 /dev/zero >>"${sample}"

if ! banner=$("${bindir}/mediainfo" --Version); then
	fail "mediainfo --Version failed"
elif ! grep -Fxq "${want}" <<<"${banner}"; then
	fail "mediainfo --Version printed \"${banner//$'\n'/ }\", which names no ${want}"
fi

if ! json=$("${bindir}/mediainfo" --Output=JSON "${sample}"); then
	fail "mediainfo --Output=JSON failed on a WAV file"
elif ! grep -Fq '"Format":"Wave"' <<<"${json}"; then
	fail "mediainfo --Output=JSON reports no Wave format for a WAV file"
elif ! grep -Fq '{"@type":"Audio","Format":"PCM"' <<<"${json}"; then
	fail "mediainfo --Output=JSON reports no Audio track in PCM for a WAV file"
fi

loader='
import ctypes, sys
lib = ctypes.CDLL(sys.argv[1])
lib.MediaInfo_New.restype = ctypes.c_void_p
lib.MediaInfo_Option.argtypes = [ctypes.c_void_p, ctypes.c_wchar_p, ctypes.c_wchar_p]
lib.MediaInfo_Option.restype = ctypes.c_wchar_p
lib.MediaInfo_Open.argtypes = [ctypes.c_void_p, ctypes.c_wchar_p]
lib.MediaInfo_Open.restype = ctypes.c_size_t
lib.MediaInfo_Get.argtypes = [ctypes.c_void_p, ctypes.c_int, ctypes.c_size_t, ctypes.c_wchar_p, ctypes.c_int, ctypes.c_int]
lib.MediaInfo_Get.restype = ctypes.c_wchar_p
handle = lib.MediaInfo_New()
print(lib.MediaInfo_Option(handle, "Info_Version", "") if handle else "")
# Stream_Audio is 2 and Info_Text 1, in MediaInfoDLL.h
print(lib.MediaInfo_Get(handle, 2, 0, "Format", 1, 0) if handle and lib.MediaInfo_Open(handle, sys.argv[2]) else "")
'
if ! out=$(python3 -I -c "${loader}" "${lib}" "${sample}"); then
	fail "python3 cannot load ${lib} through ctypes, or find MediaInfo_New and MediaInfo_Option in it"
else
	{
		read -r reported || true
		read -r format || true
	} <<<"${out}"
	if [[ -z "${reported}" ]]; then
		fail "${lib} reports nothing: MediaInfo_New gave no handle, or MediaInfo_Option no version"
	elif [[ "${reported}" != "${want}" ]]; then
		fail "${lib} reports ${reported}, not ${want}"
	elif [[ "${format}" != PCM ]]; then
		fail "${lib} reads the sample's audio Format as \"${format}\", not PCM: MediaInfo_Open or MediaInfo_Get failed on a WAV file"
	fi
fi

exit "${FAILED}"
