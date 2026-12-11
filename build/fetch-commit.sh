#!/usr/bin/env bash
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# fetch-commit URL COMMIT TAG DEST: fetches one pinned source, as every
# stage that builds from a git repository does. It fetches COMMIT alone
# from URL into DEST, and git checks the content against that hash. It
# then asks URL for TAG separately, peeled, since an annotated tag names
# a tag object and a lightweight one the commit itself. TAG must name
# COMMIT, so a tag moved or deleted upstream fails the build. Last, it
# removes DEST/.git, so that a build reads its version from the source,
# not from git.
#
# Each call to URL is tried again after each delay in FETCH_COMMIT_DELAYS,
# 10, 30 and 90 seconds unless set, and fails once the last try fails.
set -euo pipefail
shopt -s inherit_errexit

fail() {
	echo "ERROR: ${1}" >&2
	exit 1
}

if (($# != 4)); then
	echo "ERROR: usage: fetch-commit URL COMMIT TAG DEST" >&2
	exit 2
fi
url="${1}"
commit="${2}"
tag="${3}"
dest="${4}"
if [[ ! "${commit}" =~ ^[0-9a-f]{40}$ ]]; then
	fail "COMMIT is \"${commit}\", not a full commit"
fi
if [[ -z "${tag}" ]]; then
	fail "TAG is empty: every pinned commit is checked against its tag"
fi
read -ra delays <<<"${FETCH_COMMIT_DELAYS-10 30 90}"

retry() {
	local delay
	for delay in "${delays[@]}"; do
		if "$@"; then
			return 0
		fi
		sleep "${delay}"
	done
	"$@"
}

git init -q "${dest}"
git -C "${dest}" remote add origin "${url}"
# retry returns each try's status itself, and needs no -e within it
# shellcheck disable=SC2310
if ! retry git -C "${dest}" fetch -q --depth 1 origin "${commit}"; then
	fail "${url} has no commit ${commit}, or could not be reached"
fi
git -C "${dest}" checkout -q --detach FETCH_HEAD
head=$(git -C "${dest}" rev-parse HEAD)
if [[ "${head}" != "${commit}" ]]; then
	fail "${url} gave the commit ${head}, not ${commit}"
fi
# retry returns each try's status itself, and needs no -e within it
# shellcheck disable=SC2310
if ! refs=$(retry git -C "${dest}" ls-remote origin "refs/tags/${tag}" "refs/tags/${tag}^{}"); then
	fail "${url} could not be asked for its tag ${tag}"
fi
tagged=$(awk -v tag="refs/tags/${tag}" \
	'$2 == tag "^{}" { peeled = $1 } $2 == tag { plain = $1 } END { print (peeled != "" ? peeled : plain) }' <<<"${refs}")
if [[ "${tagged}" != "${commit}" ]]; then
	fail "${url}'s tag ${tag} names '${tagged}', the Containerfile pins ${commit}"
fi
rm -rf "${dest}/.git"
