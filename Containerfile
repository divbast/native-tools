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
#     under pedigree.commits), and a purl or a cpe, which divbast-scan
#     matches it by; one of them named for the package
#   FROM <tool> AS <tool>-records
#     declares PACKAGE, TAG, TARGETARCH, TOOLCHAIN_IMAGE and
#     RECIPE_SHA256, copies build/records.sh in and runs it, which writes
#     /records/build-info.txt
#   FROM scratch AS <tool>-carrier
#     `COPY --from=<tool> /out/ /`, `COPY --from=<tool>-records /records/
#     /records/`, and the image's source and description labels
#
# A package whose variants build differently, as ffmpeg's do, gives each
# variant the three stages, as <package>-<tag>, <package>-<tag>-records and
# <package>-<tag>-carrier, the first of them FROM a stage the variants
# share in place of the toolchain, such as ffmpeg-source: so what one
# variant alone reads, its libraries among them, is in its recipe alone.
#
# A stage that builds from a git repository fetches each pinned source with
# build/fetch-commit.sh, copied in as fetch-commit: the commit alone, which
# git checks against its hash, then its tag, peeled, which must name it.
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
ARG TOOLCHAIN_IMAGE=dhi.io/python:3.13.18-debian13-dev@sha256:4faac7ac990d828d0903e3045b8b4a76acc8823d8484f6c086ae6e4cb061ed77
# The runtime of each image that copies a tool from here, the newest of
# each consumer's: Bazarr's Python 3.13, SABnzbd's and Calibre's Python
# 3.15, the ASP.NET Core runtime Sonarr, Radarr and Lidarr run on, and the
# Node 22 runtime Seerr runs on.
# Nothing is built on them: check-elf reads their trees, so that no binary
# needs a library one of them does not ship. So their stages, named
# runtime-*, which only the check-elf stage may read, are in no variant's
# recipe: a runtime bump reruns the checks and publishes nothing. Renovate
# moves each within its release, which moves here with its consumers'.
ARG RUNTIME_PYTHON313=dhi.io/python:3.13.18-debian13@sha256:0a2adb09556ce899dd34c7294b312381163ab72ba9fabc848e7236854f0a7954
ARG RUNTIME_PYTHON315=dhi.io/python:3.15.2-debian13@sha256:e8b42dfa624fca10140536ae2244c711c772f8fd03ee2f860bfb482299a05f1d
ARG RUNTIME_ASPNETCORE=dhi.io/aspnetcore:10.0.15-debian13@sha256:0f83acf55ac7499c9b46111fac6f8753ffdfec5809e115154866b9ec5311492a
ARG RUNTIME_NODE22=dhi.io/node:22.23.5-debian13@sha256:ada4fa015d781be8258779c4dc8705c67894fed1c18ab3e33d615d3c14a40a45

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
# dav1d's source, VideoLAN's AV1 decoder, which ffmpeg-servarr links in:
# a release tag and the commit it names. Renovate moves the two in one PR,
# from dav1d's release tags, and its regex needs them adjacent and in this
# order. The dav1d stage fetches the commit and checks the tag still names
# it.
ARG DAV1D_VERSION=1.5.5
ARG DAV1D_COMMIT=6c7bee685677fd997a431302be4fea8ea4017606
# The two patches to FFmpeg that ffmpeg-servarr applies, from Openur's
# ffprobe-static-build, the build of ffprobe that Sonarr and Radarr ship
# from NuGet: one sets an H.264 or HEVC stream's codec tag to x264 or x265
# when the encoder's SEI names it, and one reports DTS-ES. A release tag
# and the commit it names, then the sha256 of each patch file at that
# commit, for FFmpeg's release FFMPEG_VERSION names. Renovate moves the tag
# and the commit in one PR, with FFmpeg's, and its regex needs them
# adjacent and in this order. The ffmpeg-servarr-patches stage fetches the
# commit, checks the tag still names it and each file its sha256, so a
# patch that changed, or one this FFmpeg has none of, fails the build
# until a person reads it and moves its sha256 here.
ARG OPENUR_VERSION=v9.1.0.534
ARG OPENUR_COMMIT=1c1daed5370c87bf1819192fdba765c5c788e8cc
ARG OPENUR_DTS_ES_SHA256=82942925d31e553c0640849db50be189d4c0e1ecbe2d0d173d44b7da0bb0aabf
ARG OPENUR_CODEC_TAG_SHA256=2cc3bcc8e5dfe6da24eecb6b31e6dd2e68e02714e77fcecd46d07824a133545f
# meson and ninja, the build tools dav1d's, cgif's and libimagequant's
# builds need, which DHI's repository has no package of: each a release
# tag and the commit it names. They build nothing a carrier holds but
# those libraries, and only the dav1d and libvips-deps stages copy them
# in. Renovate moves each pair in one PR, from each project's release
# tags, and its regexes need each pair adjacent and in this order. Their
# stages fetch each commit and check its tag still names it.
ARG MESON_VERSION=1.12.1
ARG MESON_COMMIT=70598bb7825f0f804fb31ec2795de5e79e7692a0
ARG NINJA_VERSION=v1.13.2
ARG NINJA_COMMIT=3441b633c2fe2c494e958780ba0f4227b1327634
# CMake, the build system libheif's build is written for: DHI's repository
# has a cmake package, but not the jsoncpp library it needs. A release tag
# and the commit it names. It builds nothing a carrier holds but libheif,
# and only the libvips-deps stage copies it in. Renovate moves the pair in
# one PR, from CMake's release tags, and its regex needs the two adjacent
# and in this order. Its stage fetches the commit and checks the tag still
# names it.
ARG CMAKE_VERSION=v4.5.1
ARG CMAKE_COMMIT=2803b0fd98c2b0e000d36ef834cf5c2d4992e653
# MediaInfo's sources: ZenLib, MediaInfoLib and the MediaInfo command line,
# each a release tag and the commit it names. Renovate moves the three in
# one PR, from each repository's release tags, and its regexes need each
# pair adjacent and in this order. The mediainfo stage fetches each commit
# and checks its tag still names it.
ARG ZENLIB_VERSION=v0.4.41
ARG ZENLIB_COMMIT=894980d3ecbc843d6ac685493f8f2ed5c2b6864c
ARG MEDIAINFOLIB_VERSION=v26.10
ARG MEDIAINFOLIB_COMMIT=153ad67a62172534b401e9d9a5752dc759fff77b
ARG MEDIAINFO_VERSION=v26.10
ARG MEDIAINFO_COMMIT=f057dd3649bc8692a83863b67770e22c9b9dd81a
# The libraries libvips links that DHI's repository has no package of:
# libexif, cgif, lovell's libimagequant and libheif, each a release tag and
# the commit it names. libimagequant's tag is annotated, so its commit is
# the one the tag peels to. dav1d, which libheif decodes AV1 with, is
# DAV1D_VERSION's above. Renovate moves each pair in one PR, from each
# repository's release tags, and its regexes need each pair adjacent and
# in this order. The libvips-deps stage fetches each commit and checks its
# tag still names it.
ARG LIBEXIF_VERSION=v0.6.26
ARG LIBEXIF_COMMIT=b2edc5a8adf4d1b79ce9413a9c9d8f3ab871c082
ARG CGIF_VERSION=v0.5.4
ARG CGIF_COMMIT=2dfb49c22fbe3894e46731f7e3b6ffa84311e44e
ARG IMAGEQUANT_VERSION=v2.4.1
ARG IMAGEQUANT_COMMIT=9c6eca0f62c9fe63650c1f15e527bc94b280f4d2
ARG LIBHEIF_VERSION=v1.23.7
ARG LIBHEIF_COMMIT=12a259a5882dd99d45ec5fc77e296a3b620d1e2e

FROM ${RUNTIME_PYTHON313} AS runtime-python313
FROM ${RUNTIME_PYTHON315} AS runtime-python315
FROM ${RUNTIME_ASPNETCORE} AS runtime-aspnetcore
FROM ${RUNTIME_NODE22} AS runtime-node22

# The tools every build stage below uses, from DHI's own repository alone:
# Debian's sources are deleted first, so apt takes nothing DHI does not
# build, and fails on anything it lacks rather than falling back. Each
# package is pinned to DHI's build, one name=version a line, ending in a
# backslash, the one shape renovate.json's deb manager reads, from DHI's
# repository: it moves every pin in this file in one PR. DHI deletes a
# superseded build, so a pin can fail the build until that PR moves it. A
# tool's stage installs what it alone needs the same way.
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
COPY --from=runtime-node22 /usr/lib /runtimes/node22/usr/lib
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

# FFmpeg's source, which each ffmpeg variant's stage builds from, FROM
# this one: a variant's stage installs the libraries its build links, and
# then runs build/build-ffmpeg.sh, which configures FFmpeg with
# everything off, then only what the variant's lists and the stage's own
# switches name, and builds ffmpeg and ffprobe, side by side in /bin, or,
# where the stage sets PROGRAMS=ffprobe, ffprobe alone. So
# a variant's libraries are in its own stage alone, and an edit to them
# republishes only that variant. Fetched by fetch-commit: by commit,
# which git checks against its hash, and the tag asked for separately,
# peeled, since FFmpeg's are annotated, so a tag moved upstream fails the
# build. FFmpeg
# signs its tags; this does not check the signature, since a new key
# would be a pin a person moves, and the commit pin already fixes the
# content. .git goes once checked, so FFmpeg's version script reads the
# version from RELEASE.
FROM toolchain AS ffmpeg-source
ARG FFMPEG_VERSION
ARG FFMPEG_COMMIT
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://github.com/FFmpeg/FFmpeg.git "${FFMPEG_COMMIT}" "${FFMPEG_VERSION}" /src
WORKDIR /src

# FFmpeg for Bazarr, variants/ffmpeg-bazarr.env, whose ffsubsync looks
# for ffprobe beside ffmpeg, as /bin holds them. TLS is OpenSSL's, and
# inflating is zlib's, for Matroska tracks stored zlib-compressed and for
# gzip over HTTP: the headers from DHI's libssl-dev and zlib1g-dev, pinned
# as the toolchain's packages are, and the libraries linked shared, from
# the runtime, which every consumer's ships and DHI patches with it;
# check-elf holds that. FFmpeg's own libraries link in statically. The
# demuxers are all of FFmpeg's but those of a library this build does not
# link, and RTP, RTSP, SAP and SDP, which describe network sessions, not
# files, and would bring the RTP and UDP protocols in.
FROM ffmpeg-source AS ffmpeg-bazarr
ARG FFMPEG_VERSION
ARG FFMPEG_COMMIT
ARG TARGETARCH
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        libssl-dev=3.5.9-1~deb13u1+dhi2 \
        zlib1g-dev=1:1.3.dfsg+really1.3.1-1+deb13u1+dhi0 \
    && rm -rf /var/lib/apt/lists/*
COPY --chmod=0755 build/build-ffmpeg.sh /usr/local/bin/build-ffmpeg
# The variant's lists, declared here, after the fetch and the libraries,
# so that a change to one reruns configure and make and nothing before.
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
# No scaler, since nothing Bazarr runs scales video; OpenSSL and zlib alone
# of the libraries outside glibc; and --enable-gpl and --enable-version3,
# which build every component the lists name.
RUN build-ffmpeg --disable-swscale --enable-openssl --enable-zlib --enable-gpl --enable-version3
# What was built must be exactly variants/ffmpeg-bazarr.expect, its lists
# as ffmpeg prints them; its TLS must verify the peer by default; and
# ffmpeg must write a .mka, as ffsubsync's audio copy names its output.
# In every build, a pull request's among them: check-ffmpeg prints the
# diff to read, and any difference fails the build.
COPY --chmod=0755 build/check-ffmpeg.sh /usr/local/bin/check-ffmpeg
COPY variants/ffmpeg-bazarr.expect /tmp/ffmpeg.expect
RUN check-ffmpeg /out/bin /tmp/ffmpeg.expect mka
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

FROM ffmpeg-bazarr AS ffmpeg-bazarr-records
ARG PACKAGE
ARG TAG
ARG TARGETARCH
ARG TOOLCHAIN_IMAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS ffmpeg-bazarr-carrier
COPY --from=ffmpeg-bazarr /out/ /
COPY --from=ffmpeg-bazarr-records /records/ /records/
LABEL org.opencontainers.image.source="https://github.com/divbast/native-tools" \
      org.opencontainers.image.description="FFmpeg's ffmpeg and ffprobe for Bazarr, built from source on Docker Hardened Images, for an image to copy by digest"

# FFmpeg for Lidarr, variants/ffmpeg-lidarr.env, whose plugins transcode
# with it. The codec libraries for MP3, Opus and Vorbis, which FFmpeg
# cannot encode well alone, and Ogg, which Vorbis needs, link in
# statically: the runtime ships none of them. Each is DHI's build, pinned
# as the toolchain's packages are, which Renovate moves with them. Each
# library's .so link is removed, leaving its static archive for the
# linker. zlib stays shared, from the runtime, as glibc does. For the
# SBOM, each package's version, source package and the SHA-256 DHI's index
# gives its .deb, read before the index is deleted.
FROM ffmpeg-source AS ffmpeg-lidarr
ARG FFMPEG_VERSION
ARG FFMPEG_COMMIT
ARG TARGETARCH
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
# One command a line, not joined by &&: bash ignores -e in a loop that is
# part of an && list, and a failed check in one would pass unseen.
RUN apt-get update; \
    apt-get install -y --no-install-recommends \
        libmp3lame-dev=3.100-6+deb13u0+dhi0 \
        libogg-dev=1.3.5-3+deb13u0+dhi0 \
        libopus-dev=1.5.2-2+deb13u0+dhi0 \
        libvorbis-dev=1.3.7-3+deb13u0+dhi0 \
        zlib1g-dev=1:1.3.dfsg+really1.3.1-1+deb13u1+dhi0 \
        ; \
    for package in libmp3lame-dev libogg-dev libopus-dev libvorbis-dev; do \
        dpkg-query -W -f '${Version} ${source:Package}\n' "${package}" >/tmp/package; \
        read -r version source </tmp/package; \
        apt-cache show --no-all-versions "${package}=${version}" >/tmp/package; \
        sha256=$(sed -n 's/^SHA256: //p' /tmp/package); \
        [[ "${sha256}" =~ ^[0-9a-f]{64}$ ]]; \
        echo "${package} ${version} ${source} ${sha256}" >>/tmp/codecs; \
    done; \
    rm -rf /var/lib/apt/lists/* /tmp/package; \
    lib=/usr/lib/$(gcc -dumpmachine); \
    for name in mp3lame ogg opus vorbis vorbisenc; do \
        test -f "${lib}/lib${name}.a"; \
        rm "${lib}/lib${name}.so"; \
    done
COPY --chmod=0755 build/build-ffmpeg.sh /usr/local/bin/build-ffmpeg
# The variant's lists, declared here, after the fetch and the libraries,
# so that a change to one reruns configure and make and nothing before.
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
# No network, so no protocol but the lists' file and pipe; the codec
# libraries above, which pkg-config is asked for statically; and zlib.
# Without --enable-gpl, so the build is LGPL-2.1-or-later.
RUN build-ffmpeg --disable-network --pkg-config-flags=--static \
        --enable-zlib --enable-libmp3lame --enable-libopus --enable-libvorbis
# What was built must be exactly variants/ffmpeg-lidarr.expect, its lists
# as ffmpeg prints them, in every build, a pull request's among them:
# check-ffmpeg prints the diff to read, and any difference fails the
# build. It builds no TLS, and Lidarr's plugins write no .mka.
COPY --chmod=0755 build/check-ffmpeg.sh /usr/local/bin/check-ffmpeg
COPY variants/ffmpeg-lidarr.expect /tmp/ffmpeg.expect
RUN check-ffmpeg /out/bin /tmp/ffmpeg.expect
# The whole stage is the point: check-elf and the runtime trees it reads
# sit at fixed paths in it, which the header above spells out
# hadolint ignore=DL3067
COPY --from=check-elf / /
RUN install -d /records \
    && check-elf /out/bin/ffmpeg /bin/ffmpeg >>/records/needs.txt \
    && check-elf /out/bin/ffprobe /bin/ffprobe >>/records/needs.txt
# The components: ffmpeg, at the release FFMPEG_VERSION names, by FFmpeg's
# CPE, with the commit it was built from and the licence configure
# reported; and each codec library's DHI package, by the package URL of
# that build, at the version dpkg reports, with the SHA-256 of its .deb.
# Each library's notice is the copyright file of its DHI package, as
# Debian writes it, shipped under /doc/<library>/; its licence is the one
# that file gives for all its files, Files: *, by its SPDX id. A
# licence this stage has no SPDX id for fails the build, as does a
# library whose notices give two.
RUN read -r spdx </tmp/spdx \
    && python3 - "${FFMPEG_VERSION#n}" "${FFMPEG_COMMIT}" "${spdx}" "${TARGETARCH}" >/records/sbom.cdx.json <<'EOF'
import json, os, shutil, sys, urllib.parse
version, commit, spdx, arch = sys.argv[1:]


def fail(message):
    sys.exit(f"ERROR: {message}")


# Debian's licence names, as its copyright files give them, by SPDX id.
SPDX = {"LGPL-2+": "LGPL-2.0-or-later", "BSD-3-clause": "BSD-3-Clause", "BSD-3-Clause": "BSD-3-Clause"}
# Each library's DHI package, the directory its notices ship in, and the
# packages whose copyright files are its notices.
codecs = {
    "libmp3lame-dev": ("mp3lame", ["libmp3lame0"]),
    "libogg-dev": ("ogg", ["libogg0"]),
    "libopus-dev": ("opus", ["libopus0"]),
    "libvorbis-dev": ("vorbis", ["libvorbis0a", "libvorbisenc2"]),
}


def licence(path):
    """The License: of the Files: * paragraph of a Debian copyright file."""
    with open(path, encoding="utf-8") as f:
        for paragraph in f.read().split("\n\n"):
            fields = dict(line.split(": ", 1) for line in paragraph.splitlines() if ": " in line and not line.startswith(" "))
            if fields.get("Files") == "*":
                return fields.get("License", "").split("\n")[0].strip()
    fail(f"{path} has no Files: * paragraph, whose licence the SBOM gives")


components = [{
    "type": "application",
    "name": "ffmpeg",
    "version": version,
    "cpe": f"cpe:2.3:a:ffmpeg:ffmpeg:{version}:*:*:*:*:*:*:*",
    "licenses": [{"expression": spdx}],
    "pedigree": {"commits": [{"uid": commit, "url": f"https://github.com/FFmpeg/FFmpeg/commit/{commit}"}]},
}]
with open("/tmp/codecs", encoding="utf-8") as f:
    installed = {line.split()[0]: line.split()[1:] for line in f if line.strip()}
if sorted(installed) != sorted(codecs):
    fail(f"the stage recorded the packages {sorted(installed)}, not {sorted(codecs)}")
for package, (directory, notices) in codecs.items():
    pkg_version, source, sha256 = installed[package]
    found = set()
    for notice in notices:
        path = f"/usr/share/doc/{notice}/copyright"
        name = licence(path)
        if name not in SPDX:
            fail(f"{path} gives the licence {name!r}, which this stage has no SPDX id for")
        found.add(SPDX[name])
        os.makedirs(f"/out/doc/{directory}", exist_ok=True)
        shutil.copyfile(path, f"/out/doc/{directory}/{notice}.copyright")
    if len(found) != 1:
        fail(f"{package}'s notices give the licences {sorted(found)}, not one")
    quoted = urllib.parse.quote(pkg_version, safe="")
    components.append({
        "type": "library",
        "name": package,
        "version": pkg_version,
        "purl": f"pkg:deb/dhi/{package}@{quoted}?arch={arch}&distro=dhi-13&upstream={source}",
        "description": f"DHI's {package}, linked into ffmpeg and ffprobe statically",
        "licenses": [{"expression": found.pop()}],
        "hashes": [{"alg": "SHA-256", "content": sha256}],
    })
json.dump({"bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1, "components": components}, sys.stdout, indent=2)
print()
EOF

FROM ffmpeg-lidarr AS ffmpeg-lidarr-records
ARG PACKAGE
ARG TAG
ARG TARGETARCH
ARG TOOLCHAIN_IMAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS ffmpeg-lidarr-carrier
COPY --from=ffmpeg-lidarr /out/ /
COPY --from=ffmpeg-lidarr-records /records/ /records/
LABEL org.opencontainers.image.source="https://github.com/divbast/native-tools" \
      org.opencontainers.image.description="FFmpeg's ffmpeg and ffprobe for Lidarr, with LAME, Opus and Vorbis linked in, built from source on Docker Hardened Images, for an image to copy by digest"

# meson, the build system dav1d's build is written for, run from its source
# tree with the toolchain's python3, as meson.py lets it, so nothing is
# installed. Fetched by commit, which git checks against its hash, and its
# tag asked for separately, peeled, so a tag moved upstream fails the
# build; and meson must report the tag's release. Only the dav1d and
# libvips-deps stages copy it in.
FROM toolchain AS meson
ARG MESON_VERSION
ARG MESON_COMMIT
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://github.com/mesonbuild/meson.git "${MESON_COMMIT}" "${MESON_VERSION}" /opt/meson; \
    reported=$(python3 /opt/meson/meson.py --version); \
    if [[ "${reported}" != "${MESON_VERSION}" ]]; then \
        echo "meson reports ${reported}, not ${MESON_VERSION}" >&2; \
        exit 1; \
    fi

# ninja, which meson runs the build with, bootstrapped from source by its
# configure.py with the toolchain's g++ alone, with a stack protector,
# FORTIFY_SOURCE, PIE and full RELRO, which configure.py takes from
# CXXFLAGS and LDFLAGS. Fetched as meson is, and ninja must report the
# tag's release. Only the dav1d and libvips-deps stages copy it in.
FROM toolchain AS ninja
ARG NINJA_VERSION
ARG NINJA_COMMIT
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://github.com/ninja-build/ninja.git "${NINJA_COMMIT}" "${NINJA_VERSION}" /src/ninja
WORKDIR /src/ninja
RUN --network=none CXXFLAGS="-fstack-protector-strong -U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3 -fPIE" \
        LDFLAGS="-pie -Wl,-z,relro,-z,now" python3 configure.py --bootstrap \
    && reported=$(./ninja --version) \
    && if [[ "${reported}" != "${NINJA_VERSION#v}" ]]; then \
        echo "ninja reports ${reported}, not ${NINJA_VERSION#v}" >&2; \
        exit 1; \
    fi \
    && install -D -m 0755 ninja /opt/ninja/ninja

# dav1d, VideoLAN's AV1 decoder, which ffmpeg-servarr links in statically:
# FFmpeg's own AV1 decoder decodes only through a hardware decoder. Built
# with meson and ninja from the stages above, as a static library of
# position-independent code, for ffprobe, a PIE, to link; without its
# tools, tests, examples and documentation; with a stack protector and
# FORTIFY_SOURCE; and with no network, so nothing is fetched behind the
# pin. nasm is not in DHI's repository, so amd64 builds without dav1d's
# x86 assembly; arm64's assembly needs only the toolchain's assembler.
# Fetched as meson is, and meson.build must name the tag's release. Its
# notice, COPYING, goes to /opt/dav1d/share/doc/dav1d for the ffmpeg
# stage that links it to ship.
FROM toolchain AS dav1d
ARG DAV1D_VERSION
ARG DAV1D_COMMIT
ARG TARGETARCH
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --from=meson /opt/meson /opt/meson
COPY --from=ninja /opt/ninja/ninja /usr/local/bin/ninja
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://code.videolan.org/videolan/dav1d.git "${DAV1D_COMMIT}" "${DAV1D_VERSION}" /src/dav1d; \
    grep -Fqx "    version: '${DAV1D_VERSION}'," /src/dav1d/meson.build
# At least one object dav1d builds must call the stack protector's check,
# and at least one a FORTIFY_SOURCE check, so the flags reached the build;
# and only the static library may be installed.
RUN --network=none case "${TARGETARCH}" in \
        amd64) asm=false ;; \
        arm64) asm=true ;; \
        *) echo "no dav1d build for TARGETARCH \"${TARGETARCH}\": amd64 and arm64 only" >&2; exit 1 ;; \
    esac; \
    python3 /opt/meson/meson.py setup /tmp/dav1d /src/dav1d \
        --prefix=/opt/dav1d --libdir=lib --buildtype=release \
        --default-library=static -Db_staticpic=true --wrap-mode=nodownload \
        -Denable_asm="${asm}" -Denable_tools=false -Denable_examples=false \
        -Denable_tests=false -Denable_docs=false \
        "-Dc_args=-fstack-protector-strong -U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3"; \
    python3 /opt/meson/meson.py compile -C /tmp/dav1d; \
    python3 /opt/meson/meson.py install -C /tmp/dav1d; \
    test -f /opt/dav1d/lib/libdav1d.a; \
    if compgen -G '/opt/dav1d/lib/libdav1d.so*' >/dev/null; then \
        echo "dav1d installed a shared library, not the static one alone" >&2; \
        exit 1; \
    fi; \
    nm -A /opt/dav1d/lib/libdav1d.a >/tmp/symbols; \
    grep -q ' U __stack_chk_fail$' /tmp/symbols; \
    grep -Eq ' U __[a-z]+_chk$' /tmp/symbols; \
    install -D -m 0644 /src/dav1d/COPYING /opt/dav1d/share/doc/dav1d/COPYING

# Openur's two patches for the FFmpeg release FFMPEG_VERSION names, as
# Openur names them, v<major>.<minor>_dts_es_audio.patch and
# v<major>.<minor>_x2645_codec_tag.patch: fetched by commit, which git
# checks against its hash, and the tag asked for separately, so a tag
# moved upstream fails the build; and each must hash to its pin. They go
# to /patches with /patches/series, each file and its sha256 a line, in
# the order Openur applies them. Only ffmpeg-servarr copies them in.
FROM toolchain AS ffmpeg-servarr-patches
ARG FFMPEG_VERSION
ARG OPENUR_VERSION
ARG OPENUR_COMMIT
ARG OPENUR_DTS_ES_SHA256
ARG OPENUR_CODEC_TAG_SHA256
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://github.com/Openur/ffprobe-static-build.git "${OPENUR_COMMIT}" "${OPENUR_VERSION}" /src/openur; \
    if [[ ! "${FFMPEG_VERSION}" =~ ^n([0-9]+)\.([0-9]+) ]]; then \
        echo "FFMPEG_VERSION ${FFMPEG_VERSION} names no release" >&2; \
        exit 1; \
    fi; \
    release="${BASH_REMATCH[1]}.${BASH_REMATCH[2]}"; \
    install -d /patches; \
    for patch in "dts_es_audio ${OPENUR_DTS_ES_SHA256}" "x2645_codec_tag ${OPENUR_CODEC_TAG_SHA256}"; do \
        file="v${release}_${patch% *}.patch"; \
        if [[ ! -f "/src/openur/patches/${file}" ]]; then \
            echo "Openur's ${OPENUR_VERSION} has no patches/${file} for FFmpeg ${release}" >&2; \
            exit 1; \
        fi; \
        got=$(sha256sum "/src/openur/patches/${file}"); \
        if [[ "${got%% *}" != "${patch#* }" ]]; then \
            echo "patches/${file} hashes to ${got%% *}, the Containerfile pins ${patch#* }: read it, then move the pin" >&2; \
            exit 1; \
        fi; \
        install -m 0644 "/src/openur/patches/${file}" "/patches/${file}"; \
        echo "${file} ${patch#* }" >>/patches/series; \
    done

# FFmpeg for Sonarr and Radarr, variants/ffmpeg-servarr.env: ffprobe alone,
# which each runs on every file it imports, and nothing else, so no
# encoder, muxer, filter, scaler or network. dav1d, from the stage above,
# links in statically; inflating is zlib's, for Matroska tracks stored
# zlib-compressed and MOV's compressed headers, from DHI's zlib1g-dev,
# pinned as the toolchain's packages are, and linked shared, from the
# runtime. Openur's two patches, from the stage above, are applied to this
# stage's copy of FFmpeg's source alone, so that its codec tags and DTS-ES
# profile read as the ffprobe Sonarr and Radarr ship from NuGet reads them.
# For the SBOM, dav1d's release and commit, and its notice; and the
# patches, which ship under /doc/ffmpeg/patches/.
FROM ffmpeg-source AS ffmpeg-servarr
ARG FFMPEG_VERSION
ARG FFMPEG_COMMIT
ARG DAV1D_VERSION
ARG DAV1D_COMMIT
ARG OPENUR_COMMIT
ARG TARGETARCH
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        zlib1g-dev=1:1.3.dfsg+really1.3.1-1+deb13u1+dhi0 \
    && rm -rf /var/lib/apt/lists/*
# Each patch must apply whole, with no fuzz: every context line must
# match, though git apply accepts a hunk at an offset. It refuses anything
# less, so an FFmpeg the patches no longer fit fails the build here. One command a line, not joined by &&: bash ignores -e in a
# loop that is part of an && list.
COPY --from=ffmpeg-servarr-patches /patches/ /tmp/patches/
RUN test "$(wc -l </tmp/patches/series)" -eq 2; \
    while read -r file _; do \
        git apply --check --verbose "/tmp/patches/${file}"; \
        git apply "/tmp/patches/${file}"; \
    done </tmp/patches/series
COPY --from=dav1d /opt/dav1d /opt/dav1d
COPY --chmod=0755 build/build-ffmpeg.sh /usr/local/bin/build-ffmpeg
# The variant's lists, declared here, after the fetch and the libraries,
# so that a change to one reruns configure and make and nothing before.
# ffprobe alone runs no encoder, muxer or filter, and the variant's file
# sets none of those lists; they are declared all the same, so that a file
# that set one would reach build-ffmpeg, which refuses it.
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
# ffprobe alone; no network, so no protocol but the list's file, and no
# TLS; no scaler and no filters; dav1d, which pkg-config is asked for
# statically, from /opt/dav1d; zlib; and --enable-gpl, which builds every
# component the lists name, as ffmpeg-bazarr's does. The licence is what
# configure reports.
RUN PROGRAMS=ffprobe PKG_CONFIG_PATH=/opt/dav1d/lib/pkgconfig build-ffmpeg \
        --disable-network --disable-swscale --disable-avfilter \
        --pkg-config-flags=--static --enable-zlib --enable-libdav1d --enable-gpl
# What was built must be exactly variants/ffmpeg-servarr.expect, its lists
# as ffprobe prints them, its encoders, muxers and filters empty, and no
# ffmpeg beside it, in every build, a pull request's among them:
# check-ffmpeg prints the diff to read, and any difference fails the
# build. It builds no TLS, and Sonarr and Radarr write no .mka.
COPY --chmod=0755 build/check-ffmpeg.sh /usr/local/bin/check-ffmpeg
COPY variants/ffmpeg-servarr.expect /tmp/ffmpeg.expect
RUN check-ffmpeg /out/bin /tmp/ffmpeg.expect ffprobe
# The whole stage is the point: check-elf and the runtime trees it reads
# sit at fixed paths in it, which the header above spells out
# hadolint ignore=DL3067
COPY --from=check-elf / /
RUN install -d /records \
    && check-elf /out/bin/ffprobe /bin/ffprobe >>/records/needs.txt
# The components: ffmpeg, at the release FFMPEG_VERSION names, by FFmpeg's
# CPE, with the commit it was built from, the licence configure reported,
# and Openur's two patches as its pedigree's patches, each by its URL at
# the pinned commit and, as a property, its sha256; and dav1d, at the
# release DAV1D_VERSION names, by its CPE, with the commit it was built
# from and the licence its COPYING gives, BSD-2-Clause, which ships under
# /doc/dav1d/. The build fails if COPYING no longer holds those terms.
# The patches ship under /doc/ffmpeg/patches/.
RUN read -r spdx </tmp/spdx \
    && python3 - "${FFMPEG_VERSION#n}" "${FFMPEG_COMMIT}" "${spdx}" "${DAV1D_VERSION}" "${DAV1D_COMMIT}" "${OPENUR_COMMIT}" >/records/sbom.cdx.json <<'EOF'
import json, os, shutil, sys
version, commit, spdx, dav1d, dav1d_commit, openur = sys.argv[1:]
patches, properties = [], []
with open("/tmp/patches/series", encoding="utf-8") as f:
    for line in f:
        file, sha256 = line.split()
        os.makedirs("/out/doc/ffmpeg/patches", exist_ok=True)
        shutil.copyfile(f"/tmp/patches/{file}", f"/out/doc/ffmpeg/patches/{file}")
        patches.append({"type": "unofficial", "diff": {"url": f"https://raw.githubusercontent.com/Openur/ffprobe-static-build/{openur}/patches/{file}"}})
        properties.append({"name": f"io.github.divbast.patch.sha256:{file}", "value": sha256})
notice = "/opt/dav1d/share/doc/dav1d/COPYING"
with open(notice, encoding="utf-8") as f:
    text = " ".join(f.read().split())
terms = [
    "Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:",
    "1. Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.",
    "2. Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.",
    "THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS \"AS IS\"",
]
if any(term not in text for term in terms) or "3. " in text:
    sys.exit(f"ERROR: {notice} no longer gives the BSD-2-Clause terms the SBOM records for dav1d")
os.makedirs("/out/doc/dav1d", exist_ok=True)
shutil.copyfile(notice, "/out/doc/dav1d/COPYING")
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
            "pedigree": {
                "commits": [{"uid": commit, "url": f"https://github.com/FFmpeg/FFmpeg/commit/{commit}"}],
                "patches": patches,
            },
            "properties": properties,
        },
        {
            "type": "library",
            "name": "dav1d",
            "version": dav1d,
            "cpe": f"cpe:2.3:a:videolan:dav1d:{dav1d}:*:*:*:*:*:*:*",
            "description": "VideoLAN's dav1d, linked into ffprobe statically",
            "licenses": [{"expression": "BSD-2-Clause"}],
            "pedigree": {"commits": [{"uid": dav1d_commit, "url": f"https://code.videolan.org/videolan/dav1d/-/commit/{dav1d_commit}"}]},
        },
    ],
}, sys.stdout, indent=2)
print()
EOF

FROM ffmpeg-servarr AS ffmpeg-servarr-records
ARG PACKAGE
ARG TAG
ARG TARGETARCH
ARG TOOLCHAIN_IMAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS ffmpeg-servarr-carrier
COPY --from=ffmpeg-servarr /out/ /
COPY --from=ffmpeg-servarr-records /records/ /records/
LABEL org.opencontainers.image.source="https://github.com/divbast/native-tools" \
      org.opencontainers.image.description="FFmpeg's ffprobe for Sonarr and Radarr, with dav1d linked in, built from source on Docker Hardened Images, for an image to copy by digest"

# mediainfo and libmediainfo.so.0, built from MediaArea's releases: ZenLib,
# the classes MediaInfoLib is written on, then MediaInfoLib, then the
# mediainfo command line. Bazarr's knowit loads the library through ctypes
# and runs the program when it cannot. ZenLib links into both statically,
# and MediaInfoLib into the program, as MediaArea's own build of the
# command line does, so neither needs a library of this carrier's: each
# links the runtime's zlib, from DHI's zlib1g-dev, and C++ library, which
# check-elf holds them to. MediaArea's build is autotools, from DHI's
# autoconf, automake and libtool, pinned as the toolchain's packages are.
FROM toolchain AS mediainfo
ARG ZENLIB_VERSION
ARG ZENLIB_COMMIT
ARG MEDIAINFOLIB_VERSION
ARG MEDIAINFOLIB_COMMIT
ARG MEDIAINFO_VERSION
ARG MEDIAINFO_COMMIT
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        autoconf=2.72-3.1+deb13u0+dhi1 \
        automake=1:1.17-4+deb13u0+dhi0 \
        libtool=2.5.4-4+deb13u0+dhi1 \
        zlib1g-dev=1:1.3.dfsg+really1.3.1-1+deb13u1+dhi0 \
    && rm -rf /var/lib/apt/lists/*
# Each fetched by fetch-commit: by commit, which git checks against its
# hash, and its tag asked for separately, peeled, so a tag moved upstream
# fails the build. The three sit side by side in /src, where each one's
# build looks for the others. .git goes once checked.
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://github.com/MediaArea/ZenLib.git "${ZENLIB_COMMIT}" "${ZENLIB_VERSION}" /src/ZenLib; \
    fetch-commit https://github.com/MediaArea/MediaInfoLib.git "${MEDIAINFOLIB_COMMIT}" "${MEDIAINFOLIB_VERSION}" /src/MediaInfoLib; \
    fetch-commit https://github.com/MediaArea/MediaInfo.git "${MEDIAINFO_COMMIT}" "${MEDIAINFO_VERSION}" /src/MediaInfo
# Every build step runs with no network, so nothing is downloaded behind
# the pins: MediaArea's configure scripts fetch zlib or curl when they find
# none. A stack protector and FORTIFY_SOURCE everywhere; each configure
# adds -O2, and position-independent code, -fPIC for the libraries.
ENV CPPFLAGS=-D_FORTIFY_SOURCE=3 \
    CFLAGS=-fstack-protector-strong \
    CXXFLAGS=-fstack-protector-strong
# ZenLib as a static library only, of position-independent code, so that
# it can link into a shared library.
WORKDIR /src/ZenLib/Project/GNU/Library
RUN --network=none autoreconf -fi \
    && ./configure --enable-static --disable-shared \
    && make -j"$(nproc)"
# MediaInfoLib, shared for knowit and static for the program, with ZenLib
# in it. No libcurl, so no URLs, since Bazarr reads only local files; no
# libmms and no graphviz, so nothing is loaded at run time; and its own
# copies of tinyxml2 and of the hash and AES routines. configure's report
# of what it uses must be exactly that, or the build fails: a new
# MediaInfoLib that took a library from the toolchain would need it at run
# time. Full RELRO, as check-elf requires of every ELF file.
WORKDIR /src/MediaInfoLib/Project/GNU/Library
RUN --network=none autoreconf -fi \
    && ./configure --enable-shared --enable-static --enable-staticlibs \
        --without-libcurl --without-libmms --without-graphviz \
        LDFLAGS="-Wl,-z,relro,-z,now" \
        | tee /tmp/configure.log \
    && printf '%s\n' 'ZenLib=builtin (static)' graphviz=no libcurl=no libmms=no zlib=system \
        aes=internal md5=internal sha1=internal sha2=internal hmac=internal tinyxml2=internal >/tmp/uses \
    && sed -n 's/^  Using \([^?]*\)? *\(.*\)$/\1=\2/p' /tmp/configure.log | diff -u /tmp/uses - \
    && make -j"$(nproc)"
# The program, with MediaInfoLib and ZenLib in it, as a PIE with full
# RELRO.
WORKDIR /src/MediaInfo/Project/GNU/CLI
RUN --network=none autoreconf -fi \
    && ./configure --enable-staticlibs \
        CXXFLAGS="${CXXFLAGS} -fPIE" LDFLAGS="-pie -Wl,-z,relro,-z,now" \
        | tee /tmp/configure.log \
    && printf '%s\n' 'libzen=builtin (static)' 'libmediainfo=builtin (static)' >/tmp/uses \
    && sed -n 's/^  Using \([^?]*\)? *\(.*\)$/\1=\2/p' /tmp/configure.log | diff -u /tmp/uses - \
    && make -j"$(nproc)"
# The program and the library, stripped, the library under its soname
# alone, which knowit loads it by; and each project's licence. Neither may
# import dlopen: nothing is loaded at run time.
RUN install -D -s -m 0755 mediainfo /out/bin/mediainfo \
    && install -D -m 0644 "$(readlink -f /src/MediaInfoLib/Project/GNU/Library/.libs/libmediainfo.so.0)" /out/lib/libmediainfo.so.0 \
    && strip --strip-unneeded /out/lib/libmediainfo.so.0 \
    && install -D -m 0644 /src/MediaInfo/LICENSE /out/doc/mediainfo/MediaInfo/LICENSE \
    && install -D -m 0644 -t /out/doc/mediainfo/MediaInfoLib /src/MediaInfoLib/LICENSE /src/MediaInfoLib/License.html \
    && install -D -m 0644 /src/ZenLib/License.txt /out/doc/mediainfo/ZenLib/License.txt \
    && if readelf --dyn-syms -W /out/bin/mediainfo /out/lib/libmediainfo.so.0 | grep -Ew 'dlopen|dlmopen' >&2; then \
        echo "mediainfo or libmediainfo.so.0 imports dlopen, above: something would be loaded at run time" >&2; \
        exit 1; \
    fi
# The program must name MediaInfoLib's release, and the library load
# through ctypes, as knowit loads it, and report the same release; and
# both must read a WAV file the check writes, its format and its audio
# track. In every build, a pull request's among them.
COPY --chmod=0755 build/check-mediainfo.sh /usr/local/bin/check-mediainfo
RUN check-mediainfo /out/bin /out/lib "${MEDIAINFOLIB_VERSION#v}"
# The whole stage is the point: check-elf and the runtime trees it reads
# sit at fixed paths in it, which the header above spells out
# hadolint ignore=DL3067
COPY --from=check-elf / /
RUN install -d /records \
    && check-elf /out/bin/mediainfo /bin/mediainfo >>/records/needs.txt \
    && check-elf /out/lib/libmediainfo.so.0 /lib/libmediainfo.so.0 >>/records/needs.txt
# The components: mediainfo, MediaInfoLib and ZenLib, each at its release,
# with the commit it was built from and the licence its own files give,
# BSD-2-Clause for MediaInfo and MediaInfoLib and zlib's for ZenLib; and
# each component MediaInfoLib bundles in Source/ThirdParty, and ZenLib's
# int128, which ZenLib's debian/copyright names apart. None has a notice
# file of its own: each notice opens a source file, and that file ships
# whole under /doc/mediainfo/<component>/. The build fails if a file is
# missing or no longer holds its notice, and if ThirdParty gains or loses
# a directory. Each one's licence is what its notice, or the debian/copyright
# of the project bundling it, names, and its version what its source
# states, or "unstated"; and a purl, pkg:github when its source names its
# repository and pkg:generic otherwise, with the version only when stated.
RUN python3 - "${MEDIAINFO_VERSION#v}" "${MEDIAINFO_COMMIT}" \
        "${MEDIAINFOLIB_VERSION#v}" "${MEDIAINFOLIB_COMMIT}" \
        "${ZENLIB_VERSION#v}" "${ZENLIB_COMMIT}" >/records/sbom.cdx.json <<'EOF'
import json, os, re, shutil, sys, urllib.parse
mediainfo, mediainfo_commit, mil, mil_commit, zen, zen_commit = sys.argv[1:]
THIRDPARTY = "/src/MediaInfoLib/Source/ThirdParty"


def fail(message):
    sys.exit(f"ERROR: {message}")


def commits(repo, commit):
    return {"commits": [{"uid": commit, "url": f"https://github.com/MediaArea/{repo}/commit/{commit}"}]}


def project(kind, name, repo, version, commit, licence):
    return {
        "type": kind,
        "name": name,
        "version": version,
        "purl": f"pkg:github/mediaarea/{repo.lower()}@v{version}",
        "licenses": [{"expression": licence}],
        "pedigree": commits(repo, commit),
    }


def named(name):
    return {"license": {"name": name}}


def spdx(expression):
    return {"expression": expression}


def fmt_version(match):
    v = int(match[1])
    return f"{v // 10000}.{v // 100 % 100}.{v % 100}"


# name: (directory, the files its notice opens, a phrase the notice holds,
# its licence, where its version is stated: (file, pattern, form) or None)
bundled = {
    "aes-gladman": (f"{THIRDPARTY}/aes-gladman", ["aes.h"], "Copyright (c) 1998-2013, Brian Gladman", named("aes-gladman"), None),
    "base64": (f"{THIRDPARTY}/base64", ["base64.h"], "by Markus Ewald", named("none stated"), ("base64.h", r"# (R\d+) ", lambda m: m[1])),
    "fmt": (f"{THIRDPARTY}/fmt", ["format.h"], "Copyright (c) 2012 - present, Victor Zverovich", named("not named; the terms are in fmt/format.h"),
            ("base.h", r"#define FMT_VERSION (\d+)", fmt_version)),
    "hmac-gladman": (f"{THIRDPARTY}/hmac-gladman", ["hmac.h"], "Copyright (c) 2002, Dr Brian Gladman", named("not named; the terms are in hmac-gladman/hmac.h"), None),
    "jni": (f"{THIRDPARTY}/jni", ["jni.h"], "Licensed under the Apache License, Version 2.0", spdx("Apache-2.0"), None),
    "md5": (f"{THIRDPARTY}/md5", ["md5.c"], "This code is in the public domain", named("public domain"), None),
    "sha1-gladman": (f"{THIRDPARTY}/sha1-gladman", ["sha1.h"], "Copyright (c) 1998-2010, Brian Gladman", named("not named; the terms are in sha1-gladman/sha1.h"), None),
    "sha2-gladman": (f"{THIRDPARTY}/sha2-gladman", ["sha2.h"], "Copyright (c) 1998-2010, Brian Gladman", named("not named; the terms are in sha2-gladman/sha2.h"), None),
    "tfsxml": (f"{THIRDPARTY}/tfsxml", ["tfsxml.h"], "(MIT License)", spdx("MIT"), None),
    "tinyxml2": (f"{THIRDPARTY}/tinyxml2", ["tinyxml2.h"], "This notice may not be removed or altered", spdx("Zlib"),
                 ("tinyxml2.h", r"#define TINYXML2_MAJOR_VERSION (\d+)\n#define TINYXML2_MINOR_VERSION (\d+)\n#define TINYXML2_PATCH_VERSION (\d+)",
                  lambda m: ".".join(m.groups()))),
    "int128": ("/src/ZenLib/Source/ZenLib", ["int128u.h", "int128s.h"], "Copyright (C) 2005, Jan Ringos", spdx("Zlib"),
               ("int128u.h", r"Version: ([0-9.]+)", lambda m: m[1])),
}
# The components whose source names its upstream repository on GitHub,
# by the file that names it: each one's purl is pkg:github/<owner>/<repo>.
# Every other is pkg:generic/<name>. Each carries @<version> only when its
# source states one, so a scanner can match it, and divbast-scan refuses
# a component with neither a purl nor a cpe.
upstream = {
    "fmt": ("base.h", "fmtlib/fmt"),
    "tinyxml2": ("tinyxml2.cpp", "leethomason/tinyxml2"),
}
found = {entry.name for entry in os.scandir(THIRDPARTY) if entry.is_dir()}
expected = {os.path.basename(d) for d, *_ in bundled.values() if d.startswith(THIRDPARTY)}
if found != expected:
    fail(f"MediaInfoLib's Source/ThirdParty holds {sorted(found)}, not {sorted(expected)}: a component was added or removed; give it its notice and licence here")

components = [
    project("application", "mediainfo", "MediaInfo", mediainfo, mediainfo_commit, "BSD-2-Clause"),
    project("library", "MediaInfoLib", "MediaInfoLib", mil, mil_commit, "BSD-2-Clause"),
    project("library", "ZenLib", "ZenLib", zen, zen_commit, "Zlib"),
]
for name, (directory, notices, phrase, licence, stated) in bundled.items():
    for notice in notices:
        path = f"{directory}/{notice}"
        if not os.path.isfile(path):
            fail(f"{path}, which holds {name}'s notice, is missing")
        with open(path, encoding="utf-8", errors="replace") as f:
            if phrase not in f.read():
                fail(f"{path} no longer holds {name}'s notice ({phrase!r})")
        os.makedirs(f"/out/doc/mediainfo/{name}", exist_ok=True)
        shutil.copyfile(path, f"/out/doc/mediainfo/{name}/{notice}")
    version = "unstated"
    if stated:
        file, pattern, form = stated
        with open(f"{directory}/{file}", encoding="utf-8", errors="replace") as f:
            match = re.search(pattern, f.read())
        if not match:
            fail(f"{directory}/{file} no longer states {name}'s version as {pattern!r}")
        version = form(match)
    purl = f"pkg:generic/{urllib.parse.quote(name, safe='')}"
    if name in upstream:
        file, github = upstream[name]
        with open(f"{directory}/{file}", encoding="utf-8", errors="replace") as f:
            if f"github.com/{github}/" not in f.read():
                fail(f"{directory}/{file} no longer names github.com/{github}, which {name}'s purl gives as its repository")
        purl = f"pkg:github/{github.lower()}"
    if version != "unstated":
        purl += f"@{urllib.parse.quote(version, safe='')}"
    repo, commit = ("ZenLib", zen_commit) if directory.startswith("/src/ZenLib/") else ("MediaInfoLib", mil_commit)
    components.append({
        "type": "library",
        "name": name,
        "version": version,
        "purl": purl,
        "description": f"bundled in {repo}, {directory.removeprefix(f'/src/{repo}/')}",
        "licenses": [licence],
        "pedigree": commits(repo, commit),
    })

json.dump({"bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1, "components": components}, sys.stdout, indent=2)
print()
EOF

FROM mediainfo AS mediainfo-records
ARG PACKAGE
ARG TAG
ARG TARGETARCH
ARG TOOLCHAIN_IMAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS mediainfo-carrier
COPY --from=mediainfo /out/ /
COPY --from=mediainfo-records /records/ /records/
LABEL org.opencontainers.image.source="https://github.com/divbast/native-tools" \
      org.opencontainers.image.description="MediaArea's mediainfo and libmediainfo.so.0, built from source on Docker Hardened Images, for an image to copy by digest"

# CMake, which libheif's build needs, bootstrapped from source by its own
# bootstrap script with the toolchain's g++ and make alone: with the
# copies of jsoncpp, libuv, librhash, curl and the rest that CMake's source
# holds, not the system's, and no OpenSSL; with a stack protector,
# FORTIFY_SOURCE, PIE and full RELRO; and with no network. Fetched as
# meson is, and cmake must report the tag's release. Only the libvips-deps
# stage copies it in.
FROM toolchain AS cmake
ARG CMAKE_VERSION
ARG CMAKE_COMMIT
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://github.com/Kitware/CMake.git "${CMAKE_COMMIT}" "${CMAKE_VERSION}" /src/cmake
WORKDIR /src/cmake
RUN --network=none CFLAGS="-O2 -fstack-protector-strong -U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3 -fPIE" \
        CXXFLAGS="-O2 -fstack-protector-strong -U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3 -fPIE" \
        LDFLAGS="-pie -Wl,-z,relro,-z,now" \
        ./bootstrap --prefix=/opt/cmake --parallel="$(nproc)" --no-system-libs \
        -- -DCMAKE_USE_OPENSSL=OFF -DBUILD_TESTING=OFF -DBUILD_CursesDialog=OFF -DBUILD_QtDialog=OFF \
    && make -j"$(nproc)" \
    && make install \
    && reported=$(/opt/cmake/bin/cmake --version | sed -n '1s/^cmake version //p') \
    && if [[ "${reported}" != "${CMAKE_VERSION#v}" ]]; then \
        echo "cmake reports ${reported}, not ${CMAKE_VERSION#v}" >&2; \
        exit 1; \
    fi

# The libraries libvips links that DHI's repository has no package of,
# built from source into /opt/libvips-deps, for the libvips stage to link
# into libvips: libexif, for EXIF metadata; cgif, libvips' GIF encoder;
# lovell's libimagequant, which reduces an image to a palette for PNG and
# GIF; and libheif, which reads HEIF and AVIF, AV1 decoded by dav1d, from
# the dav1d stage. Each a static library alone, of position-independent
# code, so that libvips' shared objects can link it in, with a stack
# protector and FORTIFY_SOURCE. libexif builds with autotools, from DHI's
# autoconf, automake, libtool and autopoint, which its gettext macros
# need, pinned as the toolchain's packages are; cgif and libimagequant
# with meson and ninja, and libheif with CMake, from the stages above.
# None of them is shipped.
FROM toolchain AS libvips-deps
ARG LIBEXIF_VERSION
ARG LIBEXIF_COMMIT
ARG CGIF_VERSION
ARG CGIF_COMMIT
ARG IMAGEQUANT_VERSION
ARG IMAGEQUANT_COMMIT
ARG LIBHEIF_VERSION
ARG LIBHEIF_COMMIT
ARG DAV1D_VERSION
ARG DAV1D_COMMIT
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        autoconf=2.72-3.1+deb13u0+dhi1 \
        automake=1:1.17-4+deb13u0+dhi0 \
        autopoint=0.23.1-2+deb13u0+dhi2 \
        libtool=2.5.4-4+deb13u0+dhi1 \
    && rm -rf /var/lib/apt/lists/*
COPY --from=meson /opt/meson /opt/meson
COPY --from=ninja /opt/ninja/ninja /usr/local/bin/ninja
COPY --from=cmake /opt/cmake /opt/cmake
# Each fetched by fetch-commit: by commit, which git checks against its
# hash, and its tag asked for separately, peeled, so a tag moved upstream
# fails the build. .git goes once checked.
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://github.com/libexif/libexif.git "${LIBEXIF_COMMIT}" "${LIBEXIF_VERSION}" /src/libexif; \
    fetch-commit https://github.com/dloebl/cgif.git "${CGIF_COMMIT}" "${CGIF_VERSION}" /src/cgif; \
    fetch-commit https://github.com/lovell/libimagequant.git "${IMAGEQUANT_COMMIT}" "${IMAGEQUANT_VERSION}" /src/libimagequant; \
    fetch-commit https://github.com/strukturag/libheif.git "${LIBHEIF_COMMIT}" "${LIBHEIF_VERSION}" /src/libheif
# dav1d's static library, headers and notice, from the dav1d stage, whose
# pkg-config file then names /opt/libvips-deps as its prefix.
COPY --from=dav1d /opt/dav1d /opt/libvips-deps
RUN sed -i 's|^prefix=/opt/dav1d$|prefix=/opt/libvips-deps|' /opt/libvips-deps/lib/pkgconfig/dav1d.pc; \
    grep -Fqx 'prefix=/opt/libvips-deps' /opt/libvips-deps/lib/pkgconfig/dav1d.pc
# Every build step runs with no network, so nothing is fetched behind the
# pins. Each build reads these flags, and pkg-config looks only in
# /opt/libvips-deps.
ENV CFLAGS="-O2 -fstack-protector-strong -U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3" \
    CXXFLAGS="-O2 -fstack-protector-strong -U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3" \
    PKG_CONFIG_LIBDIR=/opt/libvips-deps/lib/pkgconfig
# libexif, without its translations, so it needs no libintl, and without
# libtool's .la file, which nothing reads.
WORKDIR /src/libexif
RUN --network=none autoreconf -fi \
    && ./configure --prefix=/opt/libvips-deps --libdir=/opt/libvips-deps/lib \
        --enable-static --disable-shared --with-pic --disable-nls \
    && make -j"$(nproc)" -C libexif \
    && make -C libexif install \
    && make install-pkgconfigDATA \
    && rm /opt/libvips-deps/lib/libexif.la
# cgif and libimagequant, without cgif's examples and tests. Again, the
# same shell: hadolint reads the RUN below as POSIX sh after the ENV above,
# which BuildKit does not
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
WORKDIR /src
RUN --network=none for name in cgif libimagequant; do \
        options=(); \
        if [[ "${name}" == cgif ]]; then options=(-Dexamples=false -Dtests=false); fi; \
        python3 /opt/meson/meson.py setup "/tmp/${name}" "/src/${name}" \
            --prefix=/opt/libvips-deps --libdir=lib --buildtype=release \
            --default-library=static -Db_staticpic=true --wrap-mode=nodownload "${options[@]}"; \
        python3 /opt/meson/meson.py compile -C "/tmp/${name}"; \
        python3 /opt/meson/meson.py install -C "/tmp/${name}"; \
    done
# libheif, static, with dav1d built in as its only codec, no plugin
# loading, and no encoder, example, tool, test, documentation or
# thumbnailer. CMake's summary of what it builds must be exactly AVIF
# decoding alone, or the build fails.
RUN --network=none /opt/cmake/bin/cmake -S /src/libheif -B /tmp/libheif \
        -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX=/opt/libvips-deps -DCMAKE_INSTALL_LIBDIR=lib \
        -DBUILD_SHARED_LIBS=OFF -DENABLE_PLUGIN_LOADING=OFF \
        -DWITH_DAV1D=ON -DWITH_DAV1D_PLUGIN=OFF \
        -DWITH_LIBDE265=OFF -DWITH_X265=OFF -DWITH_KVAZAAR=OFF -DWITH_UVG266=OFF \
        -DWITH_VVDEC=OFF -DWITH_VVENC=OFF -DWITH_X264=OFF -DWITH_OpenH264_DECODER=OFF \
        -DWITH_AOM_DECODER=OFF -DWITH_AOM_ENCODER=OFF -DWITH_SvtEnc=OFF -DWITH_RAV1E=OFF \
        -DWITH_JPEG_DECODER=OFF -DWITH_JPEG_ENCODER=OFF \
        -DWITH_OpenJPEG_DECODER=OFF -DWITH_OpenJPEG_ENCODER=OFF \
        -DWITH_FFMPEG_DECODER=OFF -DWITH_OPENJPH_ENCODER=OFF \
        -DWITH_UNCOMPRESSED_CODEC=OFF -DWITH_WEBCODECS=OFF -DWITH_HEADER_COMPRESSION=OFF \
        -DWITH_LIBSHARPYUV=OFF -DWITH_EXAMPLES=OFF -DWITH_EXAMPLE_HEIF_THUMB=OFF \
        -DWITH_EXAMPLE_HEIF_VIEW=OFF -DWITH_GDK_PIXBUF=OFF -DBUILD_TESTING=OFF \
        -DBUILD_DEVELOPMENT_TOOLS=OFF -DBUILD_DOCUMENTATION=OFF -DWITH_FUZZERS=OFF \
        2>&1 | tee /tmp/libheif.log \
    && printf '%-12s    %-3s        %-3s\n' AVC NO NO AVIF YES NO HEIC NO NO JPEG NO NO JPEG2000 NO NO \
        JPEG2000-HT NO NO Uncompressed NO NO VVC NO NO >/tmp/formats \
    && sed -n '/^=== Supported formats ===$/,/^$/p' /tmp/libheif.log | sed '1,2d;$d' | diff -u /tmp/formats - \
    && /opt/cmake/bin/cmake --build /tmp/libheif -j"$(nproc)" \
    && /opt/cmake/bin/cmake --install /tmp/libheif
# What /opt/libvips-deps holds must be each library's static archive and
# pkg-config file, at the release its tag names, and no shared library.
# Each archive must link whole into a shared object with no text
# relocations, as libvips' shared objects link it: code that is not
# position-independent fails that link on amd64, and on arm64 wherever it
# needs a relocation the loader cannot apply. And at least one object of
# each must call the stack protector's check and one a FORTIFY_SOURCE
# check, so the flags reached its build. libheif must call dav1d_open, decode with dav1d
# alone, register no encoder but its own for mask images, which needs no
# codec, and load nothing at run time. Last, each library's notice goes
# to /opt/libvips-deps/share/doc/<name>/, as dav1d's already is, and
# /tmp/libvips-deps.txt lists each, its release, its commit and that
# notice, for the libvips stage's SBOM. One command a line, not joined by
# &&: bash ignores -e in a loop that is part of an && list.
RUN if find /opt/libvips-deps -name '*.so*' | grep . >&2; then \
        echo "a shared library, above, is under /opt/libvips-deps: each must be a static archive alone" >&2; \
        exit 1; \
    fi; \
    for library in \
        "libexif libexif.a libexif ${LIBEXIF_VERSION} ${LIBEXIF_COMMIT} COPYING" \
        "cgif libcgif.a cgif ${CGIF_VERSION} ${CGIF_COMMIT} LICENSE" \
        "libimagequant libimagequant.a imagequant ${IMAGEQUANT_VERSION} ${IMAGEQUANT_COMMIT} COPYRIGHT" \
        "libheif libheif.a libheif ${LIBHEIF_VERSION} ${LIBHEIF_COMMIT} COPYING" \
        "dav1d libdav1d.a dav1d ${DAV1D_VERSION} ${DAV1D_COMMIT} COPYING"; do \
        read -r name archive pc version commit notice <<<"${library}"; \
        test -f "/opt/libvips-deps/lib/${archive}"; \
        reported=$(pkg-config --modversion "${pc}"); \
        if [[ "${reported}" != "${version#v}" ]]; then \
            echo "${pc}.pc reports ${reported}, not ${version#v}" >&2; \
            exit 1; \
        fi; \
        gcc -shared -Wl,-z,text -o /tmp/whole.so -Wl,--whole-archive "/opt/libvips-deps/lib/${archive}" -Wl,--no-whole-archive; \
        nm -A "/opt/libvips-deps/lib/${archive}" >/tmp/symbols; \
        grep -q ' U __stack_chk_fail$' /tmp/symbols; \
        grep -Eq ' U __[a-z]+_chk$' /tmp/symbols; \
        if [[ "${name}" != dav1d ]]; then \
            install -D -m 0644 "/src/${name}/${notice}" "/opt/libvips-deps/share/doc/${name}/${notice}"; \
        fi; \
        test -f "/opt/libvips-deps/share/doc/${name}/${notice}"; \
        echo "${name} ${version#v} ${commit} /opt/libvips-deps/share/doc/${name}/${notice}" >>/tmp/libvips-deps.txt; \
    done; \
    rm /tmp/whole.so; \
    nm -C /opt/libvips-deps/lib/libheif.a >/tmp/symbols; \
    grep -q ' U dav1d_open$' /tmp/symbols; \
    decoders=$(sed -n 's/.* T get_decoder_plugin_\([a-z0-9_]*\)(.*$/\1/p' /tmp/symbols | sort -u | paste -sd ' '); \
    encoders=$(sed -n 's/.* T get_encoder_plugin_\([a-z0-9_]*\)(.*$/\1/p' /tmp/symbols | sort -u | paste -sd ' '); \
    if [[ "${decoders}" != dav1d || "${encoders}" != mask ]]; then \
        echo "libheif has the decoders '${decoders}', not 'dav1d', and the encoders '${encoders}', not 'mask'" >&2; \
        exit 1; \
    fi; \
    if grep -Ew 'U (dlopen|dlmopen)' /tmp/symbols >&2; then \
        echo "libheif imports dlopen, above: it would load a plugin at run time" >&2; \
        exit 1; \
    fi; \
    cat /tmp/libvips-deps.txt
