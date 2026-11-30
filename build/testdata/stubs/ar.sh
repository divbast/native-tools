#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# Stands in for ar in checks_test.go, for `ar p ARCHIVE MEMBER` alone. Each
# archive the test hands check-pic is a directory whose files are its
# members; each member holds the name of a case under testdata/readelf/,
# which the readelf stub answers for. A member that is not there fails, as
# ar does.
set -euo pipefail

if [[ $# -ne 3 || "${1}" != p ]]; then
	echo "stub ar: no answer for $*" >&2
	exit 2
fi
if [[ ! -f "${2}/${3}" ]]; then
	echo "ar: ${3}: not found in archive" >&2
	exit 1
fi
cat "${2}/${3}"
