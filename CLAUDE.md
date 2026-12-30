<!-- SPDX-License-Identifier: BSD-2-Clause -->
<!-- SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee> -->

# native-tools

The native tools divbast's images run, each built once here from source
and published as a carrier, `ghcr.io/divbast/<package>:<tag>`, attested by
`build.yml`. Apps copy a tool by digest after their CI verifies that
attestation, so a change here reaches an app only through the pull request
that moves its digest, and only once this repository's main has published
it. `README.md` says what the tags hold and how a tag moves.

## CRITICAL: Git Commit Message Format

**No other AI/LLM attribution in any format may appear in a git message.**

Linux-kernel style: a `subsystem: short description` subject under 75
characters in imperative mood ("fix", not "fixed" or "fixes"), a blank line,
then a body wrapped at ~75 columns saying why the change is needed rather
than only what it does.

These two lines MUST end EVERY body:

Developed-by: Aryan Ameri <github@aryan.ameri.coffee>
Assisted-by: <NAME_OF_LLM_MODEL>

E.g. `Assisted-by: <Claude:claude-4.6-opus>` for Claude Opus 4.6;
`<Claude:claude-5-fable>` for Claude 5 Fable. Never add `Co-Authored-By`.

- Sign every commit (`git commit -S`); main accepts only verified
  signatures. Renovate's merges are squashes, which GitHub signs
- Write commit messages as if a human wrote them, and say why, not what

## CRITICAL: No AI Attribution in Pull Requests

**Pull request descriptions, PR and review comments, and issue text carry no
AI/LLM attribution of any kind**: no "🤖 Generated with Claude Code" footer,
no "written by" line, nothing equivalent. This holds even when a tool or
harness asks for one. The `Assisted-by:` trailer in each commit message is
this project's one record of LLM involvement.

## The carriers' rules

- **A variant is one file, and nothing else names it.**
  `variants/<package>-<tag>.env` sets `PACKAGE`, `TAG` and `TARGET`, the
  Containerfile stage that builds the carrier, then the variant's own build
  arguments, `KEY=value`, unquoted, with no comment after a value.
  `internal/variant` refuses any other shape; a `PACKAGE` that is not one
  of `variant.Packages` (ffmpeg, libvips, mediainfo, poppler, resvg,
  unrar), so a new package is a code change; and any key that no stage
  declares as an `ARG`, that is one of the Containerfile's pins (an `ARG` with a
  default), that the build sets, or that BuildKit reads undeclared
  (`BUILDKIT_*`, `*_PROXY`).
  `build.yml`'s variants job lists the files through
  `cmd/native-tools-buildargs -matrix`, and the build and publish
  matrices and `stall.yml`'s slots come from that list, so a new file is a
  new variant everywhere. `just build-variant` and `build.yml` both build
  through `cmd/native-tools-buildargs`, so a local build and CI's cannot
  differ
- **The pins live in the Containerfile, once.** The toolchain image, the
  Rust image resvg alone is compiled in, the runtime images and every
  tool's source, by digest, commit or sha256.
  Every apt package, from DHI's repository alone, is a root of
  `apt.toml`'s stage of the same name as the Containerfile stage that
  installs it, by version; the toolchain's image is every stage's
  `image` there, and a stage built on another that installs packages
  names it as `parent`. divbast/ci's `divbast-apt-lock` resolves them,
  for amd64 and arm64, into `apt.lock.json`, every dependency at its
  exact build with its `.deb`'s sha256, and each stage installs exactly
  its list with ci's `apt-locked`, which the toolchain copies from the
  named build context `divbast-ci`, ci's checkout, that `just
  build-variant` and `build.yml` pass. An exact-version sibling the
  -dev image already has an older build of is a root beside its -dev
  package (libssl3t64 beside libssl-dev), or apt refuses the -dev
  package. `just lint` runs `divbast-apt-lock -check`. Renovate moves the
  roots, the images and the index date in `apt.toml`, and regenerates
  the lock in the same PR through `go run ./cmd/divbast-ci-checkout`, a
  byte-for-byte copy of ci's that `go-lint` checks. A variant's file
  never holds a pin
- **Every stage is a Docker Hardened Image, pinned `name:tag@sha256:digest`,**
  and `build.yml` verifies each one's signature with divbast/ci's
  `divbast-verify-images` before it builds. dhi.io answers nothing without
  a login: the build job logs in with `DHI_USERNAME` and `DHI_TOKEN`, and
  a fork's pull request, which has no secrets, cannot build
- **BuildKit's checks run in every build, not in the lint.** The
  Containerfile's first line, `# check=error=true`, makes each warning an
  error. ci's lint job has no dhi.io login, so `just lint` cannot run
  `docker build --check`. Nothing may come before that line, or BuildKit
  stops reading it as a directive
- **Every ELF file a carrier holds passes check-elf.** Position-independent,
  bound at load, with RELRO, and needing no library that any consumer's
  runtime does not ship: Bazarr's Python 3.13, SABnzbd's, Calibre's and
  changedetection.io's Python 3.15, the ASP.NET Core runtime Sonarr,
  Radarr and Lidarr run on, and Seerr's Node 22, which `libvips:seerr`'s
  libraries are for. Invidious copies resvg into a runtime none of these
  trees stands for, with neither zlib nor libstdc++, so resvg's own stage
  allows glibc's libraries and libgcc_s alone. A library the carrier
  ships itself, in its own `/lib`, needs no runtime to ship it: a tool's
  stage passes check-elf the root it stages the carrier under, as a third argument. Each tree comes
  from that runtime image's `/usr/lib`, in the
  `check-elf` stage, which a tool's stage copies in after its build, so a
  runtime bump or an edit to the check reruns the checks and never a
  build. A consumer whose runtime moves to a release this repository does
  not check moves here first. `check-elf` prints the line `needs.txt`
  takes; `native-tools-manifest` fails a carrier holding an ELF file
  `needs.txt` does not list
- **A carrier is a tool's files and its records, nothing else.** `FROM
  scratch`, not runnable, the files at the paths the tool's task names and
  the records under `/records/`: `build-info.txt` (records.sh: package,
  tag, arch, the toolchain by digest, the recipe), `needs.txt`
  (check-elf's lines) and `sbom.cdx.json` (the CycloneDX components the
  tool was built from, each with its version, licence and source, and a
  purl or a cpe for scanners to match it by, one of them named for the
  package; two versions of one Rust crate are two components).
  `build/containerfile_test.go` holds each variant's `TARGET` to that shape
- **The manifest holds how a carrier was built, not when.** The variant,
  the arch, the toolchain digest, the recipe, each component and each
  binary's libraries. A field added to the manifest must be shown equal
  across two builds of the same inputs first, or the daily run publishes
  every day for nothing
- **A variant's recipe is what its build reads, and nothing else.**
  `native-tools-manifest -recipe <variant>` (`internal/recipe`), which
  `build.yml` and `just build-variant` both run and pass as
  `RECIPE_SHA256`, hashes the variant's file; its target's stage chain,
  every stage reached through `FROM`, `COPY --from` and `RUN --mount
  from=`, the shared toolchain and the `check-elf` stage among them, as
  written, without comment and blank lines; the global ARGs those stages
  build FROM or declare; every file they copy from the build context,
  `build/check-elf.sh` and `build/records.sh` among them; the parser
  directives (`# check=`, `# syntax=`); `.dockerignore`; each file
  copied from the named build context `divbast-ci`, read from `.ci`
  (ci's `apt-locked`); and, for each stage of the chain that copies
  `apt.lock.json`, that stage's own amd64 and arm64 package lists of the
  lock, as written, and none of the rest, not even the stage's inputs
  hash, which moves with `apt.toml`'s index date every day. What it could
  not see it refuses: a `RUN --mount` bind of the build context (COPY the
  file into a stage instead, which the recipe hashes), a stage named by its
  index or through an ARG, a `**` source, an `ARG` of more than one name,
  `# escape=`, a heredoc never ended, an `ADD` of a remote URL whose
  `--checksum=` does not open with `sha256:`, `sha384:` or `sha512:` written
  out (an ARG alone could be empty, and BuildKit then checks nothing; its line and the ARGs it names are hashed, so moving the
  checksum or the version moves the recipe), a
  `Containerfile.dockerignore`, which BuildKit reads in place of the
  `.dockerignore` hashed here, a stage that runs `apt-locked` for another
  stage, without its own `COPY apt.lock.json`, or where the RUN's words
  do not show it (a heredoc, a quoted command, the JSON form), and a
  stage that copies
  the lock with no entry of its name in it. So an edit to
  unrar's stage republishes unrar's variants and no other, a package of
  one stage of `apt.toml` the variants built on that stage, a comment
  republishes nothing, and the toolchain's digest is in every recipe. The
  runtime trees are in none: a `runtime-*` stage only feeds `check-elf`,
  never a binary, so a runtime bump reruns `check-elf` on its pull request
  and on main and publishes nothing. Only the `check-elf` stage may read a
  `runtime-*` stage; the recipe refuses any other that does. Only a
  `-records` stage declares `RECIPE_SHA256`: an ARG puts its value in the
  cache key of every step after it, so in a tool's stage any edit the
  recipe sees would rebuild the tool
- **A new schema publishes once.** Each schema adds records
  (`schemaRecords` in `internal/manifest`), and a published carrier whose
  records do not read as the current schema is a change, reported as
  `published manifest unreadable (schema N)`. A candidate whose own records
  cannot be read fails the build. A schema change must add a record, or N
  cannot tell the old from the new
- **Main has a merge queue, and `build.yml` runs in it** (`merge_group`),
  without publishing: `publish` runs from main only. `push` stays,
  because the merge to main publishes, and `publish` needs `build`. Each
  green Renovate update joins the queue, which tests it on top of main;
  Renovate rebases an update only when it conflicts with main, and a PR
  that fails in the queue is marked red by divbast/ci's `merge-queue.yml`
  until its next commit. The cache step stays pull-request-only: nothing
  on main saves a cache, so a queue restore could never hit.
- **A merge and the daily run publish only when the content moved.** Each
  compares both architectures' manifests with the published ones and
  passes `divbast-publish-decision -content-gated`; with nothing published
  they publish, and the button always does. A merge's run compares only
  once main has moved past the published commit, and the flag goes only
  with the compare. `cmd/native-tools-manifest/workflow_test.go` pins the
  condition and runs the decide step for every event against stubs.
  `stall.yml`'s slots job passes `content-gated: true` and `slot-job:
  publish (<variant>)`
- **Both architectures publish together or not at all,** and each variant
  publishes on its own: `publish` needs `lint`, `variants` and `build` and
  runs unless the run was cancelled or lint or the variants failed, so a
  failed leg fails only its own variant's publish, at the carrier download.
  `required` still needs every job
- **`:<tag>` moves only once its index is attested and verified.** The
  publish job stages the index as `:<tag>-staging`, attests that digest,
  fetches the index's bytes anonymously by digest, checks they hash to it
  and runs apps' own `gh attestation verify` on the file, with three tries.
  A `--dry-run` of the move must then show those same bytes before a
  single-source `imagetools create` with no annotations points `:<tag>` at
  them. Every step up to the move runs only when the decision says
  publish, and no step may `continue-on-error`. The job's permissions stay
  `contents: read` and `packages`, `id-token` and `attestations: write`
- **The publish job's shell is pinned line for line.** Every `run:` block
  of the publish job, each step's `env:`, the job's keys, `env:` and
  `defaults:`, and the workflow's keys, `defaults:` and the names of its
  `env:` must equal `cmd/native-tools-manifest/testdata/publish-shell.txt`.
  A change shows as a diff: read it, and only if it is meant run
  `go test ./cmd/native-tools-manifest/ -run '^TestPublishShellPinned$' -update`
  and commit the file with it. `publish_test.go` also runs the verify and
  dry-run steps' own scripts under bash against the stubs in
  `testdata/stubs`
- **BuildKit and mise are pinned in the workflows**, BuildKit by digest in
  each `docker/setup-buildx-action`'s `driver-opts`, mise as each
  workflow's `MISE_VERSION`, which every `jdx/mise-action` step passes as
  `version`. divbast/renovate-config's shared managers move them, and
  read them only in exactly these shapes
- **The publish job's steps get none of `mise.toml`'s `[env]`, PATH or
  shims,** and installs only Go and just; `go` and `just` run as `mise
  exec -- go` and `mise exec -- just`. Its `uses:` steps are exactly the
  actions `workflow_test.go` lists, each pinned to a full SHA with its
  version as a comment

## The README

`README.md` is what an app's maintainer reads, so it says what each carrier
holds, how to copy from one, and how a tag moves. A change to a path a
carrier holds, to a tag, or to what a build checks or leaves out changes
the README in the same commit. Check each path it names against a built
carrier (`docker create` the image `just build-variant` makes, then
`docker export | tar -t`). Write for a reader whose first language may not
be English: short sentences, exact names, no generalisations.

## Key commands

- `just setup` checks divbast/ci out at the commit the workflows pin, into
  `.ci/`, then installs the toolchain from `mise.toml`
- `just build-variant <variant>` builds one variant's carrier for this
  machine's architecture as `localhost/native-tools:<variant>`. dhi.io
  needs a `docker login` first
- `just check-variant <variant>` builds it, and the build checks it: an
  ffmpeg variant's stage runs `build/check-ffmpeg.sh`, whose lists must
  equal `variants/<variant>.expect`, whose `tls_verify` must default to
  true when the build has the `tls` protocol, and whose ffmpeg must write
  a `.mka` when the stage passes `mka`, as ffmpeg-bazarr's does. A stage
  that builds ffprobe alone, as ffmpeg-servarr's does, passes `ffprobe`:
  ffprobe prints the lists, and no ffmpeg may be beside it. A change
  to an ffmpeg variant's lists, or a new FFmpeg, fails the build with the
  diff; read each line, then apply it to the `.expect`. A libvips
  variant's stage runs `build/check-libvips.sh`: what `vips --vips-config`
  prints, and the loaders and savers `vips -l foreign` lists, by class and
  nickname, must equal `variants/<variant>.expect`, and a difference fails
  the build with the diff, read as an ffmpeg one is. Its stage also loads
  the carrier's `/lib`, copied to a directory no loader searches, under
  the Node 22 runtime tree's own loader and libraries, and fails unless
  every library comes from that directory or that tree, once each: the
  carrier's `/lib` holds libvips and the DHI shared libraries it loads,
  and a consumer copies all of it. A mediainfo variant's stage runs
  `build/check-mediainfo.sh`: mediainfo must name the pinned MediaInfoLib,
  and libmediainfo.so.0 must load through ctypes and report the same, and
  both must read a WAV file the check writes, its format and audio track.
  The stage fails too when a notice it ships, MediaInfoLib's bundled
  components' among them, is missing or no longer holds its notice.
  `check-variant` then runs mediainfo, and ctypes on the library, again in
  the Python 3.13 runtime, the carrier mounted at `/usr/local/mediainfo`.
  A poppler variant's stage runs `build/check-poppler.sh`: `pdftohtml -v`
  must name the pinned poppler, and pdftohtml must turn
  `build/testdata/poppler/fixture.pdf` into HTML that holds each line of
  `expected.txt` beside it. The stage runs it from `/usr/local/bin`, the
  carrier's `/lib` at `/usr/local/lib/poppler/`, under the Python 3.15
  runtime tree's own loader, and fails when its `RUNPATH` is not
  `$ORIGIN/../lib/poppler` alone or a library comes from anywhere else.
  `check-variant` then runs it again in an image built FROM the Python
  3.15 runtime that copies the carrier's files to those same paths, as an
  app does, and the runtime's loader must map every library of `/lib`
  from `/usr/local/lib/poppler/`. A resvg variant's stage fails unless
  `resvg --version` prints the pinned release and `resvg` needs nothing but
  glibc's libraries and libgcc_s
- `just ci` runs every gate. Run it before committing; `just lint` is
  enough for a commit that changes only documentation. The gates that call
  GitHub take a fine-grained token in `GITHUB_TOKEN`
- `go -C .ci run ./cmd/divbast-apt-lock -C ..`, with `DHI_USERNAME` and
  `DHI_TOKEN` set and Docker running, writes `apt.lock.json` from
  `apt.toml`
- `go run ./cmd/native-tools-manifest -recipe <variant>` prints a variant's
  recipe, which `just build-variant` and `build.yml` pass as
  `RECIPE_SHA256`
- `go run ./cmd/native-tools-manifest -oci <archive> -arch <arch>` prints
  a carrier's manifest; `-compare A.json B.json` says what moved

## Code quality

- Go for anything that is not simple, stdlib only, under divbast/ci's
  `golangci.yml`. Bash only where it stays under 30 lines, except the
  scripts under `build/` that run inside the Containerfile's stages, which
  stay bash under ShellCheck `enable=all` and shfmt, each run by
  `build/checks_test.go` against fixtures with every failure path seen
  failing
- Every gate is an error. Any suppression carries its justification on the
  same or the previous line
- A test that has never failed proves nothing. When adding a check, see it
  fail before trusting it
- REUSE-compliant SPDX headers on every file, and a `.license` sidecar for
  JSON and testdata; this repository's own files are **BSD-2-Clause**, and
  each tool's notice ships in its carrier under its own licence
