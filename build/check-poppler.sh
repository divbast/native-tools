#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# check-poppler PDFTOHTML VERSION PDF TEXT: the check a poppler variant's
# build must pass, run in its stage on PDFTOHTML, the pdftohtml it built,
# which must run as it is, its libraries found. VERSION is poppler's
# release, 26.11.0 for its tag poppler-26.11.0.
#
# pdftohtml -v must name VERSION, on a line of its own. And pdftohtml must
# convert PDF as changedetection.io runs it, `pdftohtml -stdout - -s
# out.pdf -i`, the PDF on stdin and the HTML on stdout: the HTML must hold
# each line of TEXT, the fixture's text as pdftohtml writes it, its HTML
# escapes among them. It runs in a directory of its own, which it removes.
set -euo pipefail
export LC_ALL=C

FAILED=0

fail() {
	echo "ERROR: ${1}" >&2
	FAILED=1
}

if (($# != 4)); then
	echo "ERROR: usage: check-poppler PDFTOHTML VERSION PDF TEXT, PDFTOHTML the pdftohtml the build made" >&2
	exit 2
fi
pdftohtml="${1}"
want="pdftohtml version ${2}"
pdf="${3}"
text="${4}"
if [[ ! -s "${text}" ]]; then
	echo "ERROR: ${text} is empty or missing: it holds the text the fixture's HTML must hold" >&2
	exit 2
fi
if [[ ! -f "${pdftohtml}" || ! -x "${pdftohtml}" ]]; then
	fail "${pdftohtml} is not an executable file: the build made no pdftohtml there"
	exit "${FAILED}"
fi
work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT

# pdftohtml prints its version to stderr
if ! banner=$("${pdftohtml}" -v 2>&1); then
	fail "pdftohtml -v failed"
elif ! grep -Fxq "${want}" <<<"${banner}"; then
	fail "pdftohtml -v printed \"${banner//$'\n'/ }\", which names no ${want}"
fi

if ! (cd "${work}" && "${pdftohtml}" -stdout - -s out.pdf -i) <"${pdf}" >"${work}/out.html"; then
	fail "pdftohtml -stdout - -s out.pdf -i failed on the fixture ${pdf}"
else
	while IFS= read -r line; do
		if ! grep -Fq -- "${line}" "${work}/out.html"; then
			fail "the HTML pdftohtml wrote for ${pdf} holds no line ${line}"
		fi
	done <"${text}"
fi

exit "${FAILED}"
