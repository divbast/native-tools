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
