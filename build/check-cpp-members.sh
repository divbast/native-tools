#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# check-cpp-members VIPS_MAP CPP_MAP: a check of the archive members
# libvips-cpp.so.42's link takes, run in the libvips-seerr stage on the
# linker maps of libvips.so.42, VIPS_MAP, and of libvips-cpp.so.42,
# CPP_MAP, which the link writes with -Wl,--cref, so that CPP_MAP ends in
# its Cross Reference Table. meson gives libvips-cpp.so.42's link every
# archive libvips.so.42 links, and the linker takes from them a member
# that defines a symbol libvips-cpp.so.42's own code needs and nothing
# before it defined. Such a member is a second copy, beside
# libvips.so.42's, only when its archive is one libvips.so.42 links too,
# and it matters only when it defines a symbol that is not hidden: one
# another library could bind to, or that could bind in place of
# libvips.so.42's. A member whose symbols are all hidden stays inside
# libvips-cpp.so.42, as libgcc's helpers do in every shared object.
#
# It fails a member of CPP_MAP whose archive VIPS_MAP lists too and that
# defines a global or weak symbol of default or protected visibility,
# with one ERROR line for each such symbol, naming the archive, the
# member, the symbol and each file that references it, as the Cross
# Reference Table lists them. It prints each other member to stdout, with
# why it is allowed. It also fails when VIPS_MAP lists no member, which
# means the map was not read, when CPP_MAP has no Cross Reference Table,
# and for a member it cannot read.
set -euo pipefail
export LC_ALL=C

if (($# != 2)); then
	echo "ERROR: usage: check-cpp-members VIPS_MAP CPP_MAP, the linker maps of libvips.so.42 and libvips-cpp.so.42" >&2
	exit 2
fi
vips_map="${1}"
cpp_map="${2}"
work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT
FAILED=0

fail() {
	echo "ERROR: ${1}" >&2
	FAILED=1
}

# members MAP prints each ARCHIVE(MEMBER) of MAP's "Archive member
# included" part, once.
members() {
	awk '/^Archive member included/ {f = 1; next}
		/^(Discarded input sections|Allocating common symbols|Memory Configuration)/ {f = 0}
		f' "${1}" | grep -oE '^/[^ (]+\.a\([^()]+\)' | sort -u || true
}

members "${vips_map}" >"${work}/vips"
if [[ ! -s "${work}/vips" ]]; then
	fail "${vips_map} lists no archive member: libvips.so.42's map was not read"
	exit 1
fi
sed 's/(.*//' "${work}/vips" | sort -u >"${work}/vips.archives"
if ! grep -qx 'Cross Reference Table' "${cpp_map}"; then
	fail "${cpp_map} has no Cross Reference Table: libvips-cpp.so.42 was not linked with -Wl,--cref"
	exit 1
fi
# The table, one line a reference: the symbol, a tab, the file that
# defines it, a tab, a file that references it, or nothing.
awk '/^Cross Reference Table/ {f = 1; next}
	!f || /^Symbol / || NF == 0 {next}
	/^[^ ]/ {symbol = $0; sub(/ +[^ ]+$/, "", symbol); definer = $NF; print symbol "\t" definer "\t"; next}
	{print symbol "\t" definer "\t" $1}' "${cpp_map}" >"${work}/cref"

members "${cpp_map}" >"${work}/cpp"
while IFS= read -r line; do
	[[ "${line}" =~ ^(/[^()]+\.a)\(([^()/]+)\)$ ]]
	archive="${BASH_REMATCH[1]}"
	member="${BASH_REMATCH[2]}"
	if ! grep -Fqx "${archive}" "${work}/vips.archives"; then
		echo "allowed: ${line}: libvips.so.42 links nothing of ${archive##*/}"
		continue
	fi
	if ! ar p "${archive}" "${member}" >"${work}/member" || ! readelf -C -sW "${work}/member" >"${work}/symbols"; then
		fail "${line} cannot be read"
		continue
	fi
	# Defined, global or weak, and not hidden: the name is the rest of
	# the line after the seventh field, as a demangled name holds spaces.
	awk '$1 ~ /^[0-9]+:$/ && $7 != "UND" && $5 ~ /^(GLOBAL|WEAK|UNIQUE)$/ && $6 ~ /^(DEFAULT|PROTECTED)$/ {
		name = $0; for (i = 1; i <= 7; i++) sub(/^ *[^ ]+/, "", name); sub(/^ +/, "", name); print name }' \
		"${work}/symbols" >"${work}/exported"
	if [[ ! -s "${work}/exported" ]]; then
		echo "allowed: ${line}: every symbol it defines is hidden"
		continue
	fi
	while IFS= read -r symbol; do
		refs=$(awk -F '\t' -v s="${symbol}" -v d="${line}" '$1 == s && $2 == d && $3 != "" {printf "%s%s", sep, $3; sep = ", "}' "${work}/cref")
		fail "libvips-cpp.so.42 takes ${line}, whose archive libvips.so.42 links too, and it defines ${symbol}, which is not hidden, referenced by ${refs:-no file the Cross Reference Table lists}"
	done <"${work}/exported"
done <"${work}/cpp"
exit "${FAILED}"
