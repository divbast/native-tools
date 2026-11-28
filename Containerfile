# check=error=true
# SPDX-License-Identifier: BSD-2-Clause
# SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

# The native tools divbast's images run, each built here from source and
# published as a carrier: an image FROM scratch holding the tool's files
# and the records of how they were built, which an app copies from by
# digest. Every variant is one file, variants/<package>-<tag>.env, whose
# TARGET names the carrier stage below and whose other lines are its build
# arguments. The directive above makes every BuildKit check an error in
# every build, since the lint runs none: they read each base image's
# metadata from dhi.io, which answers nothing without a login.
#
# A tool adds three stages, and nothing else in this file changes:
#
#   FROM toolchain AS <tool>
#     builds the tool, its files under /out/ at the paths the carrier holds
#     them at; then `COPY --from=check-elf / /` and, for every ELF file,
#     `check-elf /out/<path> /<path> >>/records/needs.txt`; then writes
#     /records/sbom.cdx.json, the CycloneDX components it built, each with
#     its version, licence and source (a SHA-256 under hashes, or a commit
#     under pedigree.commits), one of them named for the package
#   FROM <tool> AS <tool>-records
#     declares PACKAGE, TAG, TARGETARCH, TOOLCHAIN_IMAGE and
#     RECIPE_SHA256, copies build/records.sh in and runs it, which writes
#     /records/build-info.txt
#   FROM scratch AS <tool>-carrier
#     `COPY --from=<tool> /out/ /`, `COPY --from=<tool>-records /records/
#     /records/`, and the image's source and description labels
#
# build/containerfile_test.go holds each variant's TARGET to that shape,
# and RECIPE_SHA256 to the -records stages. A variant's recipe is what its
# build reads, its stage chain from TARGET back, as native-tools-manifest
# -recipe computes it, so an edit to one tool's stage republishes only that
# tool's variants.

# The toolchain every tool's stage builds in: Docker Hardened Images'
# Python 3.13 -dev image, Debian 13 with a shell and apt, and python3 for
# writing each SBOM. Every consumer's runtime is DHI's Debian 13 too, so a
# tool built here links against the glibc and libraries they ship. By tag
# and digest; Renovate moves it, within 3.13.
ARG TOOLCHAIN_IMAGE=dhi.io/python:3.13.18-debian13-dev@sha256:b0ca86f74c08861459092190d71bac669e7f7147c19939719c13f4d245b2f0ed
# The runtime of each image that copies a tool from here, the newest of
# each consumer's: Bazarr's Python 3.13, SABnzbd's and Calibre's Python
# 3.15, and the ASP.NET Core runtime Sonarr, Radarr and Lidarr run on.
# Nothing is built on them: check-elf reads their trees, so that no binary
# needs a library one of them does not ship. So their stages, named
# runtime-*, which only the check-elf stage may read, are in no variant's
# recipe: a runtime bump reruns the checks and publishes nothing. Renovate
# moves each within its release, which moves here with its consumers'.
ARG RUNTIME_PYTHON313=dhi.io/python:3.13.18-debian13@sha256:607658e54ee1c9beb363e18d1db131cc7a8c361768c09523c435fc635e84c759
ARG RUNTIME_PYTHON315=dhi.io/python:3.15.2-debian13@sha256:41eb92496c2685833535984843c609368fa6e2b98dade88056ba425850288ba8
ARG RUNTIME_ASPNETCORE=dhi.io/aspnetcore:10.0.15-debian13@sha256:42d16f3607c75121f0b2316c94eb8dbaba3a7d63d87b6a3ca7246d7264eaac17

# unrar's source, as RARLAB names its tarball, which is a counter, not
# unrar's version: the version is in the source's version.hpp. Renovate
# moves the tarball's name from the newest of RARLAB's page links, betas
# included, and empties the checksum, which go run ./cmd/divbast-pins
# fills with the sha256 of the tarball RARLAB serves then, since RARLAB
# publishes none of its own. ADD holds the download to it. The two stay
# adjacent and in this order.
ARG UNRAR_VERSION=7.3.2
ARG UNRAR_SHA256=f61a1160d6e2ebbda2ad353c8e82f62ab4312f97fde23c6c2c982d25e0014f99
# FFmpeg's source, a release tag and the commit it names: Renovate moves
# the two in one PR, from FFmpeg's release tags, and its regex needs them
# adjacent and in this order. The ffmpeg stage fetches the commit and
# checks the tag still names it.
ARG FFMPEG_VERSION=n9.1
ARG FFMPEG_COMMIT=74e4393595cf2b5857f0da925c4e0dd74ea306e5

FROM ${RUNTIME_PYTHON313} AS runtime-python313
FROM ${RUNTIME_PYTHON315} AS runtime-python315
FROM ${RUNTIME_ASPNETCORE} AS runtime-aspnetcore

# The tools every build stage below uses, from DHI's own repository alone:
# Debian's sources are deleted first, so apt takes nothing DHI does not
# build, and fails on anything it lacks rather than falling back. Each
# package is pinned, one name=version a line, which Renovate's manager
# reads, to DHI's build. DHI deletes a superseded build, so a pin can fail
# the build until Renovate's PR moves it. A tool's stage installs what it
# alone needs the same way.
FROM ${TOOLCHAIN_IMAGE} AS toolchain
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN rm /etc/apt/sources.list.d/debian.sources \
    && apt-get update \
    && apt-get install -y --no-install-recommends \
        binutils=2.44-3+deb13u0+dhi10 \
        g++=4:14.2.0-1+deb13u0+dhi0 \
        gcc=4:14.2.0-1+deb13u0+dhi0 \
        git=1:2.47.3-0+deb13u1+dhi3 \
        make=4.4.1-2+deb13u0+dhi1 \
        pkgconf=1.8.1-4+deb13u0+dhi1 \
    && rm -rf /var/lib/apt/lists/*

# The check each ELF file a carrier holds must pass, with the runtime trees
# it reads: position-independent, bound at load, with a read-only
# relocation table, and needing no library any consumer's runtime does not
# ship. On its own, FROM scratch, so a tool's stage copies it in after its
# build: a change to it or a runtime reruns the checks, never a build.
FROM scratch AS check-elf
COPY --from=runtime-python313 /usr/lib /runtimes/python3.13/usr/lib
COPY --from=runtime-python315 /usr/lib /runtimes/python3.15/usr/lib
COPY --from=runtime-aspnetcore /usr/lib /runtimes/aspnetcore/usr/lib
COPY --chmod=0755 build/check-elf.sh /usr/local/bin/check-elf

# unrar, RARLAB's own, built from the tarball held to its sha256, with a
# stack protector, FORTIFY_SOURCE, PIE and full RELRO; upstream's
# -std=c++11 stays, since setting CXXFLAGS replaces its flags. It links
# the runtimes' glibc and libstdc++, which check-elf confirms. Its version
# is its program's, from version.hpp, which the SBOM records as the
# component unrar, with the tarball's sha256 and RARLAB's licence. The
# toolchain has no gzip, so python3 unpacks the tarball.
FROM toolchain AS unrar
ARG UNRAR_VERSION
ARG UNRAR_SHA256
ADD --checksum=sha256:${UNRAR_SHA256} https://www.rarlab.com/rar/unrarsrc-${UNRAR_VERSION}.tar.gz /tmp/unrar.tar.gz
# The whole stage is the point: check-elf and the runtime trees it reads
# sit at fixed paths in it, which the header above spells out
# hadolint ignore=DL3067
COPY --from=check-elf / /
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN python3 -m tarfile -e /tmp/unrar.tar.gz /tmp \
    && make -C /tmp/unrar -j"$(nproc)" unrar \
        CXXFLAGS="-O2 -std=c++11 -D_FORTIFY_SOURCE=3 -fstack-protector-strong -fPIE" \
        LDFLAGS="-pthread -pie -Wl,-z,relro,-z,now" \
    && install -D -m 0755 /tmp/unrar/unrar /out/unrar \
    && install -D -m 0644 /tmp/unrar/license.txt /out/doc/unrar/license.txt \
    && install -d /records \
    && check-elf /out/unrar /unrar >>/records/needs.txt \
    && { /out/unrar || true; } >/tmp/banner \
    && grep -m1 'Alexander Roshal' /tmp/banner \
    && awk '/#define RARVER_MAJOR/ {M=$3} /#define RARVER_MINOR/ {m=$3} /#define RARVER_BETA/ {b=$3} END {print M, m, b}' /tmp/unrar/version.hpp >/tmp/unrar.version
RUN read -r major minor beta </tmp/unrar.version \
    && unrar="${major}.${minor}" \
    && if ((beta > 0)); then version="${unrar} beta ${beta}"; else version="${unrar}"; fi \
    && python3 - "${unrar}" "${version}" "${UNRAR_SHA256}" >/records/sbom.cdx.json <<'EOF'
import json, sys
unrar, version, sha256 = sys.argv[1:]
json.dump({
    "bomFormat": "CycloneDX",
    "specVersion": "1.6",
    "version": 1,
    "components": [
        {
            "type": "application",
            "name": "unrar",
            "version": version,
            "cpe": f"cpe:2.3:a:rarlab:unrar:{unrar}:*:*:*:*:*:*:*",
            "licenses": [{"expression": "LicenseRef-UnRAR"}],
            "hashes": [{"alg": "SHA-256", "content": sha256}],
        },
    ],
}, sys.stdout, indent=2)
print()
EOF

FROM unrar AS unrar-records
ARG PACKAGE
ARG TAG
ARG TARGETARCH
ARG TOOLCHAIN_IMAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS unrar-carrier
COPY --from=unrar /out/ /
COPY --from=unrar-records /records/ /records/
LABEL org.opencontainers.image.source="https://github.com/divbast/native-tools" \
      org.opencontainers.image.description="RARLAB's unrar, built from source on Docker Hardened Images, for an image to copy by digest"

# ffmpeg and ffprobe, built from FFmpeg's release with everything off and
# then only what the variant's lists name, side by side in /bin, since
# ffsubsync looks for ffprobe beside ffmpeg. TLS is OpenSSL's, and
# inflating is zlib's, for Matroska tracks stored zlib-compressed and for
# gzip over HTTP: the headers from DHI's libssl-dev and zlib1g-dev, pinned
# as the toolchain's packages are, and the libraries linked shared, from
# the runtime, which every consumer's ships and DHI patches with it;
# check-elf holds that. FFmpeg's own libraries link in statically. The
# demuxers are all of FFmpeg's but those of a library this build does not
# link, and RTP, RTSP, SAP and SDP, which describe network sessions, not
# files, and would bring the RTP and UDP protocols in.
FROM toolchain AS ffmpeg
ARG FFMPEG_VERSION
ARG FFMPEG_COMMIT
ARG TARGETARCH
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        libssl-dev=3.5.9-1~deb13u1+dhi2 \
        zlib1g-dev=1:1.3.dfsg+really1.3.1-1+deb13u1+dhi0 \
    && rm -rf /var/lib/apt/lists/*
# Fetched by commit, which git checks against its hash, and the tag asked
# for separately, peeled, since FFmpeg's are annotated, so a tag moved
# upstream fails the build. FFmpeg signs its tags; this does not check
# the signature, since a new key would be a pin a person moves, and the
# commit pin already fixes the content. .git goes once checked, so
# FFmpeg's version script reads the version from RELEASE.
RUN retry() { \
        for delay in 10 30 90; do "$@" && return 0; sleep "${delay}"; done; \
        "$@"; \
    }; \
    git init -q /src; \
    git -C /src remote add origin https://github.com/FFmpeg/FFmpeg.git; \
    retry git -C /src fetch -q --depth 1 origin "${FFMPEG_COMMIT}"; \
    git -C /src checkout -q --detach FETCH_HEAD; \
    head=$(git -C /src rev-parse HEAD); \
    test "${head}" = "${FFMPEG_COMMIT}"; \
    retry git -C /src ls-remote origin \
        "refs/tags/${FFMPEG_VERSION}" "refs/tags/${FFMPEG_VERSION}^{}" >/tmp/tag; \
    tagged=$(awk -v tag="refs/tags/${FFMPEG_VERSION}" \
        '$2 == tag "^{}" { peeled = $1 } $2 == tag { plain = $1 } END { print (peeled != "" ? peeled : plain) }' /tmp/tag); \
    if [[ "${tagged}" != "${FFMPEG_COMMIT}" ]]; then \
        echo "tag ${FFMPEG_VERSION} names '${tagged}', the Containerfile pins ${FFMPEG_COMMIT}" >&2; \
        exit 1; \
    fi; \
    rm -rf /src/.git
WORKDIR /src
# The variant's lists, declared here, after the fetch, so that a change to
# one reruns configure and make and never the fetch.
ARG FFMPEG_ENABLE_DEMUXERS
ARG FFMPEG_ENABLE_DECODERS
ARG FFMPEG_ENABLE_ENCODERS
ARG FFMPEG_ENABLE_MUXERS
ARG FFMPEG_ENABLE_PARSERS
ARG FFMPEG_ENABLE_BSFS
ARG FFMPEG_ENABLE_FILTERS
ARG FFMPEG_ENABLE_PROTOCOLS
# Again, the same shell: hadolint reads the RUN below as POSIX sh after an
# ARG, which BuildKit does not
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
# Everything off, nothing found by autodetection, and no devices or
# scaler, so nothing is built but what a list names and what that needs:
# OpenSSL and zlib alone of the libraries outside glibc. Each name goes to
# configure as an option of its own, since configure warns of a name it
# does not know only when nothing else in its list matches, and any
# warning fails the build: a component a new FFmpeg renamed, dropped or
# gated would otherwise vanish without a word. An empty list fails too,
# as a variant that left a family out. --toolchain=hardened is FFmpeg's
# own FORTIFY_SOURCE, stack protector, PIE and full RELRO; its
# FORTIFY_SOURCE is level 2, which CFLAGS, read after it, raises to 3, as
# unrar's build sets. nasm is not in
# DHI's repository, so amd64 builds without FFmpeg's x86 assembly;
# arm64's needs none. --enable-gpl and --enable-version3 build every
# component the lists name. The licence configure reports is the one the
# SBOM and the notices give, by its SPDX id and FFmpeg's COPYING file for
# it; a licence this stage has no notice for fails the build.
RUN case "${TARGETARCH}" in \
        amd64) asm=--disable-x86asm ;; \
        arm64) asm= ;; \
        *) echo "no FFmpeg build for ${TARGETARCH}" >&2; exit 1 ;; \
    esac; \
    opts=(); \
    enable() { \
        local names name; \
        if [[ -z "$2" ]]; then echo "the variant enables no $1" >&2; exit 1; fi; \
        IFS=, read -ra names <<<"$2"; \
        for name in "${names[@]}"; do opts+=("--enable-$1=${name}"); done; \
    }; \
    enable demuxer "${FFMPEG_ENABLE_DEMUXERS}"; \
    enable decoder "${FFMPEG_ENABLE_DECODERS}"; \
    enable encoder "${FFMPEG_ENABLE_ENCODERS}"; \
    enable muxer "${FFMPEG_ENABLE_MUXERS}"; \
    enable parser "${FFMPEG_ENABLE_PARSERS}"; \
    enable bsf "${FFMPEG_ENABLE_BSFS}"; \
    enable filter "${FFMPEG_ENABLE_FILTERS}"; \
    enable protocol "${FFMPEG_ENABLE_PROTOCOLS}"; \
    ./configure \
        --disable-everything --disable-autodetect --disable-avdevice --disable-swscale \
        --disable-programs --enable-ffmpeg --enable-ffprobe --disable-doc --disable-debug \
        --enable-static --disable-shared --enable-openssl --enable-zlib \
        --enable-gpl --enable-version3 \
        "${opts[@]}" \
        --toolchain=hardened \
        "--extra-cflags=-U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3" \
        ${asm:+"${asm}"} \
        | tee /tmp/configure.log; \
    if grep -n '^WARNING' /tmp/configure.log >&2; then \
        echo "ERROR: configure warned, above: a component it names is not built. Fix the variant's lists for this FFmpeg." >&2; \
        exit 1; \
    fi; \
    case "$(sed -n 's/^License: //p' /tmp/configure.log)" in \
        "GPL version 3 or later") printf '%s\n' GPL-3.0-or-later COPYING.GPLv3 ;; \
        "GPL version 2 or later") printf '%s\n' GPL-2.0-or-later COPYING.GPLv2 ;; \
        "LGPL version 3 or later") printf '%s\n' LGPL-3.0-or-later COPYING.LGPLv3 ;; \
        "LGPL version 2.1 or later") printf '%s\n' LGPL-2.1-or-later COPYING.LGPLv2.1 ;; \
        *) echo "configure reports a licence this stage does not ship the notices of" >&2; exit 1 ;; \
    esac >/tmp/licence
# make writes ffmpeg and ffprobe stripped. Beside them go FFmpeg's
# LICENSE.md and the licence configure reported, and ffmpeg must name the
# release it was built from.
RUN make -j"$(nproc)" \
    && { read -r spdx; read -r copying; } </tmp/licence \
    && install -D -m 0755 -t /out/bin ffmpeg ffprobe \
    && install -D -m 0644 -t /out/doc/ffmpeg LICENSE.md "${copying}" \
    && /out/bin/ffmpeg -hide_banner -version >/tmp/version \
    && sed -n 1p /tmp/version >/tmp/banner \
    && grep -x "ffmpeg version ${FFMPEG_VERSION#n} Copyright (c) 2000-[0-9]* the FFmpeg developers" /tmp/banner \
    && echo "${spdx}" >/tmp/spdx
# What was built must be exactly the variant's .expect, its lists as ffmpeg
# prints them, and its TLS must verify the peer by default, in every
# build, a pull request's among them: check-ffmpeg prints the diff to read,
# and any difference fails the build. TAG names the variant's .expect, and
# is declared here, after the build, so that it is in no build step's
# cache key.
ARG TAG
COPY --chmod=0755 build/check-ffmpeg.sh /usr/local/bin/check-ffmpeg
COPY variants/ffmpeg-*.expect /tmp/expect/
RUN check-ffmpeg /out/bin "/tmp/expect/ffmpeg-${TAG}.expect"
# The whole stage is the point: check-elf and the runtime trees it reads
# sit at fixed paths in it, which the header above spells out
# hadolint ignore=DL3067
COPY --from=check-elf / /
RUN install -d /records \
    && check-elf /out/bin/ffmpeg /bin/ffmpeg >>/records/needs.txt \
    && check-elf /out/bin/ffprobe /bin/ffprobe >>/records/needs.txt
# The component ffmpeg, at the release FFMPEG_VERSION names, by FFmpeg's
# CPE, with the commit it was built from and the licence configure
# reported.
RUN read -r spdx </tmp/spdx \
    && python3 - "${FFMPEG_VERSION#n}" "${FFMPEG_COMMIT}" "${spdx}" >/records/sbom.cdx.json <<'EOF'
import json, sys
version, commit, spdx = sys.argv[1:]
json.dump({
    "bomFormat": "CycloneDX",
    "specVersion": "1.6",
    "version": 1,
    "components": [
        {
            "type": "application",
            "name": "ffmpeg",
            "version": version,
            "cpe": f"cpe:2.3:a:ffmpeg:ffmpeg:{version}:*:*:*:*:*:*:*",
            "licenses": [{"expression": spdx}],
            "pedigree": {"commits": [{"uid": commit, "url": f"https://github.com/FFmpeg/FFmpeg/commit/{commit}"}]},
        },
    ],
}, sys.stdout, indent=2)
print()
EOF

FROM ffmpeg AS ffmpeg-records
ARG PACKAGE
ARG TAG
ARG TARGETARCH
ARG TOOLCHAIN_IMAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS ffmpeg-carrier
COPY --from=ffmpeg /out/ /
COPY --from=ffmpeg-records /records/ /records/
LABEL org.opencontainers.image.source="https://github.com/divbast/native-tools" \
      org.opencontainers.image.description="FFmpeg's ffmpeg and ffprobe for Bazarr, built from source on Docker Hardened Images, for an image to copy by digest"
