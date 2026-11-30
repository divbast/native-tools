#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# check-pic MEMBERS: the check each archive member a shared object's link
# takes must pass, run in a tool's stage on MEMBERS, a file of lines
# ARCHIVE(MEMBER), as the "Archive member included" part of the link's
# map lists them. Each member must be position-independent code: none of
# its relocations, outside its debugging sections, may be of a type a
# shared object cannot take, which code built without -fPIC carries. On
# amd64 those are R_X86_64_32, R_X86_64_32S, R_X86_64_16, R_X86_64_8 and
# R_X86_64_TPOFF32, thread-local storage in the local-exec model; on
# arm64, R_AARCH64_ABS32, R_AARCH64_ABS16, the R_AARCH64_MOVW_UABS_* and
# R_AARCH64_MOVW_SABS_* types and the R_AARCH64_TLSLE_* types, the
# local-exec model again. amd64's linker refuses every one of them in a
# shared object; arm64's takes the local-exec ones, and the library then
# reads another module's thread-local storage when it is loaded late, as
# Node loads sharp. So the check holds both architectures to the same rule.
#
# On success it prints nothing. On failure it prints one ERROR line for
# each member that fails, with each type it found, and for each line of
# MEMBERS it cannot read.
set -euo pipefail
export LC_ALL=C

if (($# != 1)); then
	echo "ERROR: usage: check-pic MEMBERS, a file of ARCHIVE(MEMBER) lines from a linker map" >&2
	exit 2
fi
members="${1}"
work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT
FAILED=0

fail() {
	echo "ERROR: ${1}" >&2
	FAILED=1
}

if [[ ! -s "${members}" ]]; then
	fail "${members} lists no archive member: the link's map was not read"
	exit 1
fi
bad='^R_X86_64_(32|32S|16|8|TPOFF32)$|^R_AARCH64_(ABS32|ABS16|MOVW_UABS_.*|MOVW_SABS_.*|TLSLE_.*)$'
while IFS= read -r line; do
	if [[ ! "${line}" =~ ^(/[^()]+\.a)\(([^()/]+)\)$ ]]; then
		fail "\"${line}\" is not ARCHIVE(MEMBER)"
		continue
	fi
	archive="${BASH_REMATCH[1]}"
	member="${BASH_REMATCH[2]}"
	if ! ar p "${archive}" "${member}" >"${work}/member" || ! readelf -rW "${work}/member" >"${work}/relocations"; then
		fail "${line} cannot be read"
		continue
	fi
	found=$(awk -v bad="${bad}" '
		/^Relocation section / { debug = ($3 ~ /debug/) }
		!debug && $3 ~ bad { types[$3] = 1 }
		END { for (t in types) printf "%s ", t }' "${work}/relocations")
	if [[ -n "${found}" ]]; then
		fail "${line} is not position-independent code: it has relocations ${found% } a shared object cannot take"
	fi
done <"${members}"
exit "${FAILED}"
