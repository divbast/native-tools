#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# check-elf BINARY PATH [CARRIER_ROOT]: the check every ELF file a carrier
# holds must pass, run in a tool's stage on BINARY, the file as built, which
# the carrier holds at PATH. BINARY must be position-independent, bound at
# load (BIND_NOW), with a read-only relocation table (RELRO), and need no
# library that one of the runtime trees under RUNTIMES (/runtimes, as the
# check-elf stage lays them out) does not ship: aspnetcore, node22,
# python3.13 and python3.15, exactly those, one per consumer's runtime. A
# tree ships a library when it holds a file of exactly its name in usr/lib
# or usr/lib/<triplet>, where the loader looks. A library the carrier ships
# itself needs no tree to: it is shipped when CARRIER_ROOT/lib holds a file
# of exactly its name, CARRIER_ROOT being the root the carrier's files are
# staged under.
#
# On success it prints one line, PATH and then each library BINARY needs,
# in the order its dynamic section lists them, one space apart: the line
# /records/needs.txt takes, so a tool's stage appends it there. On failure
# it prints nothing on stdout, and one ERROR line on stderr for each fault.
set -euo pipefail
export LC_ALL=C

FAILED=0

fail() {
	echo "ERROR: ${1}" >&2
	FAILED=1
}

if (($# != 2 && $# != 3)); then
	echo "ERROR: usage: check-elf BINARY PATH [CARRIER_ROOT], PATH being where the carrier holds BINARY" >&2
	exit 2
fi
bin="${1}"
path="${2}"
carrier="${3-}"
runtimes="${RUNTIMES:-/runtimes}"

if [[ ! -f "${bin}" ]]; then
	fail "${bin} is not a file."
fi
if [[ "${path}" != /* ]]; then
	fail "${path}, where the carrier holds ${bin}, is not an absolute path."
elif [[ "${path}" == /records/* ]]; then
	fail "${path} is under /records/, which holds the carrier's records, not its binaries."
fi
expected=(aspnetcore node22 python3.13 python3.15)
found=()
for tree in "${runtimes}"/*/; do
	if [[ -d "${tree}" ]]; then
		tree="${tree%/}"
		found+=("${tree##*/}")
	fi
done
if [[ "${found[*]-}" != "${expected[*]}" ]]; then
	fail "the runtime trees under ${runtimes} are \"${found[*]-}\", not aspnetcore, node22, python3.13 and python3.15, one per consumer's runtime; copy the check-elf stage in first."
fi
trees=()
for name in "${expected[@]}"; do
	trees+=("${runtimes}/${name}")
done
if ((FAILED)); then
	exit 1
fi

if ! header=$(readelf -h "${bin}") || ! dynamic=$(readelf -d "${bin}") || ! segments=$(readelf -lW "${bin}"); then
	echo "ERROR: readelf cannot read ${bin} as an ELF file." >&2
	exit 1
fi
if ! grep -q 'Type: *DYN' <<<"${header}"; then
	fail "${bin} is not position-independent."
fi
if ! grep -Eq 'BIND_NOW|FLAGS_1.* NOW' <<<"${dynamic}"; then
	fail "${bin} is not bound at load (BIND_NOW)."
fi
if ! grep -q GNU_RELRO <<<"${segments}"; then
	fail "${bin} has no RELRO segment."
fi
needed=$(sed -n 's/.*(NEEDED).*\[\(.*\)\]$/\1/p' <<<"${dynamic}")
needs=()
while IFS= read -r lib; do
	if [[ -n "${lib}" ]]; then
		needs+=("${lib}")
	fi
done <<<"${needed}"
for lib in "${needs[@]}"; do
	if [[ "${lib}" == */* ]]; then
		fail "${bin} needs ${lib}, a path, not a library's name."
		continue
	fi
	# A library the carrier holds itself, by its exact name
	if [[ -n "${carrier}" && (-e "${carrier}/lib/${lib}" || -L "${carrier}/lib/${lib}") ]]; then
		continue
	fi
	for tree in "${trees[@]}"; do
		# By its exact name, in usr/lib or usr/lib/<triplet>
		shipped=0
		for dir in "${tree}/usr/lib" "${tree}"/usr/lib/*-linux-gnu; do
			if [[ -e "${dir}/${lib}" || -L "${dir}/${lib}" ]]; then
				shipped=1
			fi
		done
		if ((! shipped)); then
			fail "${bin} needs ${lib}, which the ${tree##*/} runtime does not ship."
		fi
	done
done
if ((FAILED)); then
	exit 1
fi
printf '%s\n' "${path}${needs[*]:+ ${needs[*]}}"
