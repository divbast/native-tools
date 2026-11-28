#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# Writes RECORDS/build-info.txt (/records unless set), the record of which
# variant a carrier is and how it was built, beside the two the tool's own
# stage wrote there:
#
#   build-info.txt  this script's, one key=value a line:
#                     package    PACKAGE, the image it publishes to
#                     tag        TAG, its tag there
#                     arch       TARGETARCH, amd64 or arm64
#                     toolchain  TOOLCHAIN_IMAGE, by digest
#                     recipe     RECIPE_SHA256: the sha256 of what the
#                                variant's build reads, as
#                                native-tools-manifest -recipe computed it
#   needs.txt       check-elf's lines, one per ELF file
#   sbom.cdx.json   the CycloneDX components the tool was built from
#
# A -records stage runs it, with each input an ARG of that stage. A record
# set is whole or absent: nothing is written unless everything can be.
set -euo pipefail
export LC_ALL=C

OUT="${RECORDS:-/records}"
FAILED=0

fail() {
	echo "ERROR: ${1}" >&2
	FAILED=1
}

if [[ ! "${PACKAGE-}" =~ ^[a-z0-9]+$ ]]; then
	fail "PACKAGE is \"${PACKAGE-}\", not a package's name; the build passes it from variants/<variant>.env."
fi
if [[ ! "${TAG-}" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]]; then
	fail "TAG is \"${TAG-}\", not a tag; the build passes it from variants/<variant>.env."
fi
if [[ "${TARGETARCH-}" != amd64 && "${TARGETARCH-}" != arm64 ]]; then
	fail "TARGETARCH is \"${TARGETARCH-}\", not amd64 or arm64; the stage declares it, and BuildKit sets it."
fi
if [[ ! "${TOOLCHAIN_IMAGE-}" =~ @sha256:[0-9a-f]{64}$ ]]; then
	fail "TOOLCHAIN_IMAGE is \"${TOOLCHAIN_IMAGE-}\", which names no digest."
fi
if [[ ! "${RECIPE_SHA256-}" =~ ^[0-9a-f]{64}$ ]]; then
	fail "RECIPE_SHA256 is \"${RECIPE_SHA256-}\", not a sha256; build.yml and just build-variant pass what native-tools-manifest -recipe prints for the variant."
fi
if [[ ! -s "${OUT}/needs.txt" ]]; then
	fail "${OUT}/needs.txt is missing or empty; the tool's stage appends check-elf's line for each ELF file there."
fi
if [[ ! -s "${OUT}/sbom.cdx.json" ]]; then
	fail "${OUT}/sbom.cdx.json is missing or empty; the tool's stage writes the components it built there."
fi
if [[ -e "${OUT}/build-info.txt" ]]; then
	fail "${OUT}/build-info.txt already exists; records are written once, by one build."
fi
if ((FAILED)); then
	exit 1
fi

# Written beside the record and renamed into place once complete.
staging=$(mktemp "${OUT}/.build-info.XXXXXX")
trap 'rm -f "${staging}"' EXIT
printf 'package=%s\ntag=%s\narch=%s\ntoolchain=%s\nrecipe=%s\n' \
	"${PACKAGE}" "${TAG}" "${TARGETARCH}" "${TOOLCHAIN_IMAGE}" "${RECIPE_SHA256}" >"${staging}"
chmod 0644 "${staging}"
mv "${staging}" "${OUT}/build-info.txt"
echo "records for ${PACKAGE}:${TAG} (${TARGETARCH}) written to ${OUT}"
