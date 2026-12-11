#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# check-cpp-members VIPS_MAP CPP_MAP MEMBERS: a check of the archive
# members libvips-cpp.so.42's link takes, run in the libvips-seerr stage
# on the linker maps of libvips.so.42, VIPS_MAP, and of libvips-cpp.so.42,
# CPP_MAP, which the link writes with -Wl,--cref, so that CPP_MAP ends in
# its Cross Reference Table. meson gives libvips-cpp.so.42's link every
# archive libvips.so.42 links, and the linker takes from them a member
# that defines a symbol libvips-cpp.so.42's own code needs and nothing
# before it defined. Such a member is a second copy, beside
# libvips.so.42's, only when its archive is one libvips.so.42 links too,
# and it matters only when it defines a symbol that is not hidden: one
# another library could bind to, or that could bind in place of
# libvips.so.42's. A member whose symbols are all hidden stays inside
# libvips-cpp.so.42, as libgcc's helpers do in every shared object. It is
# still a copy of its own: any static state it holds, such as highway's
# abort handler in hwy_abort.cc.o, is libvips-cpp.so.42's alone, and
# setting it through libvips.so.42 does not reach it. So the rule is "no
# duplicate a library outside can see", not "no duplicate".
#
# It fails a member of CPP_MAP whose archive VIPS_MAP lists too, the
# same file by its real path, and that defines a global or weak symbol of
# default or protected visibility, with one ERROR line for each such
# symbol, naming the archive, the member, the symbol and the files the
# Cross Reference Table lists for it after the first, which defines it.
# The table does not mark a second definition, of a weak symbol for
# example, so such a file reads as a reference: the names are for a
# reader, and the check does not use them. It prints each other member to
# stdout, with why it is allowed.
#
# It reads every line of each map's "Archive member included" part that
# is not indented, and fails on any it does not know: in either map an
# absolute ARCHIVE(MEMBER), and in VIPS_MAP alone one of libvips' own
# objects, which meson puts under <library>.a.p/ and libvips.so.42 links
# whole. It fails too when VIPS_MAP lists no archive member, when CPP_MAP
# has no Cross Reference Table, for a member it cannot read, and for one
# whose symbol table, as readelf prints it, holds no global or weak
# symbol it defines. On success it writes MEMBERS, VIPS_MAP's
# ARCHIVE(MEMBER) lines, once each, for the stage's other checks, and
# otherwise leaves it untouched.
set -euo pipefail
export LC_ALL=C

if (($# != 3)); then
	echo "ERROR: usage: check-cpp-members VIPS_MAP CPP_MAP MEMBERS, the linker maps of libvips.so.42 and libvips-cpp.so.42 and the file to write libvips.so.42's archive members to" >&2
	exit 2
fi
vips_map="${1}"
cpp_map="${2}"
out="${3}"
work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT
FAILED=0

fail() {
	echo "ERROR: ${1}" >&2
	FAILED=1
}

# members MAP OWN prints each ARCHIVE(MEMBER) of MAP's "Archive member
# included" part, once, and fails on each line of it that is not
# indented and is neither that nor, when OWN is 1, one of libvips' own
# objects. The part ends at the next heading, a line that opens with a
# capital letter and a small one.
members() {
	local map="${1}" own="${2}" line
	awk '/^Archive member included/ {f = 1; next}
		/^[A-Z][a-z]/ {f = 0}
		f && /^[^ ]/' "${map}" >"${work}/lines"
	: >"${work}/found"
	while IFS= read -r line; do
		if [[ "${line}" =~ ^(/[^\ ()]+\.a\([^\ ()/]+\))(\ .*)?$ ]]; then
			echo "${BASH_REMATCH[1]}" >>"${work}/found"
		elif [[ "${own}" != 1 || ! "${line}" =~ ^[^\ /][^\ ]*\.a\.p/[^\ ]+\.o(\ .*)?$ ]]; then
			fail "${map}: unexpected line in its archive members: ${line}"
		fi
	done <"${work}/lines"
	sort -u "${work}/found"
}

members "${vips_map}" 1 >"${work}/vips"
if [[ ! -s "${work}/vips" ]]; then
	fail "${vips_map} lists no archive member: libvips.so.42's map was not read"
	exit 1
fi
: >"${work}/vips.archives"
while IFS= read -r line; do
	if ! realpath -e "${line%%(*}" >>"${work}/vips.archives"; then
		fail "${vips_map} names ${line%%(*}, which is not there"
	fi
done <"${work}/vips"
sort -u -o "${work}/vips.archives" "${work}/vips.archives"
if ! grep -qx 'Cross Reference Table' "${cpp_map}"; then
	fail "${cpp_map} has no Cross Reference Table: libvips-cpp.so.42 was not linked with -Wl,--cref"
	exit 1
fi
# The table, one line a file listed after the first: the symbol, a tab,
# the first file, which defines it, a tab, the other file.
awk '/^Cross Reference Table/ {f = 1; next}
	!f || /^Symbol / || NF == 0 {next}
	/^[^ ]/ {symbol = $0; sub(/ +[^ ]+$/, "", symbol); definer = $NF; next}
	{print symbol "\t" definer "\t" $1}' "${cpp_map}" >"${work}/cref"

members "${cpp_map}" 0 >"${work}/cpp"
while IFS= read -r line; do
	if [[ ! "${line}" =~ ^(/[^()]+\.a)\(([^()/]+)\)$ ]]; then
		fail "unexpected member line: ${line}"
		continue
	fi
	archive="${BASH_REMATCH[1]}"
	member="${BASH_REMATCH[2]}"
	if ! real=$(realpath -e "${archive}"); then
		fail "${line}: ${archive} is not there"
		continue
	fi
	if ! grep -Fqx "${real}" "${work}/vips.archives"; then
		echo "allowed: ${line}: libvips.so.42 links nothing of ${archive##*/}"
		continue
	fi
	if ! ar p "${archive}" "${member}" >"${work}/member" || ! readelf -C -sW "${work}/member" >"${work}/symbols"; then
		fail "${line} cannot be read"
		continue
	fi
	# Each symbol row, less an annotation such as [VARIANT_PCS] between
	# its visibility and its section: defined, global or weak, its
	# visibility, a tab, and its name, the rest of the row, as a
	# demangled name holds spaces.
	awk '$1 ~ /^[0-9]+:$/ && $5 ~ /^(GLOBAL|WEAK|UNIQUE)$/ {
		n = 7
		if ($n ~ /^\[/) {
			while (n < NF && $n !~ /\]$/) n++
			n++
		}
		if ($n == "UND") next
		name = $0
		for (i = 1; i <= n; i++) sub(/^ *[^ ]+/, "", name)
		sub(/^ +/, "", name)
		print $6 "\t" name
	}' "${work}/symbols" >"${work}/defined"
	if [[ ! -s "${work}/defined" ]]; then
		fail "${line}: readelf output not understood: it shows no global or weak symbol the member defines"
		continue
	fi
	if ! grep -E $'^(DEFAULT|PROTECTED)\t' "${work}/defined" | cut -f 2 >"${work}/exported"; then
		echo "allowed: ${line}: every symbol it defines is hidden"
		continue
	fi
	while IFS= read -r symbol; do
		refs=$(awk -F '\t' -v s="${symbol}" -v d="${line}" '$1 == s && $2 == d {printf "%s%s", sep, $3; sep = ", "}' "${work}/cref")
		fail "libvips-cpp.so.42 takes ${line}, whose archive libvips.so.42 links too, and it defines ${symbol}, which is not hidden, referenced by ${refs:-no file the Cross Reference Table lists}"
	done <"${work}/exported"
done <"${work}/cpp"
if ((FAILED == 0)); then
	cp "${work}/vips" "${out}"
fi
exit "${FAILED}"
