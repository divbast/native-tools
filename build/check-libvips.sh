#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# check-libvips VIPS EXPECT: the check a libvips variant's build must pass,
# run in the variant's stage on VIPS, the vips program it built, which
# must run as it is, its libvips found. What libvips was built with must
# be exactly EXPECT, the variant's variants/<variant>.expect: first
# `vips --vips-config` as it prints it, then a line "foreign:", then
# `vips -l foreign`, the classes of loaders and savers, with each line cut
# after the class's nickname in parentheses, its indent kept, so that a
# description or a flag libvips reworded does not count and a loader or
# saver more or less does.
#
# On a difference it prints the unified diff from EXPECT to what was
# built, which applies to EXPECT as a patch: read each line of it first.
set -euo pipefail
export LC_ALL=C

FAILED=0

fail() {
	echo "ERROR: ${1}" >&2
	FAILED=1
}

if (($# != 2)); then
	echo "ERROR: usage: check-libvips VIPS EXPECT, VIPS the vips program the build made" >&2
	exit 2
fi
vips="${1}"
expect="${2}"
work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT

if [[ ! -f "${expect}" ]]; then
	fail "${expect} does not exist: what libvips was built with is checked against variants/<variant>.expect"
fi

if ! "${vips}" --vips-config >"${work}/built"; then
	fail "vips --vips-config failed"
fi
echo foreign: >>"${work}/built"
if ! "${vips}" -l foreign >"${work}/foreign"; then
	fail "vips -l foreign failed"
fi
sed -E 's/^( *[A-Za-z0-9]+ \([a-z0-9_]+\)).*$/\1/' "${work}/foreign" >>"${work}/built"

if ((FAILED == 0)) && ! diff -u --label "${expect}" --label built "${expect}" "${work}/built" >&2; then
	fail "what vips reports, diffed above, is not ${expect}: an option or libvips itself changed what is built"
fi

exit "${FAILED}"
