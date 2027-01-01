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
# A tool the toolchain cannot compile, as resvg, which is Rust, is fetched
# in a stage FROM the toolchain and compiled in one FROM another DHI image;
# its <tool> stage then copies the result in and does the rest.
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
ARG TOOLCHAIN_IMAGE=dhi.io/python:3.13.18-debian13-dev@sha256:a2837817159712909e14bdbdaa6410dfca6e595a70a8b761751d95b491854b22
# The runtime of each image that copies a tool from here, the newest of
# each consumer's: Bazarr's Python 3.13, SABnzbd's and Calibre's Python
# 3.15, the ASP.NET Core runtime Sonarr, Radarr and Lidarr run on, and the
# Node 22 runtime Seerr runs on.
# Nothing is built on them: check-elf reads their trees, so that no binary
# needs a library one of them does not ship. So their stages, named
# runtime-*, which only the check-elf stage may read, are in no variant's
# recipe: a runtime bump reruns the checks and publishes nothing. Renovate
# moves each within its release, which moves here with its consumers'.
ARG RUNTIME_PYTHON313=dhi.io/python:3.13.18-debian13@sha256:8832e7cf4c5b0dbbc160aaa37cb174facbcd1a2a0adc29ba62e41da31efd1c06
ARG RUNTIME_PYTHON315=dhi.io/python:3.15.3-debian13@sha256:b4f7d664c50bffe12d36d597ad8e8ac4e61c51926236b2cfa3a8a6d8e4bdf789
ARG RUNTIME_ASPNETCORE=dhi.io/aspnetcore:10.0.16-debian13@sha256:decc49ee3dcc3bbb44bd6f65fd4d62da05d61aeefe9f20428d7470bd535a73c8
ARG RUNTIME_NODE22=dhi.io/node:22.24.0-debian13@sha256:79529c90a85be4f1804a6d80e5d5651410c0c1f834d3b2899e4deb57975690d3

# unrar's source, as RARLAB names its tarball, which is a counter, not
# unrar's version: the version is in the source's version.hpp. Renovate
# moves the tarball's name from the newest of RARLAB's page links, betas
# included, and empties the checksum, which go run ./cmd/divbast-pins
# fills with the sha256 of the tarball RARLAB serves then, since RARLAB
# publishes none of its own. ADD holds the download to it. The two stay
# adjacent and in this order.
ARG UNRAR_VERSION=7.3.3
ARG UNRAR_SHA256=d4221a218c58be33154e0aba4249b6f5eb022e9f72fa7ba3d61906f63be8c970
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
ARG DAV1D_VERSION=1.6.0
ARG DAV1D_COMMIT=fea5342874fecce9020b0580073962b1e4999b15
# The two patches to FFmpeg that ffmpeg-servarr applies, from Openur's
# ffprobe-static-build, the build of ffprobe that Sonarr and Radarr ship
# from NuGet: one sets an H.264 or HEVC stream's codec tag to x264 or x265
# when the encoder's SEI names it, and one reports DTS-ES. A release tag
# and the commit it names, which fixes the patches' content. Renovate moves
# both in one PR, with FFmpeg's, and its regex needs them adjacent and in
# this order. The ffmpeg-servarr-patches stage fetches the commit and
# checks the tag still names it, and the build fails when the commit has no
# patch for FFmpeg's release FFMPEG_VERSION names.
ARG OPENUR_VERSION=v9.1.0.562
ARG OPENUR_COMMIT=a6a6c5dc99b52d6c4d0f341ea23807a3e2960f9b
# meson and ninja, the build tools dav1d's, cgif's, libimagequant's,
# highway's and libvips' builds need, which DHI's repository has no
# package of: each a release tag and the commit it names. They build
# nothing a carrier holds but those libraries, and only the dav1d and
# libvips-deps stages copy them in; libvips-seerr builds on libvips-deps.
# Renovate moves each pair in one PR, from each project's release tags,
# and its regexes need each pair adjacent and in this order. Their stages
# fetch each commit and check its tag still names it.
ARG MESON_VERSION=1.13.1
ARG MESON_COMMIT=e23266bd72b9b7e722ca0af59d6b6bd05e9177af
ARG NINJA_VERSION=v1.13.2
ARG NINJA_COMMIT=3441b633c2fe2c494e958780ba0f4227b1327634
# CMake, the build system libheif's and poppler's builds are written for:
# DHI's repository has a cmake package, but not the jsoncpp library it
# needs. A release tag and the commit it names. It builds nothing a carrier
# holds but libheif and poppler, and only the libvips-deps and
# poppler-changedetection stages copy it in. Renovate moves the pair in
# one PR, from CMake's release tags, and its regex needs the two adjacent
# and in this order. Its stage fetches the commit and checks the tag still
# names it.
ARG CMAKE_VERSION=v4.5.2
ARG CMAKE_COMMIT=0bca5ed0ddac81c0201c8ff9979e495cf16c7ca0
# MediaInfo's sources: ZenLib, MediaInfoLib and the MediaInfo command line,
# each a release tag and the commit it names. Renovate moves the three in
# one PR, from each repository's release tags, and its regexes need each
# pair adjacent and in this order. The mediainfo stage fetches each commit
# and checks its tag still names it.
ARG ZENLIB_VERSION=v0.4.42
ARG ZENLIB_COMMIT=33c466e2b69b3c076dd0a1a100c8a27b948c5459
ARG MEDIAINFOLIB_VERSION=v26.12
ARG MEDIAINFOLIB_COMMIT=063ffc875380424b894f5cc6d2781432a43c0113
ARG MEDIAINFO_VERSION=v26.12
ARG MEDIAINFO_COMMIT=ca59afe6e6abdacae9acf5c9ba01463eb8eee0b4
# The libraries libvips links that DHI's repository has no package of:
# libexif, cgif, lovell's libimagequant and libheif; those whose DHI
# package has no static archive: Google's highway, and util-linux, whose
# libmount and libblkid GIO links; and libselinux, which GIO links too,
# whose DHI archive is not position-independent code, from SELinuxProject's
# selinux. Each a release tag and the commit it names. libimagequant's,
# util-linux's and selinux's tags are annotated, so each commit is the one
# its tag peels to. dav1d, which libheif decodes AV1
# with, is DAV1D_VERSION's above. Renovate moves each pair in one PR, from
# each repository's release tags, and its regexes need each pair adjacent
# and in this order. The libvips-deps stage fetches each commit and checks
# its tag still names it.
ARG LIBEXIF_VERSION=v0.6.26
ARG LIBEXIF_COMMIT=b2edc5a8adf4d1b79ce9413a9c9d8f3ab871c082
ARG CGIF_VERSION=v0.5.4
ARG CGIF_COMMIT=2dfb49c22fbe3894e46731f7e3b6ffa84311e44e
ARG IMAGEQUANT_VERSION=v2.4.1
ARG IMAGEQUANT_COMMIT=9c6eca0f62c9fe63650c1f15e527bc94b280f4d2
ARG LIBHEIF_VERSION=v1.23.7
ARG LIBHEIF_COMMIT=12a259a5882dd99d45ec5fc77e296a3b620d1e2e
ARG HIGHWAY_VERSION=1.4.0
ARG HIGHWAY_COMMIT=2607d3b5b0113992fe84d3848859eae13b3b52c1
ARG UTIL_LINUX_VERSION=v2.42.4
ARG UTIL_LINUX_COMMIT=d76cbf8f13e65ff657344f7f6a90042cf755ba59
ARG SELINUX_VERSION=3.11
ARG SELINUX_COMMIT=2233a23a4d4f1bf29054037babec13f30d038e65
# libvips' source, a release tag and the commit it names, at or above the
# release sharp asks for, which the libvips-seerr stage builds. Renovate
# moves the two in one PR, from libvips' release tags, and its regex
# needs them adjacent and in this order. The stage fetches the commit and
# checks the tag still names it.
ARG LIBVIPS_VERSION=v8.19.0
ARG LIBVIPS_COMMIT=137905684a6826c2a52430a5e513f87f52c524a6
# poppler's source, a release tag and the commit it names, from poppler's
# repository on freedesktop.org's GitLab, which the poppler-changedetection
# stage builds pdftohtml from. Its tags are annotated, and the commit is the
# one its tag peels to. Renovate moves the two in one PR, from poppler's
# release tags, and its regex needs them adjacent and in this order. The
# stage fetches the commit and checks the tag still names it.
ARG POPPLER_VERSION=poppler-26.12.0
ARG POPPLER_COMMIT=68d8cab99a4445b8064c406fef16457b79f1e4ff
# resvg's source, the SVG renderer in Rust, a release tag and the commit it
# names. Renovate moves the two in one PR, from resvg's release tags, and
# its regex needs them adjacent and in this order. The resvg-source stage
# fetches the commit and checks the tag still names it. resvg's Cargo.lock
# at that commit holds each crate to its version and its sha256.
ARG RESVG_VERSION=v0.51.0
ARG RESVG_COMMIT=b923c756ac3fbbbac9d456a1485bdd8158438b7f
# The Rust toolchain resvg is compiled with, and with nothing else: Docker
# Hardened Images' Rust -dev image, by tag and digest, which Renovate
# moves. It has no git and no python3, so the resvg-source and resvg stages
# do the rest in the toolchain above. Its standard library is linked into
# resvg, so resvg's SBOM names it.
ARG RUST_IMAGE=dhi.io/rust:1.101.0-debian13-dev@sha256:a5597617e60389f348be490c1347bf32b225988e211722a981cce0508bc89845

FROM ${RUNTIME_PYTHON313} AS runtime-python313
FROM ${RUNTIME_PYTHON315} AS runtime-python315
FROM ${RUNTIME_ASPNETCORE} AS runtime-aspnetcore
FROM ${RUNTIME_NODE22} AS runtime-node22

# The tools every build stage below uses, from DHI's own repository alone:
# Debian's sources are deleted first, so apt takes nothing DHI does not
# build, and fails on anything it lacks rather than falling back. The
# packages are apt.toml's toolchain stage, installed by divbast/ci's
# apt-locked, from the named build context divbast-ci, at exactly the
# builds apt.lock.json locks for the architecture, every dependency
# included, and nothing more: divbast-apt-lock resolves the lock, and
# Renovate moves apt.toml and regenerates the lock in the same PR. A
# tool's stage installs what it alone needs the same way, from its own
# stage of apt.toml: it copies apt.lock.json in itself, and its recipe
# holds its own stage's entry of the lock alone. apt-locked leaves apt's
# lists for the stage to read, as the SBOM steps below do, and delete.
FROM ${TOOLCHAIN_IMAGE} AS toolchain
ARG TARGETARCH
# divbast-ci is the named build context ci's builds pass, which hadolint cannot know
# hadolint ignore=DL3022
COPY --from=divbast-ci share/apt-lock/apt-locked /usr/local/bin/
COPY apt.lock.json /tmp/
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN rm /etc/apt/sources.list.d/debian.sources \
    && apt-locked install toolchain \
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
COPY apt.lock.json /tmp/
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-locked install ffmpeg-bazarr \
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
COPY apt.lock.json /tmp/
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
# One command a line, not joined by &&: bash ignores -e in a loop that is
# part of an && list, and a failed check in one would pass unseen.
RUN apt-locked install ffmpeg-lidarr; \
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
# notices, COPYING and doc/PATENTS, go to /opt/dav1d/share/doc/dav1d, at
# their paths in its source, for the stages that link it to ship.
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
    install -D -m 0644 /src/dav1d/COPYING /opt/dav1d/share/doc/dav1d/COPYING; \
    install -D -m 0644 /src/dav1d/doc/PATENTS /opt/dav1d/share/doc/dav1d/doc/PATENTS

# Openur's two patches for the FFmpeg release FFMPEG_VERSION names, as
# Openur names them, v<major>.<minor>_dts_es_audio.patch and
# v<major>.<minor>_x2645_codec_tag.patch: fetched by commit, which git
# checks against its hash, and the tag asked for separately, so a tag
# moved upstream fails the build. They go to /patches with /patches/series,
# each file and its sha256 a line, which the SBOM records, in the order
# Openur applies them. Only ffmpeg-servarr copies them in.
FROM toolchain AS ffmpeg-servarr-patches
ARG FFMPEG_VERSION
ARG OPENUR_VERSION
ARG OPENUR_COMMIT
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://github.com/Openur/ffprobe-static-build.git "${OPENUR_COMMIT}" "${OPENUR_VERSION}" /src/openur; \
    if [[ ! "${FFMPEG_VERSION}" =~ ^n([0-9]+)\.([0-9]+) ]]; then \
        echo "FFMPEG_VERSION ${FFMPEG_VERSION} names no release" >&2; \
        exit 1; \
    fi; \
    release="${BASH_REMATCH[1]}.${BASH_REMATCH[2]}"; \
    install -d /patches; \
    for patch in dts_es_audio x2645_codec_tag; do \
        file="v${release}_${patch}.patch"; \
        if [[ ! -f "/src/openur/patches/${file}" ]]; then \
            echo "Openur's ${OPENUR_VERSION} has no patches/${file} for FFmpeg ${release}" >&2; \
            exit 1; \
        fi; \
        sum=$(sha256sum "/src/openur/patches/${file}"); \
        install -m 0644 "/src/openur/patches/${file}" "/patches/${file}"; \
        echo "${file} ${sum%% *}" >>/patches/series; \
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
COPY apt.lock.json /tmp/
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-locked install ffmpeg-servarr \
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
ARG TARGETARCH
COPY apt.lock.json /tmp/
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-locked install mediainfo \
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
# libmms and no graphviz, so nothing is loaded at run time; and no Brotli,
# which only the Exif and XMP of some JPEG XL images need. Of what
# configure reports it uses, all but what is off ("no") or MediaInfoLib's
# own ("internal") must be exactly ZenLib and the system's zlib, or the
# build fails: a new MediaInfoLib that took a library from the toolchain
# would need it at run time. Full RELRO, as check-elf requires of every
# ELF file.
WORKDIR /src/MediaInfoLib/Project/GNU/Library
RUN --network=none autoreconf -fi \
    && ./configure --enable-shared --enable-static --enable-staticlibs \
        --without-libcurl --without-libmms --without-graphviz --without-brotli \
        LDFLAGS="-Wl,-z,relro,-z,now" \
        | tee /tmp/configure.log \
    && printf '%s\n' 'ZenLib=builtin (static)' zlib=system >/tmp/uses \
    && sed -n 's/^  Using \([^?]*\)? *\(.*\)$/\1=\2/p' /tmp/configure.log \
        | grep -vE '=(no|internal)$' | diff -u /tmp/uses - \
    && make -j"$(nproc)"
# The program, with MediaInfoLib and ZenLib in it, as a PIE with full
# RELRO.
WORKDIR /src/MediaInfo/Project/GNU/CLI
RUN --network=none autoreconf -fi \
    && ./configure --enable-staticlibs \
        CXXFLAGS="${CXXFLAGS} -fPIE" LDFLAGS="-pie -Wl,-z,relro,-z,now" \
        | tee /tmp/configure.log \
    && printf '%s\n' 'libzen=builtin (static)' 'libmediainfo=builtin (static)' >/tmp/uses \
    && sed -n 's/^  Using \([^?]*\)? *\(.*\)$/\1=\2/p' /tmp/configure.log \
        | grep -vE '=(no|internal)$' | diff -u /tmp/uses - \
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

# CMake, which libheif's and poppler's builds need, bootstrapped from
# source by its own bootstrap script with the toolchain's g++ and make
# alone: with the copies of jsoncpp, libuv, librhash, curl and the rest
# that CMake's source holds, not the system's, and no OpenSSL; with a stack
# protector, FORTIFY_SOURCE, PIE and full RELRO; and with no network.
# Fetched as meson is, and cmake must report the tag's release. Only the
# libvips-deps and poppler-changedetection stages copy it in.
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

# The libraries libvips links that DHI's repository has no package of, or
# no static archive of, built from source into /opt/libvips-deps, for the
# libvips stage to link into libvips: libexif, for EXIF metadata; cgif,
# libvips' GIF encoder; lovell's libimagequant, which reduces an image to
# a palette for PNG and GIF; libheif, which reads HEIF and AVIF, AV1
# decoded by dav1d, from the dav1d stage; Google's highway, the SIMD
# library libvips' C++ kernels are written with; util-linux's libmount
# and libblkid, which GIO links; and libselinux, which GIO links too, built
# with DHI's PCRE2 and libsepol headers. Each a static library alone, of
# position-independent code, so that libvips' shared objects can link it
# in, with a stack protector and FORTIFY_SOURCE. libexif and util-linux
# build with autotools, from DHI's autoconf, automake, libtool and
# autopoint, which their gettext macros need, pinned as the toolchain's
# packages are; cgif, libimagequant and highway with meson and ninja, and
# libheif with CMake, from the stages above. None of them is shipped.
FROM toolchain AS libvips-deps
ARG LIBEXIF_VERSION
ARG LIBEXIF_COMMIT
ARG CGIF_VERSION
ARG CGIF_COMMIT
ARG IMAGEQUANT_VERSION
ARG IMAGEQUANT_COMMIT
ARG LIBHEIF_VERSION
ARG LIBHEIF_COMMIT
ARG HIGHWAY_VERSION
ARG HIGHWAY_COMMIT
ARG UTIL_LINUX_VERSION
ARG UTIL_LINUX_COMMIT
ARG SELINUX_VERSION
ARG SELINUX_COMMIT
ARG DAV1D_VERSION
ARG DAV1D_COMMIT
ARG TARGETARCH
COPY apt.lock.json /tmp/
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN apt-locked install libvips-deps \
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
    fetch-commit https://github.com/strukturag/libheif.git "${LIBHEIF_COMMIT}" "${LIBHEIF_VERSION}" /src/libheif; \
    fetch-commit https://github.com/google/highway.git "${HIGHWAY_COMMIT}" "${HIGHWAY_VERSION}" /src/highway; \
    fetch-commit https://github.com/util-linux/util-linux.git "${UTIL_LINUX_COMMIT}" "${UTIL_LINUX_VERSION}" /src/util-linux; \
    fetch-commit https://github.com/SELinuxProject/selinux.git "${SELINUX_COMMIT}" "${SELINUX_VERSION}" /src/libselinux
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
# util-linux's libmount and libblkid, which libmount needs, and nothing
# else of util-linux: no program, no other library, no translations, and
# none of the optional libraries libmount can use, SELinux, cryptsetup,
# udev, systemd and libeconf among them. autoreconf runs without
# gtk-doc, which only the documentation needs and DHI's repository has no
# package of; configure is told to build none. No .la files.
WORKDIR /src/util-linux
RUN --network=none GTKDOCIZE=true autoreconf -fi \
    && ./configure --prefix=/opt/libvips-deps --libdir=/opt/libvips-deps/lib \
        --enable-static --disable-shared --with-pic --disable-nls \
        --disable-all-programs --enable-libmount --enable-libblkid \
        --disable-libuuid --disable-libsmartcols --disable-libfdisk --disable-liblastlog2 \
        --without-selinux --without-udev --without-systemd --without-python \
        --without-cryptsetup --without-econf --disable-gtk-doc --disable-asciidoc --disable-poman \
    && make -j"$(nproc)" libblkid.la libmount.la \
    && make install-usrlib_execLTLIBRARIES install-nodist_blkidincHEADERS \
        install-nodist_mountincHEADERS install-pkgconfigDATA \
    && rm /opt/libvips-deps/lib/libblkid.la /opt/libvips-deps/lib/libmount.la
# libselinux, of position-independent code, so its thread-local storage
# takes the model a shared object can carry, and no shared library; with
# PCRE2's and libsepol's headers from DHI's packages, which pkg-config is
# shown for this build alone, and the settings selinux's top Makefile
# passes its src one: PCRE2, and 64-bit file offsets. Its pkg-config file names /opt/libvips-deps,
# where its headers go.
WORKDIR /src/libselinux/libselinux
RUN --network=none PKG_CONFIG_LIBDIR="/usr/lib/$(gcc -dumpmachine)/pkgconfig" \
        make -C src -j"$(nproc)" libselinux.a libselinux.pc DISABLE_SHARED=y CFLAGS="${CFLAGS} -fPIC" \
        PCRE_MODULE=libpcre2-8 PCRE_CFLAGS="-DUSE_PCRE2 -DPCRE2_CODE_UNIT_WIDTH=8" \
        LFS_CFLAGS="-D_LARGEFILE_SOURCE -D_FILE_OFFSET_BITS=64" \
        PREFIX=/opt/libvips-deps LIBDIR=/opt/libvips-deps/lib INCLUDEDIR=/opt/libvips-deps/include \
    && install -D -m 0644 src/libselinux.a /opt/libvips-deps/lib/libselinux.a \
    && install -D -m 0644 src/libselinux.pc /opt/libvips-deps/lib/pkgconfig/libselinux.pc \
    && cp -R include/selinux /opt/libvips-deps/include/selinux
# cgif, libimagequant and highway: without cgif's examples and tests, and
# without highway's contrib, examples and tests, which would want
# googletest. Again, the same shell: hadolint reads the RUN below as POSIX
# sh after the ENV above, which BuildKit does not.
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
WORKDIR /src
RUN --network=none for name in cgif libimagequant highway; do \
        options=(); \
        case "${name}" in \
            cgif) options=(-Dexamples=false -Dtests=false) ;; \
            highway) options=(-Dcontrib=disabled -Dexamples=disabled -Dtests=disabled -Dtest_standalone=true) ;; \
            *) ;; \
        esac; \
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
# What /opt/libvips-deps holds must be each library's static archives and
# pkg-config files, at the release its tag names, and no shared library.
# Each archive must link whole into a shared object with no text
# relocations, as libvips' shared objects link it: code that is not
# position-independent fails that link on amd64, and on arm64 wherever it
# needs a relocation the loader cannot apply. And at least one object of
# each must call the stack protector's check and one a FORTIFY_SOURCE
# check, so the flags reached its build. libheif must call dav1d_open,
# decode with dav1d alone, register no encoder but its own for mask
# images, which needs no codec, and load nothing at run time; nor may
# libmount or libblkid. Each source's licence files, every file named
# COPYING, LICENSE, LICENCE, COPYRIGHT or PATENTS, README.licensing, and
# every file of a LICENSES or Documentation/licenses directory, and
# REUSE's .reuse/dep5, go at their paths in its source to
# /opt/libvips-deps/share/doc/<name>/, as dav1d's notices already are,
# and /tmp/libvips-deps.txt lists each source, its release, its commit and
# its repository, for the libvips stage's SBOM. One command a line, not
# joined by &&: bash ignores -e in a loop that is part of an && list.
RUN if find /opt/libvips-deps -name '*.so*' | grep . >&2; then \
        echo "a shared library, above, is under /opt/libvips-deps: each must be a static archive alone" >&2; \
        exit 1; \
    fi; \
    for library in \
        "libexif libexif.a libexif ${LIBEXIF_VERSION} ${LIBEXIF_COMMIT} https://github.com/libexif/libexif" \
        "cgif libcgif.a cgif ${CGIF_VERSION} ${CGIF_COMMIT} https://github.com/dloebl/cgif" \
        "libimagequant libimagequant.a imagequant ${IMAGEQUANT_VERSION} ${IMAGEQUANT_COMMIT} https://github.com/lovell/libimagequant" \
        "libheif libheif.a libheif ${LIBHEIF_VERSION} ${LIBHEIF_COMMIT} https://github.com/strukturag/libheif" \
        "highway libhwy.a libhwy ${HIGHWAY_VERSION} ${HIGHWAY_COMMIT} https://github.com/google/highway" \
        "util-linux libmount.a,libblkid.a mount,blkid ${UTIL_LINUX_VERSION} ${UTIL_LINUX_COMMIT} https://github.com/util-linux/util-linux" \
        "libselinux libselinux.a libselinux ${SELINUX_VERSION} ${SELINUX_COMMIT} https://github.com/SELinuxProject/selinux" \
        "dav1d libdav1d.a dav1d ${DAV1D_VERSION} ${DAV1D_COMMIT} https://code.videolan.org/videolan/dav1d"; do \
        read -r name archives pcs version commit url <<<"${library}"; \
        for pc in ${pcs//,/ }; do \
            reported=$(pkg-config --modversion "${pc}"); \
            if [[ "${reported}" != "${version#v}" ]]; then \
                echo "${pc}.pc reports ${reported}, not ${version#v}" >&2; \
                exit 1; \
            fi; \
        done; \
        for archive in ${archives//,/ }; do \
            test -f "/opt/libvips-deps/lib/${archive}"; \
            gcc -shared -Wl,-z,text -o /tmp/whole.so -Wl,--whole-archive "/opt/libvips-deps/lib/${archive}" -Wl,--no-whole-archive; \
            nm -A "/opt/libvips-deps/lib/${archive}" >/tmp/symbols; \
            grep -q ' U __stack_chk_fail$' /tmp/symbols; \
            grep -Eq ' U __[a-z]+_chk$' /tmp/symbols; \
        done; \
        if [[ "${name}" != dav1d ]]; then \
            find "/src/${name}" -type f \( -name 'COPYING*' -o -name 'LICENSE*' -o -name 'LICENCE*' \
                -o -name 'COPYRIGHT*' -o -name 'PATENTS*' -o -name README.licensing -o -path '*/LICENSES/*' \
                -o -path "/src/${name}/Documentation/licenses/*" -o -path "/src/${name}/.reuse/dep5" \) \
                -printf '%P\n' | sort >/tmp/notices; \
            if [[ ! -s /tmp/notices ]]; then \
                echo "/src/${name} holds no licence file" >&2; \
                exit 1; \
            fi; \
            while read -r notice; do \
                install -D -m 0644 "/src/${name}/${notice}" "/opt/libvips-deps/share/doc/${name}/${notice}"; \
            done </tmp/notices; \
        fi; \
        test -n "$(ls -A "/opt/libvips-deps/share/doc/${name}")"; \
        echo "${name} ${version#v} ${commit} ${url}" >>/tmp/libvips-deps.txt; \
    done; \
    rm /tmp/whole.so /tmp/notices; \
    nm -C /opt/libvips-deps/lib/libheif.a >/tmp/symbols; \
    grep -q ' U dav1d_open$' /tmp/symbols; \
    decoders=$(sed -n 's/.* T get_decoder_plugin_\([a-z0-9_]*\)(.*$/\1/p' /tmp/symbols | sort -u | paste -sd ' '); \
    encoders=$(sed -n 's/.* T get_encoder_plugin_\([a-z0-9_]*\)(.*$/\1/p' /tmp/symbols | sort -u | paste -sd ' '); \
    if [[ "${decoders}" != dav1d || "${encoders}" != mask ]]; then \
        echo "libheif has the decoders '${decoders}', not 'dav1d', and the encoders '${encoders}', not 'mask'" >&2; \
        exit 1; \
    fi; \
    nm -A /opt/libvips-deps/lib/libheif.a /opt/libvips-deps/lib/libmount.a /opt/libvips-deps/lib/libblkid.a >/tmp/symbols; \
    if grep -Ew 'U (dlopen|dlmopen)' /tmp/symbols >&2; then \
        echo "libheif, libmount or libblkid imports dlopen, above: it would load a library at run time" >&2; \
        exit 1; \
    fi; \
    cat /tmp/libvips-deps.txt

# libvips for Seerr, variants/libvips-seerr.env: libvips.so.42 and
# libvips-cpp.so.42, which sharp links, built on the libraries above and
# DHI's builds of the rest: libjpeg-turbo, libpng, libwebp, libtiff, lcms2,
# GLib and expat, and what they need, each pinned as the toolchain's
# packages are, which Renovate moves with them. DHI's static archives of
# libjpeg-turbo, libpng, libtiff, expat and Lerc are not
# position-independent code on amd64, so those link shared, from DHI's
# runtime packages, and so does what libtiff's shared library needs:
# libwebp, with libsharpyuv, libwebpmux and libwebpdemux beside it, Lerc,
# jbig, libdeflate, liblzma and libzstd, so that no library is in the
# process twice. The carrier ships each in /lib, but libzstd, which every
# runtime ships. Every other library but zlib, glibc's, libstdc++ and
# libgcc_s, all from the runtime, links into libvips.so.42 statically:
# those packages' .so links are removed, leaving the static archive for
# the linker, and the build fails when such a library has no static
# archive. For the SBOM, each package's version, source package and the
# SHA-256 DHI's index gives its .deb, read before the index is deleted.
FROM libvips-deps AS libvips-seerr
ARG LIBVIPS_VERSION
ARG LIBVIPS_COMMIT
ARG TARGETARCH
COPY apt.lock.json /tmp/
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
# One command a line, not joined by &&: bash ignores -e in a loop that is
# part of an && list, and a failed check in one would pass unseen.
RUN apt-locked install libvips-seerr; \
    for package in libdeflate-dev libexpat1-dev libffi-dev libgio-2.0-dev libglib2.0-dev libjbig-dev \
        libjpeg62-turbo-dev liblcms2-dev liblerc-dev liblzma-dev libpcre2-dev libpng-dev libselinux1-dev \
        libsepol-dev libsharpyuv-dev libsysprof-capture-4-dev libtiff-dev libwebp-dev libzstd-dev \
        libdeflate0 libexpat1 libjbig0 libjpeg62-turbo liblerc4 liblzma5 libpng16-16t64 libsharpyuv0 \
        libtiff6 libwebp7 libwebpdemux2 libwebpmux3; do \
        dpkg-query -W -f '${Version} ${source:Package}\n' "${package}" >/tmp/package; \
        read -r version source </tmp/package; \
        apt-cache show --no-all-versions "${package}=${version}" >/tmp/package; \
        sha256=$(sed -n 's/^SHA256: //p' /tmp/package); \
        [[ "${sha256}" =~ ^[0-9a-f]{64}$ ]]; \
        echo "${package} ${version} ${source} ${sha256}" >>/tmp/dhi-packages; \
        case "${package}" in \
            libffi-dev | libgio-2.0-dev | libglib2.0-dev | liblcms2-dev | libpcre2-dev | libselinux1-dev | \
                libsepol-dev | libsysprof-capture-4-dev) ;; \
            *) continue ;; \
        esac; \
        dpkg -L "${package}" >/tmp/files; \
        grep -E '/lib[^/]*\.so$' /tmp/files >/tmp/links || true; \
        while read -r link; do \
            rm "${link}"; \
        done </tmp/links; \
    done; \
    rm -rf /var/lib/apt/lists/* /tmp/package /tmp/files /tmp/links
# libvips' source, fetched as libexif's is, and meson.build must name the
# tag's release.
RUN fetch-commit https://github.com/libvips/libvips.git "${LIBVIPS_COMMIT}" "${LIBVIPS_VERSION}" /src/libvips; \
    grep -Fqx "    version: '${LIBVIPS_VERSION#v}'," /src/libvips/meson.build
# pkg-config looks in /opt/libvips-deps first, then in DHI's packages, and
# is asked for every library's static links, so that util-linux's
# libmount stands in for DHI's, which has no static archive, and
# libselinux for DHI's, whose archive is not position-independent code.
# DHI's libselinux1-dev stays installed, pinned, as libgio-2.0-dev needs
# it, and nothing links its archive.
# LIBVIPS_SHARED names, once, each DHI library libvips links shared and the
# carrier ships, which the steps below all read; libzstd, which libtiff
# needs, links shared too, from the runtime.
ENV PKG_CONFIG="pkg-config --static" \
    PKG_CONFIG_LIBDIR=/opt/libvips-deps/lib/pkgconfig:/usr/lib/aarch64-linux-gnu/pkgconfig:/usr/lib/x86_64-linux-gnu/pkgconfig:/usr/share/pkgconfig \
    LIBVIPS_SHARED="tiff png16 jpeg expat Lerc webp webpmux webpdemux sharpyuv jbig deflate lzma"
# Each library libvips links, as pkg-config gives it for a static link,
# must be a static archive, in /opt/libvips-deps or from DHI's packages,
# or else glibc's, the C++ runtime's or zlib, or one of the DHI libraries
# above that link shared, whose .so link must be there: so a package whose
# static archive went missing fails here, not at run time.
# /tmp/archives lists each archive, for the links below and the SBOM.
# Again, the same shell: hadolint reads the RUN below as POSIX sh after an
# ENV, which BuildKit does not.
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN lib="/usr/lib/$(gcc -dumpmachine)"; \
    pkg-config --static --libs-only-l glib-2.0 gio-2.0 gobject-2.0 expat libexif cgif imagequant libjpeg libpng \
        libwebp libwebpmux libwebpdemux libtiff-4 lcms2 libhwy libheif | tr ' ' '\n' | sed -n 's/^-l//p' | sort -u >/tmp/names; \
    while read -r name; do \
        case "${name}" in \
            c | m | pthread | dl | rt | atomic | stdc++ | z) continue ;; \
            *) ;; \
        esac; \
        if [[ " ${LIBVIPS_SHARED} zstd " == *" ${name} "* ]]; then \
            if [[ ! -e "${lib}/lib${name}.so" ]]; then \
                echo "libvips links -l${name} shared, and ${lib}/lib${name}.so is not there" >&2; \
                exit 1; \
            fi; \
            continue; \
        fi; \
        if [[ -f "/opt/libvips-deps/lib/lib${name}.a" ]]; then \
            echo "/opt/libvips-deps/lib/lib${name}.a" >>/tmp/archives; \
        elif [[ -f "${lib}/lib${name}.a" && ! -e "${lib}/lib${name}.so" ]]; then \
            echo "${lib}/lib${name}.a" >>/tmp/archives; \
        else \
            echo "libvips links -l${name}, which has no static archive, alone, in /opt/libvips-deps or ${lib}" >&2; \
            exit 1; \
        fi; \
    done </tmp/names; \
    cat /tmp/archives
# libvips, shared, with every optional library off but those Seerr's
# image optimiser reaches, so that no library the build image holds can
# switch a loader or saver on unasked; libvips' own PPM, QOI, Analyze and
# Radiance formats off; its C++ API on; and no modules, introspection,
# examples or deprecated API. One GLib: libvips.so.42 keeps GLib's,
# GObject's and GIO's symbols visible, for sharp and libvips-cpp.so.42 to
# call through it, and hides those of every other archive it links, which
# --exclude-libs makes local; so libvips-cpp.so.42 links GLib from
# libvips.so.42 and holds no copy of its own. libvips-cpp.so.42 finds
# libvips.so.42 beside it, through RUNPATH $ORIGIN. Full RELRO, and no
# text relocation. Each C++ link writes its linker map to /tmp/maps/,
# which says which members of which archives went in, and ends it with
# the cross reference table, which says which files reference each
# symbol. And each C++ link, those of libvips.so.42 and libvips-cpp.so.42
# among them, needs every shared library the carrier ships, since meson
# gives one link's flags to every C++ link, whether or not it calls one
# itself: the loader then maps each from libvips.so.42's own directory,
# through its RUNPATH $ORIGIN, before libtiff's or libwebp's own needs
# are looked for, and those find the copies already mapped by their
# names. DHI's libraries carry no RUNPATH of their own, and stay as DHI
# built them.
RUN --network=none install -d /tmp/maps; \
    shipped=(); \
    for name in ${LIBVIPS_SHARED}; do \
        shipped+=("-l${name}"); \
    done; \
    exclude=(); \
    while read -r archive; do \
        case "${archive##*/}" in \
            libglib-2.0.a | libgobject-2.0.a | libgio-2.0.a) ;; \
            *) exclude+=("-Wl,--exclude-libs=${archive##*/}") ;; \
        esac; \
    done </tmp/archives; \
    python3 /opt/meson/meson.py setup /tmp/libvips /src/libvips \
        --prefix=/opt/libvips --libdir=lib --buildtype=release --default-library=shared --wrap-mode=nodownload \
        -Dauto_features=disabled -Djpeg=enabled -Dpng=enabled -Dwebp=enabled -Dtiff=enabled -Dheif=enabled -Dcgif=enabled \
        -Dexif=enabled -Dlcms=enabled -Dimagequant=enabled -Dhighway=enabled -Dnsgif=true \
        -Dppm=false -Dqoi=false -Danalyze=false -Dradiance=false \
        -Dcplusplus=true -Dintrospection=disabled -Dmodules=disabled -Dexamples=false -Ddeprecated=false \
        "-Dc_link_args=-Wl,-z,relro,-z,now,-z,text ${exclude[*]}" \
        "-Dcpp_link_args=-Wl,-z,relro,-z,now,-z,text -Wl,-rpath,\$ORIGIN -Wl,-Map=/tmp/maps/ -Wl,--cref ${exclude[*]} -Wl,--no-as-needed ${shipped[*]} -Wl,--as-needed"; \
    python3 /opt/meson/meson.py compile -C /tmp/libvips; \
    python3 /opt/meson/meson.py install -C /tmp/libvips
# meson gives libvips-cpp.so.42's link every archive libvips.so.42
# links, and check-cpp-members fails each member it took that is a second
# copy a library outside could see: one of an archive libvips.so.42 links
# too, that defines a symbol that is not hidden. It prints each member it
# allows, and why, and writes the archive members libvips.so.42's linker
# map lists to /tmp/linked-members, and so the archives they come from to
# /tmp/linked, for the checks and the SBOM below: libvips' own, which it
# links whole, are not among them.
COPY --chmod=0755 build/check-cpp-members.sh /usr/local/bin/check-cpp-members
RUN maps=(/tmp/maps/libvips.so.42.*.map); \
    cpp=(/tmp/maps/libvips-cpp.so.42.*.map); \
    test "${#maps[@]}" -eq 1 -a -f "${maps[0]}" -a "${#cpp[@]}" -eq 1 -a -f "${cpp[0]}"; \
    check-cpp-members "${maps[0]}" "${cpp[0]}" /tmp/linked-members; \
    sed 's/(.*//' /tmp/linked-members | sort -u >/tmp/linked; \
    shared="${LIBVIPS_SHARED} zstd"; \
    if grep -E "/lib(${shared// /|})\.a\$" /tmp/linked >&2; then \
        echo "libvips.so.42 links the archives above, of libraries it links shared: they would be in the process twice" >&2; \
        exit 1; \
    fi; \
    cat /tmp/linked
# Every archive member libvips.so.42 took, as its map lists them, must be
# position-independent code, on both architectures: check-pic prints each
# member that is not, with the relocations it found.
COPY --chmod=0755 build/check-pic.sh /usr/local/bin/check-pic
RUN check-pic /tmp/linked-members
# What was built must be exactly variants/libvips-seerr.expect, its build
# options, libraries, loaders and savers as vips reports them, in every
# build, a pull request's among them: check-libvips prints the diff to
# read, and any difference fails the build. vips must report the pinned
# release.
COPY --chmod=0755 build/check-libvips.sh /usr/local/bin/check-libvips
COPY variants/libvips-seerr.expect /tmp/libvips.expect
RUN LD_LIBRARY_PATH=/opt/libvips/lib check-libvips /opt/libvips/bin/vips /tmp/libvips.expect; \
    reported=$(LD_LIBRARY_PATH=/opt/libvips/lib /opt/libvips/bin/vips --version); \
    if [[ "${reported}" != "vips-${LIBVIPS_VERSION#v}" ]]; then \
        echo "vips reports ${reported}, not vips-${LIBVIPS_VERSION#v}" >&2; \
        exit 1; \
    fi
# The carrier's files, under /out: the two libraries by their sonames,
# with the unversioned links sharp's link step reads; libvips' headers and
# GLib's, glibconfig.h among them; and the pkg-config files of
# build/libvips/, each with its version filled in: vips.pc, vips-cpp.pc
# and glib-2.0.pc, which sharp's build asks for beside them. Each finds
# everything from where it sits, ${pcfiledir}; none requires a GLib
# package; and glib-2.0.pc gives GLib's headers and no library, since
# libvips.so.42 holds GLib. So pkg-config --libs vips-cpp gives
# -L<carrier>/lib -lvips-cpp -lvips and nothing more, and the headers
# sharp's build asks for come from the carrier alone, which the build
# checks with pkg-config reading the carrier's files alone, less the space
# pkg-config ends each line with, and by compiling vips8, sharp's header,
# with those flags.
COPY build/libvips/ /tmp/pkgconfig/
RUN install -D -m 0644 "$(readlink -f /opt/libvips/lib/libvips.so.42)" /out/lib/libvips.so.42; \
    install -D -m 0644 "$(readlink -f /opt/libvips/lib/libvips-cpp.so.42)" /out/lib/libvips-cpp.so.42; \
    ln -s libvips.so.42 /out/lib/libvips.so; \
    ln -s libvips-cpp.so.42 /out/lib/libvips-cpp.so; \
    install -d /out/include /out/lib/pkgconfig; \
    cp -R /opt/libvips/include/vips /out/include/vips; \
    cp -R /usr/include/glib-2.0 /out/include/glib-2.0; \
    install -m 0644 "/usr/lib/$(gcc -dumpmachine)/glib-2.0/include/glibconfig.h" /out/include/glibconfig.h; \
    version="${LIBVIPS_VERSION#v}"; \
    glib=$(pkg-config --modversion glib-2.0); \
    for pc in vips vips-cpp glib-2.0; do \
        sed -e "s/@LIBVIPS_VERSION@/${version}/" -e "s/@GLIB_VERSION@/${glib}/" "/tmp/pkgconfig/${pc}.pc.in" \
            >"/out/lib/pkgconfig/${pc}.pc"; \
    done; \
    pc=(env PKG_CONFIG_LIBDIR=/out/lib/pkgconfig PKG_CONFIG_PATH= pkg-config); \
    root=/out/lib/pkgconfig/../..; \
    libs=$("${pc[@]}" --libs vips-cpp | sed 's/ *$//'); \
    cflags=$("${pc[@]}" --cflags-only-I vips-cpp vips glib-2.0 | sed 's/ *$//'); \
    glibs=$("${pc[@]}" --libs glib-2.0 | sed 's/ *$//'); \
    modversion=$("${pc[@]}" --modversion vips-cpp); \
    if [[ "${libs}" != "-L${root}/lib -lvips-cpp -lvips" \
        || "${cflags}" != "-I${root}/include -I${root}/include/glib-2.0" \
        || -n "${glibs}" || "${modversion}" != "${version}" ]]; then \
        echo "pkg-config gives vips-cpp '${libs}', the headers '${cflags}', glib-2.0 '${glibs}' and '${modversion}'" >&2; \
        exit 1; \
    fi; \
    read -r -a includes <<<"${cflags}"; \
    echo '#include <vips/vips8>' | g++ -std=c++17 -fsyntax-only "${includes[@]}" -x c++ -
# One GLib, checked: libvips-cpp.so.42 defines no symbol of GLib's,
# GObject's, GIO's or GModule's, and each it calls libvips.so.42 exports; and
# libvips.so.42 exports no symbol of any other archive it links. Both are
# bound at load, and libvips-cpp.so.42 needs libvips.so.42 and finds it
# through RUNPATH $ORIGIN alone. At least one object of libvips must call
# the stack protector's check and one a FORTIFY_SOURCE check, so the flags
# reached its build. Each nm writes a file of its own before a check reads
# it, so an nm that fails fails the build, never a check. One command a
# line, not joined by &&: bash ignores -e in a loop that is part of an &&
# list. $ORIGIN is the loader's, which
# readelf prints as it is, not the shell's
# hadolint ignore=SC2016
RUN nm -D --defined-only /out/lib/libvips.so.42 | awk '{print $3}' | sort -u >/tmp/vips.exports; \
    nm -D --defined-only /out/lib/libvips-cpp.so.42 | awk '{print $3}' | sort -u >/tmp/cpp.exports; \
    nm -D --undefined-only /out/lib/libvips-cpp.so.42 | awk '{print $2}' | sed 's/@.*//' | sort -u >/tmp/cpp.imports; \
    for archive in /usr/lib/*-linux-gnu/libglib-2.0.a /usr/lib/*-linux-gnu/libgobject-2.0.a \
        /usr/lib/*-linux-gnu/libgio-2.0.a /usr/lib/*-linux-gnu/libgmodule-2.0.a; do \
        nm -g --defined-only "${archive}" >/tmp/nm; \
        awk 'NF == 3 {print $3}' /tmp/nm >>/tmp/glib.symbols; \
    done; \
    sort -u -o /tmp/glib.symbols /tmp/glib.symbols; \
    if comm -12 /tmp/cpp.exports /tmp/glib.symbols | grep . >&2; then \
        echo "libvips-cpp.so.42 defines GLib's symbols, above: it holds a copy of GLib of its own" >&2; \
        exit 1; \
    fi; \
    nm /out/lib/libvips-cpp.so.42 >/tmp/nm; \
    if awk 'NF == 3 {print $3}' /tmp/nm | sort -u | comm -12 - /tmp/glib.symbols | grep . >&2; then \
        echo "libvips-cpp.so.42 holds GLib's code, above, hidden: it holds a copy of GLib of its own" >&2; \
        exit 1; \
    fi; \
    comm -12 /tmp/cpp.imports /tmp/glib.symbols >/tmp/cpp.glib; \
    test -s /tmp/cpp.glib; \
    if comm -23 /tmp/cpp.glib /tmp/vips.exports | grep . >&2; then \
        echo "libvips-cpp.so.42 calls GLib's symbols, above, that libvips.so.42 does not export" >&2; \
        exit 1; \
    fi; \
    grep -qx g_object_unref /tmp/vips.exports; \
    grep -qx g_input_stream_read /tmp/vips.exports; \
    while read -r archive; do \
        case "${archive##*/}" in \
            libglib-2.0.a | libgobject-2.0.a | libgio-2.0.a) continue ;; \
            *) ;; \
        esac; \
        nm -g --defined-only "${archive}" >/tmp/nm; \
        if awk 'NF == 3 {print $3}' /tmp/nm | sort -u | comm -12 - /tmp/vips.exports | grep . >&2; then \
            echo "libvips.so.42 exports symbols of ${archive##*/}, above, which it should hide" >&2; \
            exit 1; \
        fi; \
    done </tmp/linked; \
    readelf -d /out/lib/libvips-cpp.so.42 >/tmp/dynamic; \
    grep -Fq '(RUNPATH)            Library runpath: [$ORIGIN]' /tmp/dynamic; \
    grep -Fq 'Shared library: [libvips.so.42]' /tmp/dynamic; \
    nm -D --undefined-only /out/lib/libvips.so.42 >/tmp/symbols; \
    grep -q ' U __stack_chk_fail' /tmp/symbols; \
    grep -Eq ' U __[a-z]+_chk(@|$)' /tmp/symbols; \
    rm /tmp/vips.exports /tmp/cpp.exports /tmp/cpp.imports /tmp/glib.symbols /tmp/cpp.glib /tmp/dynamic /tmp/symbols /tmp/nm
# The whole stage is the point: check-elf and the runtime trees it reads
# sit at fixed paths in it, which the header above spells out
# hadolint ignore=DL3067
COPY --from=check-elf / /
# The shared libraries the carrier ships: every library libvips.so.42
# needs, and each of those needs in turn, that not every runtime tree
# ships, each DHI's file as DHI built it, with its soname a link to it,
# into /out/lib; /tmp/shipped lists each file DHI installed, for the SBOM.
# They must be exactly the libraries libvips.so.42's link names above. Then
# check-elf on each ELF file of /out/lib, with the carrier's root, and
# none may use thread-local storage in the initial-exec model, which takes
# room the loader keeps for libraries loaded late, and fails when it runs
# out: no DF_STATIC_TLS flag, which amd64's linker sets for it, and no
# dynamic relocation of its types, R_X86_64_TPOFF64 or
# R_AARCH64_TLS_TPREL64, since arm64's linker sets no flag. One
# command a line, not joined by &&: bash ignores -e in a loop that is part
# of an && list. /tmp/queue is a work list the loop reads while it appends
# each library's own needs to it, which read takes up when it gets there
# hadolint ignore=SC2094
RUN lib="/usr/lib/$(gcc -dumpmachine)"; \
    install -d /records; \
    readelf -d /out/lib/libvips.so.42 | sed -n 's/.*(NEEDED).*\[\(.*\)\]$/\1/p' >/tmp/queue; \
    : >/tmp/shipped; \
    while read -r name; do \
        found=0; \
        for tree in /runtimes/*/; do \
            if compgen -G "${tree}usr/lib/${name}" >/dev/null || compgen -G "${tree}usr/lib/*-linux-gnu/${name}" >/dev/null; then \
                found=$((found + 1)); \
            fi; \
        done; \
        if ((found == 4)) || [[ -e "/out/lib/${name}" ]]; then \
            continue; \
        fi; \
        file=$(readlink -f "${lib}/${name}"); \
        if [[ ! -f "${file}" ]]; then \
            echo "libvips needs ${name}, which neither every runtime nor ${lib} holds" >&2; \
            exit 1; \
        fi; \
        install -m 0644 "${file}" "/out/lib/${file##*/}"; \
        if [[ "${file##*/}" != "${name}" ]]; then \
            ln -s "${file##*/}" "/out/lib/${name}"; \
        fi; \
        echo "${file}" >>/tmp/shipped; \
        readelf -d "${file}" | sed -n 's/.*(NEEDED).*\[\(.*\)\]$/\1/p' >>/tmp/queue; \
    done </tmp/queue; \
    sed 's|.*/||; s|\.so.*||' /tmp/shipped | sort >/tmp/shipped.names; \
    for name in ${LIBVIPS_SHARED}; do \
        echo "lib${name}"; \
    done | sort | diff -u - /tmp/shipped.names; \
    for file in /out/lib/*.so.*; do \
        if [[ ! -L "${file}" ]]; then \
            check-elf "${file}" "/lib/${file##*/}" /out >>/records/needs.txt; \
            readelf -d "${file}" >/tmp/dynamic; \
            readelf -rW "${file}" >/tmp/relocations; \
            if grep -E '\(FLAGS\).*STATIC_TLS' /tmp/dynamic >&2 \
                || grep -E 'R_X86_64_TPOFF(32|64)|R_AARCH64_TLS_TPREL' /tmp/relocations >&2; then \
                echo "${file##*/} uses the initial-exec model of thread-local storage, above, which a library loaded late, as Node loads sharp, cannot count on" >&2; \
                exit 1; \
            fi; \
        fi; \
    done; \
    rm /tmp/queue /tmp/shipped.names /tmp/dynamic /tmp/relocations
# The carrier's /lib, where a consumer puts it, at a path no loader
# searches, loads under the Node 22 runtime's own loader and libraries,
# with nothing else, as sharp loads it: libvips-load opens a module built
# as sharp's module is, with the flags the carrier's vips-cpp.pc gives and
# a RUNPATH of that directory, by its path, after start-up, and the module
# turns a JPEG-compressed TIFF, a PNG and a JPEG into WebP, and a WebP into
# PNG, through libvips-cpp.so.42's vips::VImage, so libvips-cpp, libvips,
# libtiff, libjpeg, libpng and libwebp all run. Each library the carrier
# ships must then be mapped, from that directory, once, and every other
# from the runtime's tree, so none is missing and none is in the process
# twice. The build image's own libraries cannot stand in: a library mapped
# from anywhere else fails the check.
COPY build/libvips-load/ /tmp/libvips-load-src/
RUN gcc -O2 -fPIE -pie -Wl,-z,relro,-z,now -o /tmp/libvips-load /tmp/libvips-load-src/libvips-load.c; \
    pc=(env PKG_CONFIG_LIBDIR=/out/lib/pkgconfig PKG_CONFIG_PATH= pkg-config); \
    read -r -a flags <<<"$("${pc[@]}" --cflags --libs vips-cpp)"; \
    g++ -std=c++17 -O2 -fPIC -shared -Wl,-z,relro,-z,now,-z,text -Wl,-rpath,/usr/local/lib/libvips \
        -o /tmp/libvips-module.so /tmp/libvips-load-src/module.cpp "${flags[@]}"; \
    install -d /usr/local/lib/libvips; \
    cp -R /out/lib/. /usr/local/lib/libvips/; \
    vips=(env LD_LIBRARY_PATH=/opt/libvips/lib /opt/libvips/bin/vips); \
    "${vips[@]}" black /tmp/black.v 16 16 --bands 3; \
    "${vips[@]}" tiffsave /tmp/black.v /tmp/in.tif --compression jpeg; \
    "${vips[@]}" copy /tmp/black.v /tmp/in.png; \
    "${vips[@]}" copy /tmp/black.v /tmp/in.jpg; \
    "${vips[@]}" copy /tmp/black.v /tmp/in.webp; \
    node=/runtimes/node22/usr/lib/$(gcc -dumpmachine); \
    loader=("${node}"/ld-linux-*.so.*); \
    env -u LD_LIBRARY_PATH "${loader[0]}" --inhibit-cache --library-path "${node}" \
        /tmp/libvips-load /tmp/libvips-module.so \
        /tmp/in.tif /tmp/tif.webp /tmp/in.png /tmp/png.webp /tmp/in.jpg /tmp/jpg.webp /tmp/in.webp /tmp/webp.png \
        | sort -u >/tmp/mapped; \
    cat /tmp/mapped; \
    for out in /tmp/tif.webp /tmp/png.webp /tmp/jpg.webp /tmp/webp.png; do \
        if [[ ! -s "${out}" ]]; then \
            echo "libvips-load wrote no ${out}" >&2; \
            exit 1; \
        fi; \
    done; \
    if grep -vE "^(/usr/local/lib/libvips/|${node}/|/tmp/libvips-module\.so$)" /tmp/mapped >&2; then \
        echo "the libraries above were mapped from outside the carrier's /lib and the Node 22 runtime" >&2; \
        exit 1; \
    fi; \
    for file in /out/lib/*.so*; do \
        real=$(basename "$(readlink -f "${file}")"); \
        if ! grep -Fqx "/usr/local/lib/libvips/${real}" /tmp/mapped; then \
            echo "${real}, in the carrier's /lib, was not mapped from /usr/local/lib/libvips" >&2; \
            exit 1; \
        fi; \
    done; \
    if sed 's|.*/||; s|\.so.*||' /tmp/mapped | sort | uniq -d | grep . >&2; then \
        echo "the libraries above are mapped twice" >&2; \
        exit 1; \
    fi; \
    rm -rf /usr/local/lib/libvips /tmp/libvips-load /tmp/libvips-load-src /tmp/libvips-module.so /tmp/black.v /tmp/in.* /tmp/*.webp /tmp/webp.png /tmp/mapped
# The components, and the notices under /doc/libvips/: libvips, at the
# release LIBVIPS_VERSION names, by its purl, with the commit it was built
# from, and libnsgif, the GIF decoder libvips' source holds; each library
# built from source in the libvips-deps stage, by its purl, or dav1d by
# its CPE, as ffmpeg-servarr gives it, with its commit; each with the
# licence its own files give, which the build checks they still give, and
# its licence files as its source has them. And each DHI package that a
# static archive libvips.so.42 took members from came from, as its linker
# map lists them, that a shared library shipped in /lib/ came from, or
# that a GLib header shipped under /include/ came from, by the package URL of that build, at the version dpkg reports,
# with the SHA-256 of its .deb, and its copyright file, as Debian writes
# it; its licence is the one that file gives for Files: *, or each it
# gives when it has no such paragraph, by its SPDX id where the name
# Debian gives is one, and by that name otherwise. A pinned package the
# link takes nothing from is not a component. An archive that no package
# or source owns fails the build, as does a package that is not pinned
# above, or a source built above that the link takes nothing from.
RUN python3 - "${LIBVIPS_VERSION#v}" "${LIBVIPS_COMMIT}" "${TARGETARCH}" >/records/sbom.cdx.json <<'EOF'
import json, os, shutil, subprocess, sys, urllib.parse
version, commit, arch = sys.argv[1:]
DOC = "/out/doc/libvips"


def fail(message):
    sys.exit(f"ERROR: {message}")


def text(path):
    with open(path, encoding="utf-8", errors="replace") as f:
        return " ".join(f.read().split())


def holds(path, *phrases):
    body = text(path)
    missing = [p for p in phrases if p not in body]
    if missing:
        fail(f"{path} no longer holds {missing!r}, the terms the SBOM records")


def ship(source, name):
    """Copies the tree of notices at source to DOC/name."""
    shutil.copytree(source, f"{DOC}/{name}", dirs_exist_ok=True)


# Each source-built library, the licence the SBOM gives it, and the file
# and phrases that hold its terms.
LGPL21 = ("GNU LESSER GENERAL PUBLIC LICENSE", "Version 2.1, February 1999")
BSD2 = ("Redistribution and use in source and binary forms, with or without modification, are permitted provided that the following conditions are met:",
        "1. Redistributions of source code must retain the above copyright notice, this list of conditions and the following disclaimer.",
        "2. Redistributions in binary form must reproduce the above copyright notice, this list of conditions and the following disclaimer in the documentation and/or other materials provided with the distribution.")
MIT = ("Permission is hereby granted, free of charge, to any person obtaining a copy",)
SOURCES = {
    "libexif": ("LGPL-2.0-or-later AND LGPL-2.1-or-later", "COPYING", LGPL21),
    "cgif": ("MIT", "LICENSE", MIT),
    "libimagequant": ("BSD-2-Clause", "COPYRIGHT", BSD2),
    "libheif": ("LGPL-3.0-or-later", "COPYING", ("GNU LESSER GENERAL PUBLIC LICENSE", "Version 3, 29 June 2007")),
    "highway": ("Apache-2.0 OR BSD-3-Clause", "LICENSE", ("dual-licensed under your choice of either the Apache License 2.0 or the BSD 3-Clause License",)),
    "util-linux": ("LGPL-2.1-or-later", "libmount/COPYING", ("version 2.1 of the License, or (at your option) any later version",)),
    "dav1d": ("BSD-2-Clause", "COPYING", BSD2),
    "libselinux": (None, "libselinux/LICENSE", ("This library (libselinux) is public domain software, i.e. not copyrighted.",)),
}
# A licence no SPDX id names, by the name its source gives it.
NAMED = {"libselinux": "public domain"}
DESCRIPTIONS = {
    "util-linux": "util-linux's libmount and libblkid",
}
# Debian's licence names, as its copyright files give them, that are SPDX
# ids or name one exactly.
SPDX = {
    "0BSD": "0BSD", "Apache-2.0": "Apache-2.0", "BSD-3-Clause": "BSD-3-Clause", "BSD-3-clause": "BSD-3-Clause",
    "Expat": "MIT", "MIT": "MIT", "Zlib": "Zlib", "GPL-2+": "GPL-2.0-or-later", "LGPL-2.1+": "LGPL-2.1-or-later",
}

holds("/src/libvips/LICENSE", *LGPL21)
holds("/src/libvips/libvips/foreign/libnsgif/COPYING", *MIT)
os.makedirs(f"{DOC}/libvips/libvips/foreign/libnsgif", exist_ok=True)
shutil.copyfile("/src/libvips/LICENSE", f"{DOC}/libvips/LICENSE")
shutil.copyfile("/src/libvips/libvips/foreign/libnsgif/COPYING", f"{DOC}/libvips/libvips/foreign/libnsgif/COPYING")
pedigree = {"commits": [{"uid": commit, "url": f"https://github.com/libvips/libvips/commit/{commit}"}]}
components = [
    {
        "type": "library",
        "name": "libvips",
        "version": version,
        "purl": f"pkg:github/libvips/libvips@v{version}",
        "licenses": [{"expression": "LGPL-2.1-or-later"}],
        "pedigree": pedigree,
    },
    {
        "type": "library",
        "name": "libnsgif",
        "version": "unstated",
        "purl": "pkg:generic/libnsgif",
        "description": "bundled in libvips, libvips/foreign/libnsgif",
        "licenses": [{"expression": "MIT"}],
        "pedigree": pedigree,
    },
]

# Each source built in the libvips-deps stage, by the archives it installs.
ARCHIVES = {
    "libexif.a": "libexif", "libcgif.a": "cgif", "libimagequant.a": "libimagequant", "libheif.a": "libheif",
    "libhwy.a": "highway", "libmount.a": "util-linux", "libblkid.a": "util-linux", "libdav1d.a": "dav1d",
    "libselinux.a": "libselinux",
}
# The toolchain's own archives, which every link takes from and no package
# of the carrier's is: GCC's runtime support, and glibc's non-shared part.
TOOLCHAIN = ("libgcc.a", "libc_nonshared.a")


def owner(path):
    found = subprocess.run(["dpkg", "-S", path], capture_output=True, text=True, check=False)
    if found.returncode != 0:
        fail(f"no DHI package owns {path}")
    return found.stdout.split(":")[0]


# What libvips.so.42 links, as its linker map says: each source and each
# DHI package with the archives it took members from.
with open("/tmp/linked", encoding="utf-8") as f:
    linked = [line.strip() for line in f if line.strip()]
owners, sources = {}, {}
for archive in linked:
    base = os.path.basename(archive)
    if base in TOOLCHAIN:
        continue
    if archive.startswith("/opt/libvips-deps/"):
        if base not in ARCHIVES:
            fail(f"libvips.so.42 links {archive}, which no source of the libvips-deps stage is known to install")
        sources.setdefault(ARCHIVES[base], []).append(base)
        continue
    owners.setdefault(owner(archive), []).append(base)
# The shared libraries the carrier ships in /lib/, by the package each
# came from.
shipped = {}
with open("/tmp/shipped", encoding="utf-8") as f:
    for path in (line.strip() for line in f if line.strip()):
        shipped.setdefault(owner(path), []).append(os.path.basename(path))
# The GLib headers the carrier ships under /include/, by the package each
# came from.
headers = {}
for root, _, files in os.walk("/usr/include/glib-2.0"):
    for file in files:
        headers.setdefault(owner(os.path.join(root, file)), []).append(file)
triplet = subprocess.run(["gcc", "-dumpmachine"], capture_output=True, text=True, check=True).stdout.strip()
headers.setdefault(owner(f"/usr/lib/{triplet}/glib-2.0/include/glibconfig.h"), []).append("glibconfig.h")

with open("/tmp/libvips-deps.txt", encoding="utf-8") as f:
    built = [line.split() for line in f if line.strip()]
if sorted(name for name, *_ in built) != sorted(SOURCES):
    fail(f"the libvips-deps stage built {sorted(n for n, *_ in built)}, not {sorted(SOURCES)}")
if sorted(sources) != sorted(SOURCES):
    fail(f"libvips.so.42 links archives of {sorted(sources)}, not of every source the libvips-deps stage built, {sorted(SOURCES)}")
for name, lib_version, lib_commit, url in built:
    licence, notice, phrases = SOURCES[name]
    notices = f"/opt/libvips-deps/share/doc/{name}"
    holds(f"{notices}/{notice}", *phrases)
    ship(notices, name)
    component = {
        "type": "library",
        "name": name,
        "version": lib_version,
        "description": f"{DESCRIPTIONS.get(name, name)}, whose {', '.join(sorted(sources[name]))} link into libvips.so.42 statically",
        "licenses": [{"license": {"name": NAMED[name]}}] if licence is None else [{"expression": licence}],
    }
    if name == "dav1d":
        component["cpe"] = f"cpe:2.3:a:videolan:dav1d:{lib_version}:*:*:*:*:*:*:*"
        component["pedigree"] = {"commits": [{"uid": lib_commit, "url": f"{url}/-/commit/{lib_commit}"}]}
    else:
        owner_repo = url.removeprefix("https://github.com/")
        tag = "" if name in ("highway", "libselinux") else "v"
        component["purl"] = f"pkg:github/{owner_repo.lower()}@{tag}{lib_version}"
        component["pedigree"] = {"commits": [{"uid": lib_commit, "url": f"{url}/commit/{lib_commit}"}]}
    components.append(component)


def licence(path):
    """The licences of a Debian copyright file: Files: *'s, or every one."""
    with open(path, encoding="utf-8") as f:
        paragraphs = f.read().split("\n\n")
    names = []
    for paragraph in paragraphs:
        fields = dict(line.split(": ", 1) for line in paragraph.splitlines() if ": " in line and not line.startswith(" "))
        name = fields.get("License", "").split("\n")[0].strip()
        if fields.get("Files") == "*" and name:
            return [name]
        if "Files" in fields and name and name not in names:
            names.append(name)
    if not names:
        fail(f"{path} gives no licence for any file")
    return names


with open("/tmp/dhi-packages", encoding="utf-8") as f:
    installed = {line.split()[0]: line.split()[1:] for line in f if line.strip()}
for package in sorted(set(owners) | set(headers) | set(shipped)):
    if package not in installed:
        fail(f"{package} holds {owners.get(package) or headers.get(package) or shipped.get(package)}, which the carrier holds, and is not one of the packages the stage pins")
    pkg_version, source, sha256 = installed[package]
    path = os.path.realpath(f"/usr/share/doc/{package}/copyright")
    os.makedirs(f"{DOC}/{package}", exist_ok=True)
    shutil.copyfile(path, f"{DOC}/{package}/copyright")
    licences = [{"license": {"id": SPDX[n]}} if n in SPDX else {"license": {"name": n}} for n in licence(path)]
    quoted = urllib.parse.quote(pkg_version, safe="")
    components.append({
        "type": "library",
        "name": package,
        "version": pkg_version,
        "purl": f"pkg:deb/dhi/{package}@{quoted}?arch={arch}&distro=dhi-13&upstream={source}",
        "description": f"DHI's {package}, " + ", and ".join(
            ([f"whose {', '.join(sorted(owners[package]))} link into libvips.so.42 statically"] if package in owners else [])
            + ([f"whose {', '.join(sorted(shipped[package]))} ships in /lib/"] if package in shipped else [])
            + ([f"whose GLib headers, {len(headers[package])} files, ship under /include/"] if package in headers else [])),
        "licenses": licences,
        "hashes": [{"alg": "SHA-256", "content": sha256}],
    })
json.dump({"bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1, "components": components}, sys.stdout, indent=2)
print()
EOF

FROM libvips-seerr AS libvips-seerr-records
ARG PACKAGE
ARG TAG
ARG TARGETARCH
ARG TOOLCHAIN_IMAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS libvips-seerr-carrier
COPY --from=libvips-seerr /out/ /
COPY --from=libvips-seerr-records /records/ /records/
LABEL org.opencontainers.image.source="https://github.com/divbast/native-tools" \
      org.opencontainers.image.description="libvips' libvips.so.42 and libvips-cpp.so.42 for Seerr's sharp, with their image libraries linked in, built from source on Docker Hardened Images, for an image to copy by digest"

# pdftohtml for changedetection.io, variants/poppler-changedetection.env:
# poppler's pdftohtml alone, which changedetection.io runs on each PDF it
# watches, `pdftohtml -stdout - -s out.pdf -i`, for the PDF's text as
# HTML. poppler is built with CMake, from the cmake stage, as a static
# library of position-independent code, which links into pdftohtml, with
# every optional part off but the command-line programs, of which only
# pdftohtml is built, and Brotli, for PDF streams compressed with it: no
# Cairo, GLib, Qt, C++ bindings, NSS, GPGME, libcurl, lcms2, Boost or
# HarfBuzz, and no image library, so that no package the build image holds
# can switch one on. It reads FreeType, Fontconfig, Brotli and zlib from
# DHI's packages, pinned as the toolchain's are,
# which Renovate moves with them. DHI's static archives of libpng and
# expat, which FreeType and Fontconfig need, are not position-independent
# code on amd64, so FreeType and Fontconfig link shared, from DHI's
# runtime packages, and the carrier ships in /lib each library they need
# that not every runtime ships. For the SBOM, each package's version,
# source package and the SHA-256 DHI's index gives its .deb, read before
# the index is deleted.
FROM toolchain AS poppler-changedetection
ARG POPPLER_VERSION
ARG POPPLER_COMMIT
ARG TARGETARCH
COPY apt.lock.json /tmp/
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
# One command a line, not joined by &&: bash ignores -e in a loop that is
# part of an && list, and a failed check in one would pass unseen.
RUN apt-locked install poppler-changedetection; \
    for package in libbrotli1 libbz2-1.0 libexpat1 libfontconfig1 libfreetype6 libpng16-16t64; do \
        dpkg-query -W -f '${Version} ${source:Package}\n' "${package}" >/tmp/package; \
        read -r version source </tmp/package; \
        apt-cache show --no-all-versions "${package}=${version}" >/tmp/package; \
        sha256=$(sed -n 's/^SHA256: //p' /tmp/package); \
        [[ "${sha256}" =~ ^[0-9a-f]{64}$ ]]; \
        echo "${package} ${version} ${source} ${sha256}" >>/tmp/dhi-packages; \
    done; \
    rm -rf /var/lib/apt/lists/* /tmp/package
COPY --from=cmake /opt/cmake /opt/cmake
# Fetched by commit, which git checks against its hash, and its tag asked
# for separately, peeled, so a tag moved upstream fails the build.
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://gitlab.freedesktop.org/poppler/poppler.git "${POPPLER_COMMIT}" "${POPPLER_VERSION}" /src/poppler
# POPPLER_SHARED names, once, each DHI library the carrier ships in /lib,
# which the steps below all read.
ENV POPPLER_SHARED="brotlicommon brotlidec bz2 expat fontconfig freetype png16"
# poppler, static, of position-independent code, and pdftohtml alone, with
# no network, so nothing is fetched behind the pins; with a stack
# protector, FORTIFY_SOURCE, PIE and full RELRO. CMake keeps these flags
# after its own. Every optional part is off by name, and Fontconfig, the
# font configuration DHI's packages give, by name too. CMake only warns of
# an option the project does not read, so the build fails on that warning:
# an option a new release renamed would otherwise be dropped unseen.
# pdftohtml's RUNPATH is $ORIGIN/../lib/poppler alone, as CMake writes it
# for an install: a build's RUNPATH would end in an empty entry, which
# searches the working directory. pdftohtml needs every library of
# POPPLER_SHARED itself, whether or not it calls one: a RUNPATH serves only
# the needs of the file that holds it, so the loader maps each from
# /usr/local/lib/poppler/ before FreeType's or Fontconfig's own needs are
# looked for, and those find the copies already mapped by their names.
# DHI's libraries carry no RUNPATH of their own, and stay as DHI built
# them. Again, the same shell: hadolint reads the RUN below as POSIX sh
# after the ENV above, which BuildKit does not.
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
# $ORIGIN is the loader's, which CMake writes as it is, not the shell's
# hadolint ignore=SC2016
RUN --network=none shipped=(); \
    for name in ${POPPLER_SHARED}; do \
        shipped+=("-l${name}"); \
    done; \
    CFLAGS="-O2 -fstack-protector-strong -U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3" \
        CXXFLAGS="-O2 -fstack-protector-strong -U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3" \
        LDFLAGS="-pie -Wl,-z,relro,-z,now -Wl,--enable-new-dtags -Wl,--no-as-needed ${shipped[*]} -Wl,--as-needed" \
        /opt/cmake/bin/cmake -S /src/poppler -B /tmp/poppler \
        -DCMAKE_BUILD_TYPE=Release -DCMAKE_POSITION_INDEPENDENT_CODE=ON -DBUILD_SHARED_LIBS=OFF \
        -DCMAKE_BUILD_WITH_INSTALL_RPATH=ON '-DCMAKE_INSTALL_RPATH=$ORIGIN/../lib/poppler' \
        -DFONT_CONFIGURATION=fontconfig -DENABLE_UTILS=ON \
        -DENABLE_CPP=OFF -DENABLE_GLIB=OFF -DENABLE_GOBJECT_INTROSPECTION=OFF -DENABLE_QT5=OFF -DENABLE_QT6=OFF \
        -DENABLE_NSS3=OFF -DENABLE_GPGME=OFF -DENABLE_LIBCURL=OFF -DENABLE_LCMS=OFF -DENABLE_BOOST=OFF \
        -DENABLE_HARFBUZZ=OFF -DENABLE_BROTLI=ON -DENABLE_LIBOPENJPEG=OFF -DENABLE_LIBJPEG=OFF \
        -DENABLE_LIBTIFF=OFF -DWITH_PNG=OFF -DWITH_Cairo=OFF \
        -DBUILD_GTK_TESTS=OFF -DBUILD_QT5_TESTS=OFF -DBUILD_QT6_TESTS=OFF -DBUILD_CPP_TESTS=OFF \
        -DBUILD_MANUAL_TESTS=OFF \
        2>&1 | tee /tmp/poppler-configure.log \
    && if grep -A20 'Manually-specified variables were not used' /tmp/poppler-configure.log >&2; then \
        echo "CMake did not read the options above: this poppler names them otherwise" >&2; \
        exit 1; \
    fi \
    && /opt/cmake/bin/cmake --build /tmp/poppler -j"$(nproc)" --target pdftohtml \
    && install -D -m 0755 /tmp/poppler/utils/pdftohtml /out/pdftohtml
# pdftohtml must call the stack protector's check and a FORTIFY_SOURCE
# check, so the flags reached its build, and must need no poppler library:
# poppler is linked in. Its RUNPATH must be $ORIGIN/../lib/poppler and
# nothing else, with no RPATH, so that from /usr/local/bin/pdftohtml it
# finds the carrier's /lib copied to /usr/local/lib/poppler/. Each nm and
# readelf writes a file of its own before a check reads it, so one that
# fails fails the build, never a check. $ORIGIN is the loader's, which
# readelf prints as it is, not the shell's
# hadolint ignore=SC2016
RUN nm -D --undefined-only /out/pdftohtml >/tmp/symbols; \
    grep -q ' U __stack_chk_fail' /tmp/symbols; \
    grep -Eq ' U __[a-z]+_chk(@|$)' /tmp/symbols; \
    readelf -d /out/pdftohtml >/tmp/dynamic; \
    if grep -E '\(NEEDED\).*\[libpoppler' /tmp/dynamic >&2; then \
        echo "pdftohtml needs a poppler library, above: poppler must link in" >&2; \
        exit 1; \
    fi; \
    runpath=$(grep -E '\((RUNPATH|RPATH)\)' /tmp/dynamic || true); \
    if [[ "${runpath}" != *'(RUNPATH)            Library runpath: [$ORIGIN/../lib/poppler]' || "${runpath}" == *$'\n'* ]]; then \
        echo "pdftohtml's RUNPATH and RPATH are \"${runpath}\", not RUNPATH \$ORIGIN/../lib/poppler alone" >&2; \
        exit 1; \
    fi; \
    rm /tmp/symbols /tmp/dynamic
# The whole stage is the point: check-elf and the runtime trees it reads
# sit at fixed paths in it, which the header above spells out
# hadolint ignore=DL3067
COPY --from=check-elf / /
# The shared libraries the carrier ships: every library pdftohtml needs,
# and each of those needs in turn, that not every runtime tree ships, each
# DHI's file as DHI built it, with its soname a link to it, into /out/lib;
# /tmp/shipped lists each file DHI installed, for the SBOM. They must be
# exactly POPPLER_SHARED: FreeType, Fontconfig and those of their own
# libraries that not every runtime ships, libpng, Brotli's decoder and its
# common library, bzip2's library and expat. Then check-elf on pdftohtml
# and on each ELF file of /out/lib, with the carrier's root. One command a
# line, not joined by &&: bash ignores -e in a loop that is part of an &&
# list.
# /tmp/queue is a work list the loop reads while it appends each library's
# own needs to it, which read takes up when it gets there
# hadolint ignore=SC2094
RUN lib="/usr/lib/$(gcc -dumpmachine)"; \
    install -d /records /out/lib; \
    readelf -d /out/pdftohtml | sed -n 's/.*(NEEDED).*\[\(.*\)\]$/\1/p' >/tmp/queue; \
    : >/tmp/shipped; \
    while read -r name; do \
        found=0; \
        for tree in /runtimes/*/; do \
            if compgen -G "${tree}usr/lib/${name}" >/dev/null || compgen -G "${tree}usr/lib/*-linux-gnu/${name}" >/dev/null; then \
                found=$((found + 1)); \
            fi; \
        done; \
        if ((found == 4)) || [[ -e "/out/lib/${name}" ]]; then \
            continue; \
        fi; \
        file=$(readlink -f "${lib}/${name}"); \
        if [[ ! -f "${file}" ]]; then \
            echo "pdftohtml needs ${name}, which neither every runtime nor ${lib} holds" >&2; \
            exit 1; \
        fi; \
        install -m 0644 "${file}" "/out/lib/${file##*/}"; \
        if [[ "${file##*/}" != "${name}" ]]; then \
            ln -s "${file##*/}" "/out/lib/${name}"; \
        fi; \
        echo "${file}" >>/tmp/shipped; \
        readelf -d "${file}" | sed -n 's/.*(NEEDED).*\[\(.*\)\]$/\1/p' >>/tmp/queue; \
    done </tmp/queue; \
    sed 's|.*/||; s|\.so.*||' /tmp/shipped | sort >/tmp/shipped.names; \
    for name in ${POPPLER_SHARED}; do \
        echo "lib${name}"; \
    done | sort | diff -u - /tmp/shipped.names; \
    check-elf /out/pdftohtml /pdftohtml /out >>/records/needs.txt; \
    for file in /out/lib/*.so*; do \
        if [[ ! -L "${file}" ]]; then \
            check-elf "${file}" "/lib/${file##*/}" /out >>/records/needs.txt; \
        fi; \
    done; \
    rm /tmp/queue /tmp/shipped.names
# pdftohtml where changedetection.io's image puts it, /usr/local/bin, and
# the carrier's /lib at /usr/local/lib/poppler/, with the Python 3.15
# runtime tree changedetection.io runs on, and nothing else: run through
# that tree's own loader, which is told to search the tree alone, and no
# cache, so pdftohtml finds the carrier's libraries through its RUNPATH
# alone. Every library it maps must come from /usr/local/lib/poppler/ or
# the tree, and each library of /out/lib that the tree does not ship must
# be mapped from /usr/local/lib/poppler/: the loader searches its
# --library-path before a RUNPATH, so libbz2 and libexpat, which this tree
# ships, come from it here, where in the runtime itself, whose tree is the
# loader's default path, searched after the RUNPATH, they come from
# /usr/local/lib/poppler/, which check-variant checks there. And
# check-poppler must pass: pdftohtml -v must name the pinned release, and
# pdftohtml must turn the fixture PDF into HTML that holds the fixture's
# text.
COPY --chmod=0755 build/check-poppler.sh /usr/local/bin/check-poppler
COPY build/testdata/poppler/ /tmp/poppler-check/
RUN tree="/runtimes/python3.15/usr/lib/$(gcc -dumpmachine)"; \
    loader=("${tree}"/ld-linux-*.so.*); \
    test -f "${loader[0]}"; \
    install -D -m 0755 /out/pdftohtml /usr/local/bin/pdftohtml; \
    install -d /usr/local/lib/poppler; \
    cp -P /out/lib/* /usr/local/lib/poppler/; \
    run=(env -u LD_LIBRARY_PATH "${loader[0]}" --inhibit-cache --library-path "${tree}"); \
    "${run[@]}" --list /usr/local/bin/pdftohtml >/tmp/mapped; \
    cat /tmp/mapped; \
    if grep -v -E "=> (/usr/local/bin/\.\./lib/poppler/|/usr/local/lib/poppler/|${tree}/)" /tmp/mapped | grep -v -E "^[[:space:]]*(linux-vdso|/lib/ld-linux|${tree}/ld-linux)" >&2; then \
        echo "pdftohtml maps the libraries above from outside /usr/local/lib/poppler/ and the Python 3.15 runtime" >&2; \
        exit 1; \
    fi; \
    for file in /out/lib/*.so.*; do \
        if [[ -L "${file}" ]]; then \
            continue; \
        fi; \
        readelf -d "${file}" >/tmp/dynamic; \
        soname=$(sed -n 's/.*(SONAME).*\[\(.*\)\]$/\1/p' /tmp/dynamic); \
        if [[ -e "${tree}/${soname}" ]]; then \
            continue; \
        fi; \
        if ! grep -Fq -e "=> /usr/local/bin/../lib/poppler/${soname} " -e "=> /usr/local/lib/poppler/${soname} " /tmp/mapped; then \
            echo "${file##*/}, in the carrier's /lib, is not mapped from /usr/local/lib/poppler/ by its soname, ${soname}" >&2; \
            exit 1; \
        fi; \
    done; \
    printf '#!/bin/bash\nexec %s"$@"\n' "$(printf '%q ' "${run[@]}" /usr/local/bin/pdftohtml)" >/tmp/pdftohtml-python315; \
    chmod 0755 /tmp/pdftohtml-python315; \
    check-poppler /tmp/pdftohtml-python315 "${POPPLER_VERSION#poppler-}" /tmp/poppler-check/fixture.pdf /tmp/poppler-check/expected.txt; \
    rm -rf /tmp/mapped /tmp/dynamic /tmp/pdftohtml-python315 /tmp/poppler-check /usr/local/bin/pdftohtml /usr/local/lib/poppler
# The components, and the notices under /doc/poppler/: poppler, at the
# release POPPLER_VERSION names, by its CPE and its purl, with the commit
# it was built from, its licence the one its README-XPDF gives, which the
# build checks it still gives, and that file with COPYING and COPYING3, the
# two licences it names. And each DHI package that a shared library
# shipped in /lib/ came from, by the package URL of that build, at the
# version dpkg reports, with the SHA-256 of its .deb, and its copyright
# file, as Debian writes it; its licence is the one that file gives for
# Files: *, or each it gives when it has no such paragraph, by its SPDX id
# where the name Debian gives is one, and by that name otherwise.
# libfontconfig1's copyright file is not in Debian's machine-readable
# form and names no licence: its one licence is SPDX's HPND-sell-variant,
# by its text, which the build checks the file still holds. A package
# that is not pinned above fails the build.
RUN python3 - "${POPPLER_VERSION#poppler-}" "${POPPLER_COMMIT}" "${TARGETARCH}" >/records/sbom.cdx.json <<'PYTHON'
import json, os, shutil, subprocess, sys, urllib.parse
version, commit, arch = sys.argv[1:]
DOC = "/out/doc/poppler"


def fail(message):
    sys.exit(f"ERROR: {message}")


def holds(path, *phrases):
    with open(path, encoding="utf-8", errors="replace") as f:
        body = " ".join(f.read().split())
    missing = [p for p in phrases if p not in body]
    if missing:
        fail(f"{path} no longer holds {missing!r}, the terms the SBOM records")


# Debian's licence names, as its copyright files give them, that are SPDX
# ids or name one exactly.
SPDX = {
    "BSD-3-Clause": "BSD-3-Clause", "BSD-3-clause": "BSD-3-Clause", "Expat": "MIT", "MIT": "MIT", "Zlib": "Zlib",
    "GPL-2+": "GPL-2.0-or-later", "LGPL-2.1+": "LGPL-2.1-or-later", "libpng-2.0": "libpng-2.0", "FTL": "FTL",
}

# The packages whose copyright file names no licence, each with the SPDX
# id of the one licence it holds and the phrases of that licence's text.
UNNAMED = {
    "libfontconfig1": ("HPND-sell-variant", (
        "Permission to use, copy, modify, distribute, and sell this software and its documentation for any purpose is hereby granted without fee, provided that the above copyright notice appear in all copies and that both that copyright notice and this permission notice appear in supporting documentation,",
        "makes no representations about the suitability of this software for any purpose. It is provided \"as is\" without express or implied warranty.",
    )),
}

holds("/src/poppler/README-XPDF", "GPL v2 only", "GPL v3 only", "COPYING for GPL v2, COPYING3 for GPL v3.")
holds("/src/poppler/COPYING", "GNU GENERAL PUBLIC LICENSE", "Version 2, June 1991")
holds("/src/poppler/COPYING3", "GNU GENERAL PUBLIC LICENSE", "Version 3, 29 June 2007")
os.makedirs(DOC, exist_ok=True)
for notice in ("README-XPDF", "COPYING", "COPYING3"):
    shutil.copyfile(f"/src/poppler/{notice}", f"{DOC}/{notice}")
components = [
    {
        "type": "application",
        "name": "poppler",
        "version": version,
        "description": "poppler's pdftohtml, with poppler linked in statically",
        "cpe": f"cpe:2.3:a:freedesktop:poppler:{version}:*:*:*:*:*:*:*",
        "purl": f"pkg:generic/poppler@{version}?vcs_url=" + urllib.parse.quote(f"git+https://gitlab.freedesktop.org/poppler/poppler.git@{commit}", safe=""),
        "licenses": [{"expression": "GPL-2.0-only OR GPL-3.0-only"}],
        "pedigree": {"commits": [{"uid": commit, "url": f"https://gitlab.freedesktop.org/poppler/poppler/-/commit/{commit}"}]},
    },
]


def owner(path):
    found = subprocess.run(["dpkg", "-S", path], capture_output=True, text=True, check=False)
    if found.returncode != 0:
        fail(f"no DHI package owns {path}")
    return found.stdout.split(":")[0]


def licence(path):
    """The licences of a Debian copyright file: Files: *'s, or every one."""
    with open(path, encoding="utf-8") as f:
        paragraphs = f.read().split("\n\n")
    names = []
    for paragraph in paragraphs:
        fields = dict(line.split(": ", 1) for line in paragraph.splitlines() if ": " in line and not line.startswith(" "))
        name = fields.get("License", "").split("\n")[0].strip()
        if fields.get("Files") == "*" and name:
            return [name]
        if "Files" in fields and name and name not in names:
            names.append(name)
    if not names:
        fail(f"{path} gives no licence for any file")
    return names


# The shared libraries the carrier ships in /lib/, by the package each
# came from.
shipped = {}
with open("/tmp/shipped", encoding="utf-8") as f:
    for path in (line.strip() for line in f if line.strip()):
        shipped.setdefault(owner(path), []).append(os.path.basename(path))
with open("/tmp/dhi-packages", encoding="utf-8") as f:
    installed = {line.split()[0]: line.split()[1:] for line in f if line.strip()}
for package in sorted(shipped):
    if package not in installed:
        fail(f"{package} holds {shipped[package]}, which the carrier ships, and is not one of the packages the stage pins")
    pkg_version, source, sha256 = installed[package]
    path = os.path.realpath(f"/usr/share/doc/{package}/copyright")
    os.makedirs(f"{DOC}/{package}", exist_ok=True)
    shutil.copyfile(path, f"{DOC}/{package}/copyright")
    if package in UNNAMED:
        spdx, phrases = UNNAMED[package]
        holds(path, *phrases)
        licences = [{"license": {"id": spdx}}]
    else:
        licences = [{"license": {"id": SPDX[n]}} if n in SPDX else {"license": {"name": n}} for n in licence(path)]
    quoted = urllib.parse.quote(pkg_version, safe="")
    components.append({
        "type": "library",
        "name": package,
        "version": pkg_version,
        "purl": f"pkg:deb/dhi/{package}@{quoted}?arch={arch}&distro=dhi-13&upstream={source}",
        "description": f"DHI's {package}, whose {', '.join(sorted(shipped[package]))} ships in /lib/",
        "licenses": licences,
        "hashes": [{"alg": "SHA-256", "content": sha256}],
    })
json.dump({"bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1, "components": components}, sys.stdout, indent=2)
print()
PYTHON

FROM poppler-changedetection AS poppler-changedetection-records
ARG PACKAGE
ARG TAG
ARG TARGETARCH
ARG TOOLCHAIN_IMAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS poppler-changedetection-carrier
COPY --from=poppler-changedetection /out/ /
COPY --from=poppler-changedetection-records /records/ /records/
LABEL org.opencontainers.image.source="https://github.com/divbast/native-tools" \
      org.opencontainers.image.description="poppler's pdftohtml for changedetection.io, with the shared libraries it needs, built from source on Docker Hardened Images, for an image to copy by digest"

# resvg, the SVG renderer: its command line, which reads an SVG and writes
# a PNG. This stage fetches its source, since the Rust image has no git.
FROM toolchain AS resvg-source
ARG RESVG_VERSION
ARG RESVG_COMMIT
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --chmod=0755 build/fetch-commit.sh /usr/local/bin/fetch-commit
RUN fetch-commit https://github.com/linebender/resvg.git "${RESVG_COMMIT}" "${RESVG_VERSION}" /src/resvg

# resvg compiled, with its default features, in DHI's Rust image. cargo
# fetches each crate by the sha256 in resvg's Cargo.lock, and then compiles
# with no network. Rust links glibc and libgcc_s shared, and every crate
# into the program. For the SBOM, /src also takes the crates in the
# program, without the build scripts' and the procedural macros', which run
# in the compiler alone; what cargo knows of each; and the compiler's own
# version and commit.
FROM ${RUST_IMAGE} AS resvg-build
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
COPY --from=resvg-source /src /src
WORKDIR /src/resvg
RUN cargo fetch --locked
RUN --network=none cargo build --release --locked -p resvg --bin resvg --target-dir /target \
    && cargo tree --locked -p resvg --edges normal,no-proc-macro --prefix none --format '{p}' >/src/crates.txt \
    && cargo metadata --locked --format-version 1 >/src/metadata.json \
    && rustc -vV >/src/rustc.txt

# resvg checked, and its records written, back in the toolchain. It must
# name the pinned release, and need no library but glibc's and libgcc_s,
# fewer than check-elf allows, so that an image with neither zlib nor
# libstdc++ can run it too.
# The SBOM names resvg, each crate linked into it, by its sha256 in
# Cargo.lock, or by resvg's commit for the crates of resvg's own
# repository, and Rust, whose standard library is linked in too, by its
# commit and the image it came from. /doc/resvg holds resvg's licence files,
# and under /doc/resvg/<crate>-<version> those each crate's source holds.
FROM toolchain AS resvg
ARG RESVG_VERSION
ARG RESVG_COMMIT
ARG RUST_IMAGE
COPY --from=resvg-build /src /src
COPY --from=resvg-build /root/.cargo/registry/src /root/.cargo/registry/src
COPY --from=resvg-build /target/release/resvg /out/resvg
# The whole stage is the point: check-elf and the runtime trees it reads
# sit at fixed paths in it, which the header above spells out
# hadolint ignore=DL3067
COPY --from=check-elf / /
SHELL ["/bin/bash", "-euo", "pipefail", "-c"]
RUN install -d /records \
    && check-elf /out/resvg /resvg >>/records/needs.txt \
    && others=$(cut -d' ' -f2- /records/needs.txt | tr ' ' '\n' | grep -Ev '^(lib(c|m|gcc_s)|ld-linux.*)\.so\.[0-9]+$' || true) \
    && if [[ -n "${others}" ]]; then \
        echo "resvg needs ${others}, which is neither glibc's nor libgcc_s" >&2; \
        exit 1; \
    fi \
    && reported=$(/out/resvg --version) \
    && if [[ "${reported}" != "${RESVG_VERSION#v}" ]]; then \
        echo "resvg reports ${reported}, not ${RESVG_VERSION#v}" >&2; \
        exit 1; \
    fi
RUN python3 - "${RESVG_VERSION#v}" "${RESVG_COMMIT}" "${RUST_IMAGE}" >/records/sbom.cdx.json <<'EOF'
import json, os, re, shutil, sys, tomllib
version, commit, rust_image = sys.argv[1:]
DOC = "/out/doc/resvg"


def notices(source, dest):
    """Copies the licence files at the top of source to dest."""
    for name in sorted(os.listdir(source)):
        if re.match(r"(un)?licen[cs]e|copying|copyright|notice", name, re.IGNORECASE) and os.path.isfile(f"{source}/{name}"):
            os.makedirs(dest, exist_ok=True)
            shutil.copyfile(f"{source}/{name}", f"{dest}/{name}")


with open("/src/metadata.json", encoding="utf-8") as f:
    packages = {(p["name"], p["version"]): p for p in json.load(f)["packages"]}
with open("/src/resvg/Cargo.lock", "rb") as f:
    checksums = {(p["name"], p["version"]): p.get("checksum") for p in tomllib.load(f)["package"]}
with open("/src/crates.txt", encoding="utf-8") as f:
    crates = sorted({tuple(re.match(r"(\S+) v(\S+)", line).groups()) for line in f})
with open("/src/rustc.txt", encoding="utf-8") as f:
    rustc = dict(line.strip().split(": ", 1) for line in f if ": " in line)
if ("resvg", version) not in crates:
    sys.exit(f"ERROR: cargo builds no resvg {version}")
notices("/src/resvg", DOC)
if not os.path.isdir(DOC):
    sys.exit("ERROR: resvg's source holds no licence file")
components = []
for crate in crates:
    package = packages[crate]
    component = {
        "type": "application" if crate[0] == "resvg" else "library",
        "name": crate[0],
        "version": crate[1],
        "purl": f"pkg:cargo/{crate[0]}@{crate[1]}",
        # Older crates write OR as a slash
        "licenses": [{"expression": re.sub(r"\s*/\s*", " OR ", package["license"])}],
    }
    if checksums[crate]:
        component["hashes"] = [{"alg": "SHA-256", "content": checksums[crate]}]
        notices(os.path.dirname(package["manifest_path"]), f"{DOC}/{crate[0]}-{crate[1]}")
    else:
        component["pedigree"] = {"commits": [{"uid": commit, "url": f"https://github.com/linebender/resvg/commit/{commit}"}]}
    components.append(component)
release, rust_commit = rustc["release"], rustc["commit-hash"]
components.append({
    "type": "library",
    "name": "rust",
    "version": release,
    "description": "Rust's standard library, linked into resvg statically",
    "cpe": f"cpe:2.3:a:rust-lang:rust:{release}:*:*:*:*:*:*:*",
    "licenses": [{"expression": "MIT OR Apache-2.0"}],
    "pedigree": {"commits": [{"uid": rust_commit, "url": f"https://github.com/rust-lang/rust/commit/{rust_commit}"}]},
    "properties": [{"name": "io.github.divbast.image", "value": rust_image}],
})
json.dump({"bomFormat": "CycloneDX", "specVersion": "1.6", "version": 1, "components": components}, sys.stdout, indent=2)
print()
EOF

FROM resvg AS resvg-records
ARG PACKAGE
ARG TAG
ARG TARGETARCH
ARG TOOLCHAIN_IMAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS resvg-carrier
COPY --from=resvg /out/ /
COPY --from=resvg-records /records/ /records/
LABEL org.opencontainers.image.source="https://github.com/divbast/native-tools" \
      org.opencontainers.image.description="resvg, the SVG renderer, built from source on Docker Hardened Images, for an image to copy by digest"
