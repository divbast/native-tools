<!-- SPDX-License-Identifier: BSD-2-Clause -->
<!-- SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee> -->

# native-tools

The native tools divbast's images run: unrar, FFmpeg and MediaInfo, each
built once here from source on Docker Hardened Images, and attested. Each
variant is published as a carrier, `ghcr.io/divbast/<package>:<tag>`, an
image built `FROM scratch` that holds the tool's files and the records of
how they were built under `/records/`. An app copies a tool from a carrier
by digest, once its CI has verified the carrier's attestation.

## Tags

| Tag | What it is |
|---|---|
| `:<tag>` | one variant's carrier, for amd64 and arm64 |
| `:<tag>-amd64`, `:<tag>-arm64` | what each publish pushes first, to make the index above from. Not for use |
| `:<tag>-staging` | the index each publish attests and verifies before it moves `:<tag>` to it. Not for use |

Each variant is one file, `variants/<package>-<tag>.env`.

## What goes into a carrier

Every carrier holds three records under `/records/`:

- `build-info.txt`: the package, the tag, the architecture, the toolchain
  image by digest, and the variant's recipe;
- `needs.txt`: one line per ELF file the carrier holds, its path and then
  each library it needs at run time;
- `sbom.cdx.json`: the CycloneDX components the tool was built from, each
  with its version, licence and source.

Every ELF file in a carrier is position-independent, bound at load, has a
read-only relocation table, and needs no library that the runtimes of the
images using it do not ship.

## When a tag moves

A merge and the daily rebuild publish a variant only when what went into
its carrier moved, as its records show, for either architecture. The
recipe in `build-info.txt` is the sha256 of what the variant's build
reads: its own file, the Containerfile stages its build goes through (the
shared toolchain among them), the build arguments those stages read, and
the files they copy in. A change to one tool's stage moves only that
tool's variants, and a comment moves none. The runtime images
(`RUNTIME_PYTHON313`, `RUNTIME_PYTHON315`, `RUNTIME_ASPNETCORE`) are in no
recipe: they only give `check-elf` the libraries each consumer ships, and
nothing is built on them. So a runtime bump runs the checks again on its
pull request and on main, and publishes nothing. A manual
run of `build` publishes every variant at once. A tag moves only once its
new index is attested and that attestation verified as apps verify it.

## Working here

`just setup` fetches divbast/ci at the commit the workflows pin and
installs the tools in `mise.toml`. `just build-variant <package>-<tag>`
builds one variant's carrier for this machine, and needs a `docker login
dhi.io` first. An FFmpeg variant's build fails unless it
lists exactly the components in `variants/<package>-<tag>.expect` and
verifies a TLS peer by default, and a MediaInfo variant's unless its
`mediainfo` and its `libmediainfo.so.0`, loaded through ctypes, report the
pinned MediaInfoLib. `just check-variant <package>-<tag>` runs that build,
and for MediaInfo runs both again in the Python 3.13 runtime. `just ci`
runs every gate.
