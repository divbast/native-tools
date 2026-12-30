<!-- SPDX-License-Identifier: BSD-2-Clause -->
<!-- SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee> -->

# native-tools

The native tools divbast's images run: unrar, FFmpeg, MediaInfo, libvips,
poppler's pdftohtml and resvg, each built once here from source on Docker
Hardened Images, and attested. Each variant is published as a carrier,
`ghcr.io/divbast/<package>:<tag>`, an image built `FROM scratch` that
holds the tool's files and the records of how they were built under
`/records/`. An app copies a tool from a carrier
by digest, once its CI has verified the carrier's attestation.

A carrier is not a runnable image. Its tools link glibc and a few other
libraries dynamically, so they run on the app's own base, a Docker Hardened
Image that ships those libraries, never on scratch. `libvips:seerr` holds
libraries, headers and pkg-config files, which an app's build compiles
against, and no program.

## Tags

| Package and tag | What it holds | Copied by |
|---|---|---|
| `ghcr.io/divbast/unrar:latest` | RARLAB's `unrar`, at `/unrar`, and its licence under `/doc/unrar/` | Bazarr; SABnzbd and Calibre are planned |
| `ghcr.io/divbast/ffmpeg:bazarr` | `ffmpeg` and `ffprobe`, side by side in `/bin`, and FFmpeg's licence under `/doc/ffmpeg/` | Bazarr |
| `ghcr.io/divbast/ffmpeg:lidarr` | `ffmpeg` and `ffprobe`, side by side in `/bin`, with LAME, Ogg, Opus and Vorbis linked in; FFmpeg's licence under `/doc/ffmpeg/`, and the notice of each of those libraries under `/doc/mp3lame/`, `/doc/ogg/`, `/doc/opus/` and `/doc/vorbis/` | Lidarr is planned |
| `ghcr.io/divbast/ffmpeg:servarr` | `ffprobe` alone, in `/bin`, with dav1d linked in and two patches to FFmpeg applied; FFmpeg's licence and the patches under `/doc/ffmpeg/` (`/doc/ffmpeg/patches/`), and dav1d's licence under `/doc/dav1d/` | Sonarr and Radarr are planned |
| `ghcr.io/divbast/mediainfo:latest` | the `mediainfo` program in `/bin`, `libmediainfo.so.0` in `/lib`, and the licences of MediaInfo, MediaInfoLib, ZenLib and the code MediaInfoLib bundles under `/doc/mediainfo/` | Bazarr |
| `ghcr.io/divbast/libvips:seerr` | `libvips.so.42` and `libvips-cpp.so.42` in `/lib`, with the links `libvips.so` and `libvips-cpp.so`, and the shared image libraries libvips loads, DHI's libtiff, libpng, libjpeg-turbo, expat, Lerc, libwebp, libwebpmux, libwebpdemux, libsharpyuv, jbig, libdeflate and liblzma, each with its soname link, also in `/lib`; the other image libraries Seerr's image optimiser reaches linked into `libvips.so.42`; the headers of libvips and GLib under `/include/`; `vips.pc`, `vips-cpp.pc` and `glib-2.0.pc` in `/lib/pkgconfig/`; and the licence files of libvips and of each library linked in under `/doc/libvips/` | Seerr is planned |
| `ghcr.io/divbast/poppler:changedetection` | poppler's `pdftohtml` alone, at `/pdftohtml`, with poppler linked in; in `/lib`, the shared libraries it needs that not every runtime checked ships, DHI's FreeType, Fontconfig, libpng, Brotli's `libbrotlidec` and `libbrotlicommon`, bzip2's `libbz2` and expat, each with its soname link; and poppler's licence files, `COPYING`, `COPYING3` and `README-XPDF`, and each of those packages' `copyright` file, under `/doc/poppler/` | changedetection.io is planned |
| `ghcr.io/divbast/resvg:latest` | `resvg`, which draws an SVG as a PNG, at `/resvg`; resvg's licence files, `LICENSE-APACHE` and `LICENSE-MIT`, under `/doc/resvg/`, and those of each Rust crate linked in under `/doc/resvg/<crate>-<version>/` | Invidious is planned |
| `:<tag>-amd64`, `:<tag>-arm64` | what each publish pushes first, to make the index above from | no one: not for use |
| `:<tag>-staging` | the index each publish attests and verifies before it moves `:<tag>` to it | no one: not for use |

Each tag is the index of one variant, for amd64 and arm64, and each
variant is one file, `variants/<package>-<tag>.env`.

Each index's `org.opencontainers.image.revision` annotation is the commit
it was built from. It can be older than main: a merge that changes
nothing in a carrier publishes nothing, as
[When a tag moves](#when-a-tag-moves) says.

## Using a carrier

An app's Containerfile copies the files it needs, naming the carrier by
tag and digest so that Renovate can move the digest:

```dockerfile
COPY --from=ghcr.io/divbast/unrar:latest@sha256:<digest> --chmod=0755 /unrar /usr/local/bin/unrar
COPY --from=ghcr.io/divbast/ffmpeg:bazarr@sha256:<digest> --chmod=0755 /bin/ffmpeg /bin/ffprobe /usr/local/bin/
COPY --from=ghcr.io/divbast/mediainfo:latest@sha256:<digest> --chmod=0755 /bin/mediainfo /usr/local/bin/mediainfo
COPY --from=ghcr.io/divbast/mediainfo:latest@sha256:<digest> /lib/ /usr/local/mediainfo/lib/
COPY --from=ghcr.io/divbast/unrar:latest@sha256:<digest> /doc/unrar /usr/local/share/doc/unrar
COPY --from=ghcr.io/divbast/ffmpeg:bazarr@sha256:<digest> /doc/ffmpeg /usr/local/share/doc/ffmpeg
COPY --from=ghcr.io/divbast/mediainfo:latest@sha256:<digest> /doc/mediainfo /usr/local/share/doc/mediainfo
```

The `mediainfo` program links MediaInfoLib statically and needs nothing
beside it. `/usr/local/mediainfo/lib/libmediainfo.so.0` is for Python's
`ctypes`, as Bazarr's `knowit` loads it. Each carrier's licence notices
sit under `/doc/<tool>`, and an app copies them with the binaries.
`ffmpeg:lidarr` also holds the notices of the codec libraries it links in,
each under `/doc/<library>/`, and `ffmpeg:servarr` dav1d's, under
`/doc/dav1d/`. An app copies those too:

```dockerfile
COPY --from=ghcr.io/divbast/ffmpeg:lidarr@sha256:<digest> /doc/ /usr/local/share/doc/
```

`ffmpeg:servarr` holds `ffprobe` and no `ffmpeg`. Sonarr and Radarr run
it from their own directory:

```dockerfile
COPY --from=ghcr.io/divbast/ffmpeg:servarr@sha256:<digest> --chmod=0755 /bin/ffprobe /app/bin/ffprobe
COPY --from=ghcr.io/divbast/ffmpeg:servarr@sha256:<digest> /doc/ /usr/local/share/doc/
```

`libvips:seerr` is for an app's build stage, which compiles sharp against
it, and for its runtime, which loads the two libraries. Its `.pc` files
find the headers and libraries from where they sit, so the carrier can be
copied to any directory:

```dockerfile
COPY --from=ghcr.io/divbast/libvips:seerr@sha256:<digest> / /opt/libvips/
```

Then `PKG_CONFIG_PATH=/opt/libvips/lib/pkgconfig pkg-config --libs
vips-cpp` prints `-L/opt/libvips/lib/pkgconfig/../../lib -lvips-cpp
-lvips`, and nothing more. `libvips.so.42` holds GLib, GObject and GIO,
and gives their functions to `libvips-cpp.so.42` and to sharp: so no
`.pc` file requires a GLib package, and there is one GLib in the process.
sharp's build also asks pkg-config for `glib-2.0`, for GLib's headers:
the carrier's `glib-2.0.pc` gives the headers under `/include/` and no
library.
`/lib` holds libvips and the shared image libraries it loads, so an app
copies the whole of `/lib`, every `*.so*` file and link in it, never the
two libvips files alone. `libvips.so.42` needs every one of them and
finds each in its own directory, through `RUNPATH $ORIGIN`, so `/lib` can
sit in any directory, `/usr/local/lib/libvips/` for example, without
`LD_LIBRARY_PATH`: libtiff's and libwebp's own needs are met by the
copies `libvips.so.42` already loaded. `libvips-cpp.so.42` finds
`libvips.so.42` the same way. The runtime needs `/lib/` and
`/doc/libvips/`, not `/include/` or `/lib/pkgconfig/`.

`poppler:changedetection` holds `pdftohtml` and, in `/lib`, the shared
libraries it needs that the runtime may not ship. An app copies the
program to `/usr/local/bin/pdftohtml` and the whole of `/lib`, every
`*.so*` file and link in it, to `/usr/local/lib/poppler/`:

```dockerfile
COPY --from=ghcr.io/divbast/poppler:changedetection@sha256:<digest> --chmod=0755 /pdftohtml /usr/local/bin/pdftohtml
COPY --from=ghcr.io/divbast/poppler:changedetection@sha256:<digest> /lib/ /usr/local/lib/poppler/
COPY --from=ghcr.io/divbast/poppler:changedetection@sha256:<digest> /doc/poppler /usr/local/share/doc/poppler
```

`pdftohtml`'s `RUNPATH` is `$ORIGIN/../lib/poppler` and nothing else, so
it finds the libraries at `/usr/local/lib/poppler/` without
`LD_LIBRARY_PATH`, and only there: the two paths must keep that relation.
It needs each library of `/lib` itself, so each is mapped from
`/usr/local/lib/poppler/`, also `libbz2` and `libexpat`, which the Python
3.15 runtime ships too, and FreeType's and Fontconfig's own needs are met
by those copies. Nothing in the runtime's own directories changes.

`resvg:latest` holds the `resvg` program and its licences:

```dockerfile
COPY --from=ghcr.io/divbast/resvg:latest@sha256:<digest> --chmod=0755 /resvg /usr/local/bin/resvg
COPY --from=ghcr.io/divbast/resvg:latest@sha256:<digest> /doc/resvg /usr/local/share/doc/resvg
```

Invidious draws its captcha with this command, which reads the SVG on
stdin and writes a PNG to stdout:

```sh
resvg --skip-system-fonts --use-font-file <font> --serif-family "<family>" --resources-dir /tmp -w 400 -h 400 - -c
```

The carrier holds no font. `<font>` is the path of a font file in the app's
image, and `<family>` is the family name inside that file, such as `Open
Sans`. resvg uses that family where the SVG names a font it does not have.
When the font file is missing, or it holds another family, resvg writes the
PNG without the text and exits with 0. It prints only a warning, on stderr.
So the app's own tests must check that the text is drawn.

The digest is the tag's index, which covers both architectures. Before the
image builds, the app's CI runs `divbast-verify-images`
([divbast/ci](https://github.com/divbast/ci), from v5.5.0), which checks
that `build.yml` on this repository's main branch attested that digest. So
neither a pull request's build nor another repository's image reaches an
app.

To verify a carrier yourself, with a gh that has `attestation verify`:

```sh
mkdir -p /tmp/empty-docker-config
DOCKER_CONFIG=/tmp/empty-docker-config \
gh attestation verify oci://ghcr.io/divbast/<package>@sha256:<digest> --repo divbast/native-tools --signer-workflow divbast/native-tools/.github/workflows/build.yml@refs/heads/main --source-ref refs/heads/main
```

`DOCKER_CONFIG` points gh at an empty directory: it would otherwise send
whatever registry login Docker holds, and GHCR refuses a stale one even for
a public image.

## What goes into a carrier

Besides the tool's files, every carrier holds three records under
`/records/`:

- `build-info.txt`: one `key=value` line each for the package, the tag,
  the architecture, the toolchain image by digest, and the variant's
  recipe, which [When a tag moves](#when-a-tag-moves) explains;
- `needs.txt`: one line per ELF file the carrier holds, its path in the
  carrier and then each library it needs at run time. For `ffmpeg:bazarr`
  on arm64: `/bin/ffmpeg libm.so.6 libz.so.1 libssl.so.3 libcrypto.so.3
  libc.so.6 ld-linux-aarch64.so.1` on one line, and one more for
  `/bin/ffprobe`;
- `sbom.cdx.json`: a CycloneDX document whose `components` are what the
  tool was built from, each with its version, its licence and its source (a
  SHA-256 under `hashes`, or a commit under `pedigree.commits`), and a
  `purl` or a `cpe`, which a scanner matches it by. One component is named
  for the package. `ffmpeg:bazarr` holds one component; `ffmpeg:lidarr`
  five, `ffmpeg` and the DHI package of each codec library it links in,
  `libmp3lame-dev`, `libogg-dev`, `libopus-dev` and `libvorbis-dev`, each
  by its `pkg:deb/dhi` purl and the SHA-256 of its `.deb`, which differ
  by architecture; `ffmpeg:servarr` two, `ffmpeg` and `dav1d`, each by
  its CPE and the commit it was built from; `unrar:latest` one; and
  `mediainfo:latest` one for each
  of mediainfo, MediaInfoLib and ZenLib and one for each project's code
  that MediaInfoLib bundles. `libvips:seerr` holds one component for
libvips and one for libnsgif, the GIF decoder libvips' source holds,
each by the commit of libvips it was built from; one for each library
built from source, libexif, cgif, libimagequant, libheif, highway,
util-linux (its libmount and libblkid), libselinux and dav1d, each by its purl, or
dav1d by its CPE, and its commit; and one for each DHI package that an
archive linked in comes from, that a shared library in `/lib` comes
from, or that GLib's headers under `/include/` come from, by its
`pkg:deb/dhi` purl and the SHA-256 of its `.deb`. The
build reads what is linked in from the linker's map of `libvips.so.42`,
so a library that is pinned but takes no part in the link is not
listed. `poppler:changedetection` holds one component for poppler, by
its CPE and its purl, and the commit it was built from, and one for each
DHI package that a shared library in `/lib` comes from, by its
`pkg:deb/dhi` purl and the SHA-256 of its `.deb`. `resvg:latest` holds
one component for resvg and one for each Rust crate linked into it, by its
`pkg:cargo` purl and the SHA-256 in resvg's `Cargo.lock`, or, for resvg and
the crates of its own repository, the commit; two versions of one crate are
two components. One more is for Rust, whose standard library is linked in,
by its CPE and its commit: its property `io.github.divbast.image` names the
Rust image, by digest, that compiled resvg. In `ffmpeg:servarr`,
the `ffmpeg` component
  also names each patch applied to FFmpeg, under `pedigree.patches`, by
  its URL at the pinned commit, and gives each patch's SHA-256 as a
  property.

Every ELF file in a carrier is position-independent, bound at load, has a
read-only relocation table, and needs no library that the runtime of an
image using it does not ship. The runtimes checked are Bazarr's Python
3.13, the Python 3.15 of SABnzbd, Calibre and changedetection.io, the
ASP.NET Core runtime of Sonarr, Radarr and Lidarr, and the Node 22
runtime of Seerr. A
library the carrier holds itself, as `libvips-cpp.so.42` needs
`libvips.so.42`, needs no runtime to ship it. For `libvips:seerr` on
arm64, `needs.txt` has a line for each ELF file in `/lib`, among them:

```text
/lib/libtiff.so.6.1.0 libwebp.so.7 libzstd.so.1 liblzma.so.5 libLerc.so.4 libjbig.so.0 libjpeg.so.62 libdeflate.so.0 libz.so.1 libm.so.6 libc.so.6 ld-linux-aarch64.so.1
/lib/libvips.so.42 libtiff.so.6 libpng16.so.16 libjpeg.so.62 libexpat.so.1 libLerc.so.4 libwebp.so.7 libwebpmux.so.3 libwebpdemux.so.2 libsharpyuv.so.0 libjbig.so.0 libdeflate.so.0 liblzma.so.5 libz.so.1 libstdc++.so.6 libm.so.6 libgcc_s.so.1 libc.so.6 ld-linux-aarch64.so.1
```

libzstd, which libtiff needs, comes from the runtime: every runtime
checked ships it.

The licence notices the tool's licence requires sit under `/doc/<package>/`.
In `libvips:seerr`, `/doc/libvips/<name>/` holds each library's: for
libvips and each library built from source, every licence file its
source holds, at its path there, dav1d's `doc/PATENTS` among them; for
each DHI package, its `copyright` file.
The SBOM names each licence by its SPDX identifier where there is one, and
otherwise by the name the notice itself gives.

### Merging a carrier's components into an app's SBOM

An app declares the SBOM of what no scanner sees in its image, and
divbast/ci's scan reads it through the image label
`io.github.divbast.scan.sboms`. The tools an app copies from a carrier are
such components. The app's sbom stage copies each carrier's
`/records/sbom.cdx.json` in, by the same digest as the files:

```dockerfile
COPY --from=ghcr.io/divbast/unrar:latest@sha256:<digest> /records/sbom.cdx.json /tmp/sbom/unrar.cdx.json
```

and appends the `components` of each file to the `components` of its own
document. The components keep the versions, licences and sources the
carrier gave them, so the app's SBOM never restates them.

## When a tag moves

Main has a merge queue: its run builds every variant on top of main with
the pull requests queued ahead of it, and publishes nothing. Renovate's
green updates join the queue, and a pull request that fails there is
marked red until its next commit. The merge to main then runs `build`
again, to publish.

A merge and the daily rebuild publish a variant only when what went into
its carrier moved, as its records show, for either architecture. The
recipe in `build-info.txt` is the sha256 of what the variant's build
reads: its own file, the Containerfile stages its build goes through (the
shared toolchain among them), the build arguments those stages read, the
files they copy in, divbast/ci's `apt-locked`, which the toolchain copies
in, and, for each of those stages that installs Debian packages, that
stage's own package lists in `apt.lock.json`. The lock's daily index
date moves no recipe. So a change moves only the variants
whose build reads it: a change to unrar's stage moves unrar's variants
and no other, a package of `ffmpeg-bazarr`'s stage moves `ffmpeg:bazarr`
alone, a package of the toolchain's moves every variant, and a comment
moves none.

The four runtime images (`RUNTIME_PYTHON313`, `RUNTIME_PYTHON315`,
`RUNTIME_ASPNETCORE`, `RUNTIME_NODE22`) are in no recipe. They only give `check-elf` the
libraries each consumer ships, and nothing is built on them. So a runtime
bump runs the checks again on its pull request and on main, and publishes
nothing. A manual run of `build` publishes every variant at once.

A variant that is to publish goes through these steps, in this order:

1. Both architectures are pushed, each to its own tag.
2. The index is made from them as `:<tag>-staging`, a tag no app reads, with
   three tries.
3. `build.yml` attests the index's digest.
4. The index's bytes are fetched anonymously by digest, checked against
   that digest, and verified with `gh attestation verify` as an app's CI
   verifies them, with three tries.
5. A dry run of the move must show the same bytes.
6. `:<tag>` moves to that digest.

Both architectures publish together or not at all, and each variant
publishes on its own, so a failed variant leaves the others' tags where
they were.

## What each build checks

Each variant's build fails, in every pull request's build as in main's,
unless its checks pass. The `check-elf` check above runs for every ELF
file, and these run for each tool:

- **unrar** must print RARLAB's banner, and its version in the SBOM is the
  program's own, read from the source's `version.hpp`.
- **FFmpeg**: the lists of demuxers, decoders, encoders, muxers, protocols,
  filters and bitstream filters that `ffmpeg` prints must equal
  `variants/<package>-<tag>.expect`, which holds each list as `ffmpeg`
  prints it. For `ffmpeg:servarr`, which builds `ffprobe` alone, `ffprobe`
  prints the lists, its encoders, muxers and filters are empty, and the
  build fails if an `ffmpeg` is beside it. On a difference, the build
  prints the diff. Each program built must name the pinned release. When a
  build has the `tls`
  protocol, as `ffmpeg:bazarr` has, `ffprobe`'s `tls_verify` must default
  to true, so that a TLS connection checks the peer's certificate. For
  `ffmpeg:bazarr`, `ffmpeg` must also write a file named `.mka`, which
  needs the `matroska_audio` muxer, as `ffsubsync` names its audio copy.
  `configure` also fails the build on any warning, such as a name in a list
  that this FFmpeg no longer builds. For `ffmpeg:lidarr`, the build also
  fails when a codec library's static archive is missing, or when a
  library's notice gives a licence the build has no SPDX identifier for.
  For `ffmpeg:servarr`, the build also fails when dav1d's tag no longer
  names the pinned commit, when its `meson.build` names another release,
  when dav1d's build installs a shared library, when its library calls
  no stack protector or `FORTIFY_SOURCE` check, and when its `COPYING` no
  longer gives the BSD-2-Clause terms. meson and ninja, which build
  dav1d, are fetched by commit in the same way, and each must report the
  release of its tag. Neither is in the carrier. The build also fails
  when Openur's tag no longer names the pinned commit, when Openur has no
  patch for the pinned FFmpeg's release, and when a patch does not apply
  whole.
- **libvips**: what `vips --vips-config` prints, and the loaders and
  savers `vips -l foreign` lists, by class and nickname, must equal
  `variants/libvips-seerr.expect`; on a difference, the build prints the
  diff. `vips --version` and libvips' `meson.build` must name the pinned
  release. The build fails when a library libvips links has no static
  archive, unless it is glibc's, the C++ runtime's, zlib, or one of those
  it links shared; when the link takes a static archive of one of those;
  when the shared libraries `libvips.so.42` needs, followed through their
  own needs, are not exactly those `/lib` ships and the runtime does not;
  when the carrier's `/lib`, copied to `/usr/local/lib/libvips/` and run
  under the Node 22 runtime's own loader and libraries with no
  `LD_LIBRARY_PATH`, cannot load, after start-up, a module built as
  sharp's is, from the carrier's `vips-cpp.pc`, and have it turn a TIFF,
  a PNG and a JPEG into WebP and a WebP into PNG through
  `libvips-cpp.so.42`, or maps a library from anywhere else, leaves a
  library of `/lib` unmapped, or maps one library twice; when a file in
  `/lib` uses thread-local storage in the initial-exec model, by the
  `STATIC_TLS` flag or by its dynamic relocations, which fails a library
  loaded late; when
  `libvips-cpp.so.42` defines a GLib, GObject or GIO symbol, holds their
  code, or calls one of their functions that `libvips.so.42` does not
  export; when `libvips.so.42` exports a symbol of any other library
  linked in; when `libvips-cpp.so.42`'s link takes a member of a static
  archive that `libvips.so.42` links too, and that member defines a
  symbol that is not hidden: the build prints the member, the symbol and
  the files that reference it, as the linker's cross reference table
  lists them; when `libvips-cpp.so.42` has no `RUNPATH` of `$ORIGIN`; and
  when `pkg-config`, reading the carrier's `.pc` files alone, gives for
  `vips-cpp` more than the carrier's flags, or any library for
  `glib-2.0`, or when `vips/vips8` does not compile with the headers
  pkg-config gives for `vips-cpp vips glib-2.0`, as sharp's build asks.
  Every member of a static archive that `libvips.so.42`'s link takes, as
  the linker's map lists them, must be position-independent code: on
  amd64 and arm64 alike, the build fails on a relocation that a shared
  object cannot take, the local-exec model of thread-local storage among
  them, which arm64's linker accepts. The libraries built from
  source for it are checked as dav1d's are: each tag must name its
  commit, each `.pc` file must report the tag's release, each must be a
  static archive of position-independent code that calls the stack
  protector's and a `FORTIFY_SOURCE` check, and libheif must decode AV1
  with dav1d alone, have no encoder but its own for masks, and load no
  plugin. The build also fails when a licence file the SBOM's licence is
  read from no longer gives that licence.
- **MediaInfo**: `mediainfo --Version` must name the pinned MediaInfoLib
  and `libmediainfo.so.0` must load through Python's `ctypes` and report
  the same version. Both must read a WAV file the check writes, and find
  its format and its audio track. The build also fails when a licence
  notice it ships is missing.

- **poppler**: `pdftohtml -v` must name the pinned release, and
  `pdftohtml -stdout - -s out.pdf -i`, as changedetection.io runs it, must
  turn a fixture PDF on stdin into HTML that holds the fixture's text,
  `build/testdata/poppler/expected.txt`. pdftohtml runs for this from
  `/usr/local/bin`, with the carrier's `/lib` at `/usr/local/lib/poppler/`,
  through the Python 3.15 runtime's own loader, with that runtime's
  libraries and nothing else, and the build fails when it maps a library
  from anywhere else, or does not map, from `/usr/local/lib/poppler/`, a
  library of `/lib` that the runtime does not ship. The build also fails
  when `pdftohtml`'s `RUNPATH` is not `$ORIGIN/../lib/poppler` alone, or
  it has an `RPATH`; when poppler's tag no longer names the pinned commit; when
  CMake does not read one of the options the build sets, which a poppler
  that renamed it would cause; when `pdftohtml` calls no stack protector
  or `FORTIFY_SOURCE` check, or needs a poppler library; when the shared
  libraries `pdftohtml` needs, followed through their own needs, are not
  exactly those `/lib` ships and the runtime does not; and when
  `README-XPDF`, `COPYING` or `COPYING3` no longer gives the licence the
  SBOM records.
- **resvg**: `resvg --version` must print the pinned release, and `resvg`
  must need no library but glibc's and `libgcc_s.so.1`. That is fewer than
  `check-elf` allows, so an image without zlib and the C++ runtime can run
  it. The build also fails when resvg's tag no longer names the pinned
  commit, when a crate is not the one resvg's `Cargo.lock` names, and when
  resvg's source holds no licence file.

`just check-variant <package>-<tag>` builds a variant and so runs these. For
MediaInfo it then runs `mediainfo` and loads the library through `ctypes`
again, in the Python 3.13 runtime with the carrier mounted at
`/usr/local/mediainfo`, where Bazarr's `knowit` looks for them. For
poppler it then runs `pdftohtml -v` and converts the fixture again, in an
image built `FROM` the Python 3.15 runtime that copies `/pdftohtml` to
`/usr/local/bin/pdftohtml` and `/lib` to `/usr/local/lib/poppler/`, as an
app does, with no `LD_LIBRARY_PATH`. There,
the runtime's loader must map every library of `/lib` from
`/usr/local/lib/poppler/`, through the `RUNPATH`.

## What a build leaves out

Each build includes what its app uses and leaves out the rest:

- **unrar** is RARLAB's source as released, with no patch, built with
  hardened compiler and linker flags.
- **ffmpeg:bazarr** builds every FFmpeg demuxer except those that need a
  library it does not link (AviSynth, DASH and IMF manifests, DVD-Video,
  game music and tracker modules, VapourSynth) and RTP, RTSP, SAP and SDP,
  which describe network sessions, not files. Its protocols are file,
  pipe, http, https, tls, tcp and crypto. The only encoders are PCM 16-bit
  little-endian and the SRT, SubRip, ASS and WebVTT text formats; it has
  no devices and no scaler. Of the libraries outside glibc it links only
  OpenSSL and zlib, from the runtime. On amd64 it is built without
  FFmpeg's x86 assembly, because DHI's repository has no `nasm`.
- **ffmpeg:lidarr** builds only the formats Lidarr's plugins meet in music
  downloads and their cover art. Its decoders are MPEG audio layers 1 to
  3, AAC, Opus, Vorbis, WMA 1, 2, Pro and Lossless, AC-3, E-AC-3, DTS,
  FLAC, ALAC, WavPack, Monkey's Audio, TrueHD, MLP, every native PCM, and
  JPEG, PNG, BMP, GIF, WebP (with VP8) and TIFF. Its encoders are LAME's
  MP3, libopus, libvorbis, AAC, FLAC, ALAC and MJPEG. Its muxers are MP3,
  ADTS, M4A, MP4, Ogg, Opus, FLAC and image2, and its protocols file and
  pipe alone: it is built without network. It has no devices. LAME, Ogg,
  Opus and Vorbis, from DHI's packages, link in statically; of the
  libraries outside glibc it needs only zlib, from the runtime. It is
  built without `--enable-gpl`, so its licence is LGPL-2.1-or-later. On
  amd64 it is built without FFmpeg's x86 assembly, as `ffmpeg:bazarr` is.
- **ffmpeg:servarr** is `ffprobe` alone, for Sonarr and Radarr, which run
  it on each file they import to read its media information. It has no
  `ffmpeg`, no encoders, no muxers, no filters, no scaler and no network,
  and its one protocol is file. Its demuxers, parsers and bitstream
  filters are those of `ffmpeg:bazarr`. Its decoders are every video
  decoder FFmpeg has of its own, none of the hardware ones; dav1d's AV1
  decoder, which FFmpeg picks first; the audio decoders of
  `ffmpeg:bazarr`; and every subtitle decoder FFmpeg has of its own. dav1d
  is built from VideoLAN's source with meson and ninja and links in
  statically. Of the libraries outside glibc it needs only zlib, from the
  runtime. It is built with `--enable-gpl`, so its licence is
  GPL-2.0-or-later. Its FFmpeg source has two patches from Openur's
  [ffprobe-static-build](https://github.com/Openur/ffprobe-static-build),
  which builds the ffprobe Sonarr and Radarr ship from NuGet, so that
  this one reads files as that one does: an H.264 or HEVC stream whose
  container gives no codec tag takes `x264` or `x265` when the encoder's
  SEI names it, and a DTS stream flagged ES reports the `DTS-ES` profile.
  Both are fetched from a pinned commit, and ship under
  `/doc/ffmpeg/patches/`. No other variant is patched. On
  amd64, FFmpeg and dav1d are built without their x86 assembly, as
  `ffmpeg:bazarr` is.
- **libvips:seerr** builds the loaders Seerr's image optimiser reads:
  JPEG, PNG, GIF (libvips' own decoder), WebP, TIFF and HEIF, for AVIF;
  and the savers it writes: WebP, JPEG, PNG, GIF (cgif) and TIFF. It has
  libexif for EXIF orientation, lcms2 for colour profiles, and
  libimagequant for PNG palettes. libheif decodes AV1 with dav1d and has
  no AV1 or HEVC encoder, so HEIF loads, and `heifsave`, which libvips
  always builds with libheif, fails on every image. Saving AVIF or HEIF
  fails because no encoder is built: AV1 is decode-only. libvips' own formats,
  which need no library (its `.v` format, CSV, matrix and raw), are always
  built; PPM, QOI, Analyze and Radiance are off. Every other optional library
  is off, SVG, PDF, JPEG XL, JPEG 2000, OpenEXR, OpenSlide, ImageMagick
  and text rendering among them. JPEG is DHI's libjpeg-turbo, not
  mozjpeg. DHI's static archives of libtiff, libpng, libjpeg-turbo,
  expat and Lerc are not position-independent code on amd64, so those
  link shared, from DHI's runtime packages, and ship in `/lib`, with what
  libtiff needs beside them: libwebp, with libsharpyuv, libwebpmux and
  libwebpdemux, which libvips then links shared too, so that no library
  is in the process twice, and jbig, libdeflate and liblzma. Every other
  library links into `libvips.so.42` statically: DHI's static archives
  of GLib, lcms2, PCRE2, libffi and sysprof, and libexif, cgif,
  libimagequant, libheif, dav1d, highway, util-linux's libmount and
  libblkid, and libselinux built from source: highway, libmount and
  libblkid because DHI's packages of them have no static archive, and
  libselinux because DHI's static archive of it is not
  position-independent code. Outside `/lib` it needs only zlib, libzstd
  and the C and C++ runtimes, from the runtime.
- **poppler:changedetection** is `pdftohtml` alone, for the text of a
  PDF. poppler is built as a static library and links into it, with every
  optional part off but Brotli, which reads PDF streams compressed with
  it: no Cairo, GLib, Qt, C++ bindings, NSS, GPGME, libcurl, lcms2, Boost
  or HarfBuzz, and no image library, libjpeg, OpenJPEG, libtiff and libpng
  among them. So `pdftohtml` writes no image: changedetection.io runs it
  with `-i`, which leaves images out. Its fonts come from
  Fontconfig. In a runtime with no `/etc/fonts`, as DHI's Python 3.15 has
  none, pdftohtml still converts text in the standard PDF fonts, in fonts
  embedded in the PDF, and in fonts the PDF names but does not embed: it
  reads the text and the font names from the PDF and needs no font file,
  and it prints no warning. A PDF with an embedded font and one with a
  TrueType font it does not embed gave the same HTML there as a poppler
  of the same release with a full font configuration. FreeType and Fontconfig link shared, from DHI's packages,
  because DHI's static archives of libpng and expat, which they need, are
  not position-independent code on amd64. Outside `/lib` it needs only
  zlib and the C and C++ runtimes, from the runtime.
- **mediainfo:latest** is built without libcurl, so it reads local files
  only and takes no URL, and without libmms and graphviz. It is also
  built without Brotli, so it does not read Exif or XMP metadata that a
  JPEG XL image holds Brotli-compressed. Nothing is loaded at run time,
  and its build fails if either file imports `dlopen`.
- **resvg:latest** is resvg's command line as released, with no patch and
  its default features: text, system fonts, compressed SVG, and JPEG, PNG,
  GIF and WebP images inside an SVG. It is compiled in DHI's Rust image,
  with every crate linked in statically and glibc and `libgcc_s` shared.

## Adding a variant

A variant is one file, `variants/<package>-<tag>.env`, and nothing else
names it. `build.yml` lists the files, and its build and publish matrices
and the stall check's slots come from that list.

- The file sets `PACKAGE`, `TAG` and `TARGET`, each once, and then the
  variant's own build arguments, one `KEY=value` a line. Blank lines and
  lines that start with `#` are skipped. `internal/variant` refuses the
  file otherwise:
  - the file's name is `<PACKAGE>-<TAG>.env`;
  - `PACKAGE` is one of `variant.Packages` in `internal/variant`
    (`ffmpeg`, `libvips`, `mediainfo`, `poppler`, `resvg`, `unrar`), so a new package is a
    change to that list;
  - `TAG` is lower-case letters, digits and hyphens, and does not end in
    `-amd64`, `-arm64` or `-staging`, which the publish job's own tags use;
  - `TARGET` is a stage name that ends in `-carrier`;
  - no `"` anywhere, no space at either end of a key or a value, and no
    ` #` in a value, because the build would take it as part of the value;
  - each other key is upper-case letters, digits and underscores, is set
    once, and is an `ARG` that a stage declares without a default. A pin,
    which is an `ARG` with a default in the Containerfile, is refused;
  - these keys are refused too, because the build sets them or BuildKit
    reads them without a declaration: `RECIPE_SHA256`,
    `SOURCE_DATE_EPOCH`, the `TARGET*` and `BUILD*` platform arguments
    (`TARGETPLATFORM`, `TARGETOS`, `TARGETARCH`, `TARGETVARIANT`,
    `BUILDPLATFORM`, `BUILDOS`, `BUILDARCH`, `BUILDVARIANT`), any
    `BUILDKIT_*` and any `*_PROXY`.
- A new package adds the three stages the Containerfile's header
  describes: the tool, `<tool>-records` and `<tool>-carrier`. The recipe
  hashes everything those stages read, and refuses what it cannot read:
  - a `RUN --mount` bind of the build context: `COPY` the file into a stage
    instead;
  - a `**` in a source;
  - a stage named by its index or through an `ARG`;
  - an `ARG` that names more than one name;
  - `# escape=`;
  - an `ADD` of a remote URL without a `--checksum=` that opens with
    `sha256:`, `sha384:` or `sha512:` written out;
  - a `Containerfile.dockerignore`;
  - a stage that runs `apt-locked` for another stage's packages, or
    without its own `COPY apt.lock.json /tmp/`, or inside a heredoc, a
    quoted command or the JSON form of `RUN`;
  - a stage that copies `apt.lock.json` but has no stage of that name in
    it.
- A stage that installs Debian packages gets a stage of the same name in
  `apt.toml`, its packages as `name=version`, and `parent` set to the
  stage it builds FROM that installs packages, `toolchain` or
  `libvips-deps`. It declares `ARG TARGETARCH`, copies `apt.lock.json` to
  `/tmp/` and runs `apt-locked install <stage>`. Then
  `go -C .ci run ./cmd/divbast-apt-lock -C ..`, with `DHI_USERNAME` and
  `DHI_TOKEN` set, writes the lock again.
- A variant of an existing package needs the file, and for FFmpeg its
  `.expect` with the `.expect.license` sidecar that REUSE needs. An FFmpeg
  variant also has three stages of its own, `ffmpeg-<tag>`,
  `ffmpeg-<tag>-records` and `ffmpeg-<tag>-carrier`, the first `FROM
  ffmpeg-source`, which holds FFmpeg's source. That stage installs the
  libraries the variant links, runs `build/build-ffmpeg.sh` with the
  `configure` switches they need, and checks the build against its own
  `.expect`. So a change to one variant's libraries moves that variant's
  recipe and no other. A variant of `ffprobe` alone, as
  `ffmpeg-servarr` is, sets no encoder, muxer or filter list; its stage
  runs `build-ffmpeg` with `PROGRAMS=ffprobe` and `check-ffmpeg` with
  `ffprobe` as its third argument.

## Working here

`just setup` fetches divbast/ci at the commit the workflows pin and
installs the tools in `mise.toml`. `just build-variant <package>-<tag>`
builds one variant's carrier for this machine, as
`localhost/native-tools:<package>-<tag>`, and needs a `docker login
dhi.io` first. `just ci` runs every gate.
