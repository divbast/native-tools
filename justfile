# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

set shell := ["mise", "exec", "--", "bash", "-euo", "pipefail", "-c"]

import? '.ci/just/common.just'

ENGINE := env_var_or_default("ENGINE", "docker")

# Tool versions live in mise.toml

default:
    @just --list

# Fetch divbast/ci at the commit the workflows pin, then install the toolchain
setup: ci-checkout
    #!/usr/bin/env bash
    # Not through the mise exec shell: this is what installs what it runs
    set -euo pipefail
    mise install

# Fetch divbast/ci at the commit the workflows pin, into .ci, and nothing else
ci-checkout:
    #!/usr/bin/env bash
    # Not through the mise exec shell, which would first install what is missing
    set -euo pipefail
    # The one commit the workflows call divbast/ci at, spelt in any case
    uses="^[[:space:]]*(-[[:space:]]+)?uses:[[:space:]]*[\"']?divbast/ci/[^@[:space:]\"']+@[^[:space:]\"'#]+"
    sha=$(grep -hoiE "${uses}" .github/workflows/*.y*ml | sed 's/.*@//' | sort -u | paste -sd ' ' - || true)
    if [[ ! "${sha}" =~ ^[0-9a-f]{40}$ ]]; then
        echo "ci-checkout: the workflows must call divbast/ci at one full commit SHA, not at: ${sha:-none}" >&2
        exit 1
    elif [[ "$(git -C .ci rev-parse HEAD 2>/dev/null || true)" == "${sha}" ]]; then
        echo "ci-checkout: .ci is already at ${sha}"
        exit 0
    fi
    changed=$([[ ! -e .ci/.git ]] || git -C .ci status --porcelain)
    if [[ -n "${changed}" ]]; then
        printf 'ci-checkout: moving .ci to %s would carry its own changes across, or stop on them; save or discard them first:\n%s\n' "${sha}" "${changed}" >&2
        exit 1
    fi
    git init -q .ci
    git -C .ci fetch -q --depth 1 https://github.com/divbast/ci "${sha}"
    git -C .ci checkout -q FETCH_HEAD && rm -rf .ci/bin

# Build one variant's carrier for this machine's architecture, as
# localhost/native-tools:VARIANT, from variants/VARIANT.env
build-variant VARIANT:
    #!/usr/bin/env bash
    # One script, not a shell per line, so that the loop below can run
    set -euo pipefail
    VARIANT={{ quote(VARIANT) }}
    # native-tools-buildargs refuses a variant file that breaks a rule,
    # sets one of the Containerfile's pins or an ARG no stage declares. It
    # prints the stage to build with -target, and otherwise one build
    # argument per line: a value may hold spaces, never a newline.
    target=$(mise exec -- go run ./cmd/native-tools-buildargs -target "${VARIANT}")
    out=$(mise exec -- go run ./cmd/native-tools-buildargs "${VARIANT}")
    # The recipe the records stage writes down, from the command build.yml
    # takes it from: the sha256 of what this variant's build reads.
    recipe=$(mise exec -- go run ./cmd/native-tools-manifest -recipe "${VARIANT}")
    # ci's checkout is the named build context divbast-ci, from which the
    # stages copy apt-locked, as build.yml passes it.
    args=(--target "${target}" --build-arg "RECIPE_SHA256=${recipe}" --build-context divbast-ci=.ci)
    while IFS= read -r arg; do
        args+=(--build-arg "${arg}")
    done <<<"${out}"
    {{ ENGINE }} build "${args[@]}" -t "localhost/native-tools:${VARIANT}" -f Containerfile .

# Build one variant's carrier, whose build checks what it holds. An
# ffmpeg variant's stage runs build/check-ffmpeg.sh, which holds its lists
# to variants/VARIANT.expect, a TLS it builds to verifying the peer by
# default and, where its stage asks, its muxers to one for .mka, or a
# build of ffprobe alone to ffprobe's lists and no ffmpeg, and prints the
# diff to read when the lists differ. A libvips variant's stage runs
# build/check-libvips.sh, which holds what vips reports it was built with
# to variants/VARIANT.expect. A mediainfo variant's stage runs build/check-mediainfo.sh, and
# this then runs mediainfo and loads libmediainfo.so.0 through ctypes again
# in the Python 3.13 runtime, from /usr/local/mediainfo, where knowit looks
# for them. A resvg variant's stage holds resvg to the pinned release and to
# glibc's libraries and libgcc_s. A poppler variant's stage runs
# build/check-poppler.sh, and this
# then runs pdftohtml again in the Python 3.15 runtime, from
# /usr/local/bin, its /lib at /usr/local/lib/poppler. A variant with no check is refused before anything is
# built.
check-variant VARIANT:
    #!/usr/bin/env bash
    set -euo pipefail
    VARIANT={{ quote(VARIANT) }}
    case "${VARIANT}" in
    ffmpeg-* | libvips-* | mediainfo-* | poppler-* | resvg-*) ;;
    *)
        echo "check-variant: no check for ${VARIANT}" >&2
        exit 1
        ;;
    esac
    {{ just_executable() }} build-variant "${VARIANT}"
    if [[ "${VARIANT}" == ffmpeg-* || "${VARIANT}" == libvips-* ]]; then
        echo "check-variant: ${VARIANT}'s build holds it to variants/${VARIANT}.expect, and passed"
        exit 0
    fi
    if [[ "${VARIANT}" == resvg-* ]]; then
        echo "check-variant: ${VARIANT}'s build holds it to its release and to the libraries it may need, and passed"
        exit 0
    fi
    if [[ "${VARIANT}" == poppler-* ]]; then
        {{ just_executable() }} _check-poppler-runtime "${VARIANT}"
        exit 0
    fi
    {{ just_executable() }} _check-mediainfo-runtime "${VARIANT}"

# A mediainfo variant's carrier, built, run where Bazarr runs it: in the
# Python 3.13 runtime, mounted at /usr/local/mediainfo, where knowit looks.
# mediainfo must name the Containerfile's MediaInfoLib, and ctypes must
# load libmediainfo.so.0 and get a handle from MediaInfo_New.
_check-mediainfo-runtime VARIANT:
    #!/usr/bin/env bash
    set -euo pipefail
    VARIANT={{ quote(VARIANT) }}
    runtime=$(sed -n 's/^ARG RUNTIME_PYTHON313=//p' Containerfile)
    want="MediaInfoLib - v$(sed -n 's/^ARG MEDIAINFOLIB_VERSION=v//p' Containerfile)"
    run=({{ ENGINE }} run --rm --network none --mount "type=image,source=localhost/native-tools:${VARIANT},target=/usr/local/mediainfo")
    banner=$("${run[@]}" --entrypoint /usr/local/mediainfo/bin/mediainfo "${runtime}" --Version) || true
    loaded=$("${run[@]}" --entrypoint python3 "${runtime}" -c "import ctypes; l=ctypes.CDLL('/usr/local/mediainfo/lib/libmediainfo.so.0'); print(bool(l.MediaInfo_New()))") || true
    failed=0
    if ! grep -Fxq "${want}" <<<"${banner}"; then
        printf 'check-variant: in %s, mediainfo --Version printed "%s", not %s\n' "${runtime}" "${banner}" "${want}" >&2
        failed=1
    fi
    if [[ "${loaded}" != True ]]; then
        echo "check-variant: in ${runtime}, ctypes printed \"${loaded}\" for libmediainfo.so.0's MediaInfo_New, not True" >&2
        failed=1
    fi
    if ((failed)); then
        exit 1
    fi
    echo "check-variant: ${VARIANT}'s mediainfo prints ${want}, and ctypes loads its libmediainfo.so.0 in ${runtime%%@*}"

# A poppler variant's carrier, built, run where changedetection.io runs
# pdftohtml: in an image built FROM the Python 3.15 runtime that copies
# /pdftohtml to /usr/local/bin/pdftohtml and /lib to /usr/local/lib/poppler,
# as the app's image does, run with no LD_LIBRARY_PATH. A build, not a
# mount, so that Docker and Podman both run it. The runtime's loader, asked
# to list what pdftohtml maps, must map each library of
# /usr/local/lib/poppler from there, through pdftohtml's RUNPATH;
# pdftohtml -v must name the Containerfile's poppler; and pdftohtml must
# turn the fixture PDF on stdin into HTML holding the fixture's text, as
# changedetection.io runs it.
_check-poppler-runtime VARIANT:
    #!/usr/bin/env bash
    set -euo pipefail
    VARIANT={{ quote(VARIANT) }}
    runtime=$(sed -n 's/^ARG RUNTIME_PYTHON315=//p' Containerfile)
    want="pdftohtml version $(sed -n 's/^ARG POPPLER_VERSION=poppler-//p' Containerfile)"
    carrier="localhost/native-tools:${VARIANT}"
    image="localhost/native-tools:${VARIANT}-runtime"
    context=$(mktemp -d)
    trap '{{ ENGINE }} rmi "${image}" >/dev/null 2>&1 || true; rm -rf "${context}"' EXIT
    printf '%s\n' "FROM ${runtime}" \
        "COPY --from=${carrier} /pdftohtml /usr/local/bin/pdftohtml" \
        "COPY --from=${carrier} /lib/ /usr/local/lib/poppler/" >"${context}/Containerfile"
    {{ ENGINE }} build -q -t "${image}" -f "${context}/Containerfile" "${context}" >/dev/null
    container=({{ ENGINE }} run --rm -i --network none)
    run=("${container[@]}" --entrypoint /usr/local/bin/pdftohtml "${image}")
    python=("${container[@]}" --entrypoint python3 "${image}" -I -c)
    list="import glob, os
    l = glob.glob('/usr/lib/*-linux-gnu/ld-linux-*.so.*')[0]
    os.execv(l, [l, '--list', '/usr/local/bin/pdftohtml'])"
    links="import os
    d = '/usr/local/lib/poppler'
    print('\n'.join(sorted(n for n in os.listdir(d) if os.path.islink(os.path.join(d, n)))))"
    mapped=$("${python[@]}" "${list}" </dev/null) || true
    shipped=$("${python[@]}" "${links}" </dev/null) || true
    banner=$("${run[@]}" -v 2>&1 </dev/null) || true
    html=$("${run[@]}" -stdout - -s out.pdf -i <build/testdata/poppler/fixture.pdf) || true
    failed=0
    if [[ -z "${shipped}" ]]; then
        echo "check-variant: in ${runtime}, /usr/local/lib/poppler holds no soname link" >&2
        failed=1
    fi
    while IFS= read -r soname; do
        from="${soname} => /usr/local/bin/../lib/poppler/${soname} "
        if [[ -n "${soname}" ]] && ! grep -Fq "${from}" <<<"${mapped}"; then
            printf 'check-variant: in %s, pdftohtml does not map %s from %s through its RUNPATH\n' \
                "${runtime}" "${soname}" /usr/local/lib/poppler >&2
            failed=1
        fi
    done <<<"${shipped}"
    if ! grep -Fxq "${want}" <<<"${banner}"; then
        printf 'check-variant: in %s, pdftohtml -v printed "%s", not %s\n' \
            "${runtime}" "${banner}" "${want}" >&2
        failed=1
    fi
    while IFS= read -r line; do
        if ! grep -Fq -- "${line}" <<<"${html}"; then
            printf "check-variant: in %s, pdftohtml's HTML for the fixture holds no line %s\n" \
                "${runtime}" "${line}" >&2
            failed=1
        fi
    done <build/testdata/poppler/expected.txt
    if ((failed)); then
        exit 1
    fi
    printf "check-variant: %s's pdftohtml maps %s through its RUNPATH, prints %s, %s %s\n" \
        "${VARIANT}" /usr/local/lib/poppler "${want}" \
        "and turns the fixture into its HTML in" "${runtime%%@*}"

# Every lint gate and the Go tests: CI runs this recipe, so the tests gate
# every pull request. BuildKit's own checks run in every build instead, as
# the Containerfile's check directive makes each warning an error: they
# read each base image's metadata from dhi.io, which answers nothing
# without the login ci's lint job does not have. divbast-apt-lock -check
# needs no network: it fails unless apt.lock.json is in its generator's
# layout and was written for apt.toml as it is.
lint:
    {{ just_executable() }} ci-fresh actions-check workflow-audit actionlint shell-lint go-lint go-test reuse-lint ci-tools
    hadolint Containerfile
    .ci/bin/divbast-apt-lock -check

# The Go tests alone
test:
    {{ just_executable() }} go-test

# Every gate. Run before committing
ci: lint
