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
    args=(--target "${target}" --build-arg "RECIPE_SHA256=${recipe}")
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
# for them. A variant with no check is refused before anything is built.
check-variant VARIANT:
    #!/usr/bin/env bash
    set -euo pipefail
    VARIANT={{ quote(VARIANT) }}
    case "${VARIANT}" in
    ffmpeg-* | libvips-* | mediainfo-*) ;;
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

# Every lint gate and the Go tests: CI runs this recipe, so the tests gate
# every pull request. BuildKit's own checks run in every build instead, as
# the Containerfile's check directive makes each warning an error: they
# read each base image's metadata from dhi.io, which answers nothing
# without the login ci's lint job does not have.
lint:
    {{ just_executable() }} ci-fresh actions-check workflow-audit actionlint shell-lint go-lint go-test reuse-lint
    hadolint Containerfile

# The Go tests alone
test:
    {{ just_executable() }} go-test

# Every gate. Run before committing
ci: lint
