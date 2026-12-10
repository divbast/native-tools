// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package recipe_test

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/divbast/native-tools/internal/recipe"
)

// containerfile is shaped as the repository's is once its tools land:
// the runtime trees, read only by check-elf; the shared toolchain, which
// installs its packages with ci's apt-locked from the named build context
// divbast-ci and apt.lock.json; unrar, built from a tarball; and ffmpeg,
// whose source comes from a stage of its own through RUN --mount, which
// installs its own locked packages, and whose SBOM step is a heredoc;
// and ffmpeg-lidarr, built FROM ffmpeg, which installs locked packages of
// its own on top of ffmpeg's.
const containerfile = `# check=error=true
# The header comment.
ARG TOOLCHAIN_IMAGE=dhi.io/python:3.13.18-debian13-dev@sha256:aaaa
ARG RUNTIME_PYTHON313=dhi.io/python:3.13.18-debian13@sha256:bbbb
ARG RUNTIME_ASPNETCORE=dhi.io/aspnetcore:10.0.15-debian13@sha256:cccc
ARG UNRAR_VERSION=7.3.2
ARG UNRAR_SHA256=f61a
ARG FFMPEG_COMMIT=0123456789abcdef0123456789abcdef01234567

FROM ${RUNTIME_PYTHON313} AS runtime-python313
FROM ${RUNTIME_ASPNETCORE} AS runtime-aspnetcore

FROM ${TOOLCHAIN_IMAGE} AS toolchain
ARG TARGETARCH
COPY --from=divbast-ci share/apt-lock/apt-locked /usr/local/bin/
COPY apt.lock.json /tmp/
RUN apt-locked install toolchain \
    && rm -rf /var/lib/apt/lists/*
RUN apt-get install -y gcc=1

# The check.
FROM scratch AS check-elf
COPY --from=runtime-python313 /usr/lib /runtimes/python3.13/usr/lib
COPY --from=runtime-aspnetcore /usr/lib /runtimes/aspnetcore/usr/lib
COPY --chmod=0755 build/check-elf.sh /usr/local/bin/check-elf

# unrar's stage.
FROM toolchain AS unrar
ARG UNRAR_VERSION
ARG UNRAR_SHA256
ARG UNRAR_FLAGS
ADD --checksum=sha256:${UNRAR_SHA256} https://www.rarlab.com/rar/unrarsrc-${UNRAR_VERSION}.tar.gz /tmp/unrar.tar.gz
RUN make -C /tmp/unrar \
    # a comment inside a continuation
    unrar ${UNRAR_FLAGS}
COPY --from=check-elf / /
RUN check-elf /out/unrar /unrar >>/records/needs.txt

FROM unrar AS unrar-records
ARG PACKAGE
ARG RECIPE_SHA256
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS unrar-carrier
COPY --from=unrar /out/ /
COPY --from=unrar-records /records/ /records/

FROM toolchain AS ffmpeg-src
ARG FFMPEG_COMMIT
RUN git fetch origin ${FFMPEG_COMMIT}
RUN echo "<<WORD is quoted, so no heredoc" >/tmp/word

FROM toolchain AS ffmpeg
ARG TARGETARCH
COPY apt.lock.json /tmp/
RUN apt-locked install ffmpeg; \
    rm -rf /var/lib/apt/lists/*
RUN --mount=type=bind,from=ffmpeg-src,source=/src,target=/src make -C /src
COPY --from=check-elf / /
RUN python3 - >/records/sbom.cdx.json <<'PY'
# a heredoc line, which is no comment
print("{}")
PY

FROM ffmpeg AS ffmpeg-records
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS ffmpeg-carrier
COPY --from=ffmpeg /out/ /
COPY --from=ffmpeg-records /records/ /records/

FROM ffmpeg AS ffmpeg-lidarr
ARG TARGETARCH
COPY apt.lock.json /tmp/
RUN apt-locked install ffmpeg-lidarr
RUN make -C /src lame

FROM ffmpeg-lidarr AS ffmpeg-lidarr-records
COPY --chmod=0755 build/records.sh /tmp/records.sh
RUN /tmp/records.sh

FROM scratch AS ffmpeg-lidarr-carrier
COPY --from=ffmpeg-lidarr /out/ /
COPY --from=ffmpeg-lidarr-records /records/ /records/
`

// variants are the fixture's variant files, by name, each with its
// target: two of unrar's, one stage built two ways, and two of ffmpeg's,
// the second built on the first.
var variants = map[string][2]string{
	"unrar-default": {"unrar-carrier", "PACKAGE=unrar\nTAG=default\nTARGET=unrar-carrier\n"},
	"unrar-calibre": {"unrar-carrier", "PACKAGE=unrar\nTAG=calibre\nTARGET=unrar-carrier\nUNRAR_FLAGS=-j1\n"},
	"ffmpeg-bazarr": {"ffmpeg-carrier", "PACKAGE=ffmpeg\nTAG=bazarr\nTARGET=ffmpeg-carrier\n"},
	"ffmpeg-lidarr": {"ffmpeg-lidarr-carrier", "PACKAGE=ffmpeg\nTAG=lidarr\nTARGET=ffmpeg-lidarr-carrier\n"},
}

// fixture is the build context: the Containerfile, the scripts it copies
// and the variants' files, each changed as edits say.
type fixture struct {
	containerfile string
	files         map[string]string
}

// locked is the package each stage of the fixture's lock locks: the
// toolchain's, ffmpeg's, ffmpeg-lidarr's, and mediainfo's, which no stage
// of the fixture installs.
var locked = map[string]string{
	"ffmpeg":        "zlib1g-dev=1",
	"ffmpeg-lidarr": "libmp3lame-dev=1",
	"mediainfo":     "autoconf=1",
	"toolchain":     "gcc=1",
}

// lock is an apt.lock.json in the generator's layout, each stage locking
// the package locked gives it, or the one edits gives in its place, and
// recording inputs as its inputs hash, which the generator writes from
// apt.toml.
func lock(edits map[string]string, inputs string) string {
	pkgs := maps.Clone(locked)
	maps.Copy(pkgs, edits)
	entries := make([]string, 0, len(pkgs))
	for _, name := range slices.Sorted(maps.Keys(pkgs)) {
		entries = append(entries, `    "`+name+`": {
      "amd64": [
        {"package": "`+pkgs[name]+`", "sha256": "`+strings.Repeat("a", 64)+`"}
      ],
      "arm64": [
        {"package": "`+pkgs[name]+`", "sha256": "`+strings.Repeat("b", 64)+`"}
      ],
      "inputs": "sha256:`+inputs+`"
    }`)
	}
	return "{\n  \"generator\": \"divbast-apt-lock\",\n  \"stages\": {\n" + strings.Join(entries, ",\n") + "\n  }\n}\n"
}

// inputs is the inputs hash every stage of the base fixture's lock records.
var inputs = strings.Repeat("c", 64)

func base() fixture {
	f := fixture{containerfile: containerfile, files: map[string]string{
		".dockerignore":                 ".ci/\ndist/\n",
		"build/check-elf.sh":            "#!/usr/bin/env bash\necho check\n",
		"build/records.sh":              "#!/usr/bin/env bash\necho records\n",
		".ci/share/apt-lock/apt-locked": "#!/bin/sh\necho locked\n",
		"apt.lock.json":                 lock(nil, inputs),
	}}
	for name, v := range variants {
		f.files["variants/"+name+".env"] = v[1]
	}
	return f
}

// recipes writes f into a temporary build context and returns each
// variant's recipe.
func recipes(t *testing.T, f fixture) map[string]string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "Containerfile"), f.containerfile)
	for name, body := range f.files {
		write(t, filepath.Join(dir, name), body)
	}
	out := map[string]string{}
	for name, v := range variants {
		got, err := recipe.Of(dir, []byte(f.containerfile), v[0], []byte(f.files["variants/"+name+".env"]))
		if err != nil {
			t.Fatalf("Of(%s): %v", name, err)
		}
		if len(got) != 64 || strings.Trim(got, "0123456789abcdef") != "" {
			t.Fatalf("Of(%s) = %q, not a sha256 in hex", name, got)
		}
		out[name] = got
	}
	return out
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestOfIsOnePerVariant(t *testing.T) {
	t.Parallel()
	first, again := recipes(t, base()), recipes(t, base())
	if !maps.Equal(first, again) {
		t.Errorf("two reads of the same inputs give %v and %v", first, again)
	}
	seen := map[string]bool{}
	for _, r := range first {
		seen[r] = true
	}
	if len(seen) != len(variants) {
		t.Errorf("the variants' recipes are %v, not one each", first)
	}
}

// TestOfMovesExactlyTheVariantsThatReadAnEdit changes one input at a time
// and checks that exactly the variants whose build reads it get a new
// recipe: a stage moves the variants whose stage chain reaches it,
// through FROM, COPY --from and RUN --mount from; a global ARG the
// variants whose chain declares or builds FROM it; a file COPY'd from the
// context the variants whose chain copies it. The runtime trees feed only
// check-elf, never a binary, so their digests move none; comments and
// blank lines move none either.
func TestOfMovesExactlyTheVariantsThatReadAnEdit(t *testing.T) {
	t.Parallel()
	unrars := []string{"unrar-calibre", "unrar-default"}
	ffmpegs := []string{"ffmpeg-bazarr", "ffmpeg-lidarr"}
	every := []string{"ffmpeg-bazarr", "ffmpeg-lidarr", "unrar-calibre", "unrar-default"}
	in := func(old, replacement string) func(*testing.T, *fixture) {
		return func(t *testing.T, f *fixture) {
			t.Helper()
			if n := strings.Count(f.containerfile, old); n != 1 {
				t.Fatalf("the Containerfile holds %q %d times, not once", old, n)
			}
			f.containerfile = strings.Replace(f.containerfile, old, replacement, 1)
		}
	}
	file := func(name, body string) func(*testing.T, *fixture) {
		return func(_ *testing.T, f *fixture) { f.files[name] = body }
	}
	tests := []struct {
		name string
		edit func(*testing.T, *fixture)
		want []string
	}{
		{"the toolchain's digest", in("@sha256:aaaa", "@sha256:aaab"), every},
		{"the toolchain's packages", in("gcc=1", "gcc=2"), every},
		{"the Python 3.13 runtime's digest", in("@sha256:bbbb", "@sha256:bbbc"), nil},
		{"the ASP.NET Core runtime's digest", in("@sha256:cccc", "@sha256:cccd"), nil},
		{"check-elf's script", file("build/check-elf.sh", "#!/usr/bin/env bash\necho checked\n"), every},
		{"where check-elf goes", in("/usr/local/bin/check-elf", "/usr/bin/check-elf"), every},
		{"records.sh", file("build/records.sh", "#!/usr/bin/env bash\necho written\n"), every},
		{"unrar's pin", in("UNRAR_VERSION=7.3.2", "UNRAR_VERSION=7.3.3"), unrars},
		{"unrar's checksum", in("ARG UNRAR_SHA256=f61a", "ARG UNRAR_SHA256=f61b"), unrars},
		{"the checksum of an ADD's tarball", in("--checksum=sha256:${UNRAR_SHA256}", "--checksum=sha512:${UNRAR_SHA256}"), unrars},
		{"unrar's build", in("make -C /tmp/unrar", "make -j4 -C /tmp/unrar"), unrars},
		{"a continued line of unrar's build", in("    unrar ${UNRAR_FLAGS}", "    unrar ${UNRAR_FLAGS} V=1"), unrars},
		{"unrar's records stage", in("FROM unrar AS unrar-records\nARG PACKAGE", "FROM unrar AS unrar-records\nARG TAG\nARG PACKAGE"), unrars},
		{"unrar's carrier", in("COPY --from=unrar /out/ /", "COPY --from=unrar /out/bin/ /bin/"), unrars},
		{"one unrar variant's file", file("variants/unrar-calibre.env", "PACKAGE=unrar\nTAG=calibre\nTARGET=unrar-carrier\nUNRAR_FLAGS=-j2\n"), []string{"unrar-calibre"}},
		{"ffmpeg's pin", in("FFMPEG_COMMIT=0123456789abcdef0123456789abcdef01234567", "FFMPEG_COMMIT=1123456789abcdef0123456789abcdef01234567"), ffmpegs},
		{"the source stage it mounts", in("RUN git fetch origin", "RUN git fetch --depth 1 origin"), ffmpegs},
		{"a heredoc line that reads as a comment", in("# a heredoc line, which is no comment", "# another heredoc line"), ffmpegs},
		{"the header comment", in("# The header comment.", "# Another header comment."), nil},
		// What decides how the whole file is read, and what is copied
		{"the check directive", in("# check=error=true\n", "# check=skip=all\n"), every},
		{"a syntax directive", in("# check=error=true\n", "# syntax=docker/dockerfile:1\n# check=error=true\n"), every},
		{".dockerignore", file(".dockerignore", ".ci/\n"), every},
		{"a line after a quoted <<WORD", in("FROM toolchain AS ffmpeg\n", "FROM toolchain AS ffmpeg\nENV X=1\n"), ffmpegs},
		{"a stage's comment", in("# unrar's stage.", "# The stage that builds unrar."), nil},
		{"a comment inside a continuation", in("# a comment inside a continuation", "# another comment"), nil},
		{"a blank line", in("FROM scratch AS unrar-carrier\n", "\nFROM scratch AS unrar-carrier\n\n"), nil},
		// ci's apt-locked, from the named build context divbast-ci, is read
		// from .ci; each stage that copies apt.lock.json reads its own
		// stage's object of it alone, so a lock entry moves the variants
		// whose chain installs it, and no other.
		{"apt-locked, from divbast-ci", file(".ci/share/apt-lock/apt-locked", "#!/bin/sh\necho changed\n"), every},
		{"the toolchain's locked packages", file("apt.lock.json", lock(map[string]string{"toolchain": "gcc=2"}, inputs)), every},
		// A middle stage's entry moves the variants built on it, and not
		// the stages beside it; the top stage's moves its own variant alone.
		{"ffmpeg's locked packages", file("apt.lock.json", lock(map[string]string{"ffmpeg": "zlib1g-dev=2"}, inputs)), ffmpegs},
		{"ffmpeg-lidarr's locked packages", file("apt.lock.json", lock(map[string]string{"ffmpeg-lidarr": "libmp3lame-dev=2"}, inputs)), []string{"ffmpeg-lidarr"}},
		{"a locked stage no chain installs", file("apt.lock.json", lock(map[string]string{"mediainfo": "autoconf=2"}, inputs)), nil},
		// apt-locked reads its architecture's package lines with sed, so
		// those are hashed as written, their layout included, and the
		// inputs hash, which moves with apt.toml's index date every day,
		// is not: apt-locked never reads it.
		{"the layout of the lock's package lines", file("apt.lock.json", strings.ReplaceAll(lock(nil, inputs), "  ", " ")), every},
		{"the lock's inputs alone", file("apt.lock.json", lock(nil, strings.Repeat("d", 64))), nil},
	}
	before := recipes(t, base())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := base()
			f.files = maps.Clone(f.files)
			tt.edit(t, &f)
			after := recipes(t, f)
			var moved []string
			for name := range variants {
				if before[name] != after[name] {
					moved = append(moved, name)
				}
			}
			slices.Sort(moved)
			if !slices.Equal(moved, tt.want) {
				t.Errorf("an edit to %s moved the recipes of %q, want %q", tt.name, moved, tt.want)
			}
		})
	}
}

func TestOfRefuses(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		containerfile string
		target        string
		want          string
	}{
		{"no-such-target", containerfile, "mediainfo-carrier", "mediainfo-carrier"},
		{"a-source-missing", strings.Replace(containerfile, "build/records.sh /tmp/records.sh\nRUN /tmp/records.sh\n\nFROM scratch AS unrar-carrier", "build/absent.sh /tmp/records.sh\nRUN /tmp/records.sh\n\nFROM scratch AS unrar-carrier", 1), "unrar-carrier", "build/absent.sh"},
		{"a-source-outside", strings.Replace(containerfile, "COPY --chmod=0755 build/check-elf.sh", "COPY --chmod=0755 ../check-elf.sh", 1), "unrar-carrier", "../check-elf.sh"},
		{"a-json-copy", strings.Replace(containerfile, "COPY --from=unrar /out/ /", `COPY ["out/", "/"]`, 1), "unrar-carrier", "JSON"},
		// A runtime tree feeds only check-elf, so the recipe leaves it out,
		// and a tool built on one would escape it.
		// Each way a build could read what the recipe would not hash, which
		// is refused rather than passed over.
		{"a-context-bind-mount", strings.Replace(containerfile, "COPY --from=check-elf / /\nRUN check-elf /out/unrar", "RUN --mount=type=bind,source=patches,target=/p patch </p/a.patch\nCOPY --from=check-elf / /\nRUN check-elf /out/unrar", 1), "unrar-carrier", "COPY"},
		{"a-bare-bind-mount", strings.Replace(containerfile, "COPY --from=check-elf / /\nRUN check-elf /out/unrar", "RUN --mount=target=/src make -C /src\nCOPY --from=check-elf / /\nRUN check-elf /out/unrar", 1), "unrar-carrier", "COPY"},
		{"a-stage-by-number", strings.Replace(containerfile, "COPY --from=unrar /out/ /", "COPY --from=0 /out/ /", 1), "unrar-carrier", "--from=0"},
		{"a-stage-by-arg", strings.Replace(containerfile, "COPY --from=unrar /out/ /", "COPY --from=${SRC} /out/ /", 1), "unrar-carrier", "${SRC}"},
		{"a-mount-by-arg", strings.Replace(containerfile, "from=ffmpeg-src,", "from=${SRC},", 1), "ffmpeg-carrier", "${SRC}"},
		{"a-heredoc-left-open", containerfile + "RUN cat <<EOF\nnever ended\n", "ffmpeg-carrier", "EOF"},
		{"a-double-star", strings.Replace(containerfile, "COPY --chmod=0755 build/check-elf.sh", "COPY --chmod=0755 build/**/check-elf.sh", 1), "unrar-carrier", "reads ** "},
		{"a-global-arg-of-two-names", strings.Replace(containerfile, "ARG UNRAR_VERSION=7.3.2\n", "ARG UNRAR_VERSION=7.3.2 UNRAR_MAJOR=7\n", 1), "unrar-carrier", "one name"},
		{"a-stage-arg-of-two-names", strings.Replace(containerfile, "ARG UNRAR_SHA256\nARG UNRAR_FLAGS\n", "ARG UNRAR_SHA256 UNRAR_FLAGS\n", 1), "unrar-carrier", "one name"},
		{"an-escape-directive", "# escape=`\n" + containerfile, "unrar-carrier", "escape"},
		// A remote file is an input only a checksum holds still.
		{"a-remote-add-without-a-checksum", strings.Replace(containerfile, "ADD --checksum=sha256:${UNRAR_SHA256} https", "ADD https", 1), "unrar-carrier", "--checksum"},
		// BuildKit skips verification when the checksum comes out empty, so
		// the value must open with its algorithm, written out.
		{"a-remote-add-with-an-empty-checksum", strings.Replace(containerfile, "ADD --checksum=sha256:${UNRAR_SHA256} https", "ADD --checksum= https", 1), "unrar-carrier", "--checksum"},
		{"a-remote-add-with-a-bare-arg-checksum", strings.Replace(containerfile, "ADD --checksum=sha256:${UNRAR_SHA256} https", "ADD --checksum=${UNRAR_SHA256} https", 1), "unrar-carrier", "--checksum"},
		{"a-remote-add-with-an-algorithm-alone", strings.Replace(containerfile, "ADD --checksum=sha256:${UNRAR_SHA256} https", "ADD --checksum=sha256: https", 1), "unrar-carrier", "--checksum"},
		{"a-remote-add-with-an-unknown-algorithm", strings.Replace(containerfile, "ADD --checksum=sha256:${UNRAR_SHA256} https", "ADD --checksum=md5:${UNRAR_SHA256} https", 1), "unrar-carrier", "--checksum"},
		{"a-lower-case-remote-add-without-a-checksum", strings.Replace(containerfile, "ADD --checksum=sha256:${UNRAR_SHA256} https", "add https", 1), "unrar-carrier", "--checksum"},
		{"a-remote-add-with-only-another-flag", strings.Replace(containerfile, "ADD --checksum=sha256:${UNRAR_SHA256} https", "ADD --chmod=0644 https", 1), "unrar-carrier", "--checksum"},
		{"a-tool-on-a-runtime", strings.Replace(containerfile, "FROM toolchain AS unrar\n", "FROM runtime-python313 AS unrar\n", 1), "unrar-carrier", "runtime-python313"},
		// A stage reads only its own object of the lock, so one that
		// installs another stage's packages, or installs from a lock it did
		// not copy itself, would read what its recipe misses.
		{"apt-locked-for-another-stage", strings.Replace(containerfile, "RUN apt-locked install ffmpeg", "RUN apt-locked install mediainfo", 1), "ffmpeg-carrier", "mediainfo"},
		{"apt-locked-download-for-another-stage", strings.Replace(containerfile, "RUN apt-locked install ffmpeg", "RUN apt-locked download mediainfo /tmp/debs", 1), "ffmpeg-carrier", "mediainfo"},
		{"apt-locked-naming-no-stage", strings.Replace(containerfile, "RUN apt-locked install ffmpeg;", "RUN apt-locked ffmpeg;", 1), "ffmpeg-carrier", "install|download"},
		// apt-locked where the word scan cannot follow it is refused, not
		// passed over.
		{"apt-locked-in-a-heredoc", strings.Replace(containerfile, "RUN make -C /src lame\n", "RUN bash <<'EOF'\napt-locked install toolchain\nEOF\n", 1), "ffmpeg-lidarr-carrier", "cannot follow"},
		{"apt-locked-in-a-quoted-command", strings.Replace(containerfile, "RUN make -C /src lame\n", "RUN sh -c \"apt-locked install toolchain\"\n", 1), "ffmpeg-lidarr-carrier", "cannot follow"},
		{"apt-locked-in-json-form", strings.Replace(containerfile, "RUN make -C /src lame\n", "RUN [\"apt-locked\", \"install\", \"ffmpeg-lidarr\"]\n", 1), "ffmpeg-lidarr-carrier", "cannot follow"},
		{"apt-locked-without-its-own-lock", strings.Replace(containerfile, "FROM toolchain AS ffmpeg\nARG TARGETARCH\nCOPY apt.lock.json /tmp/\n", "FROM toolchain AS ffmpeg\nARG TARGETARCH\n", 1), "ffmpeg-carrier", "apt.lock.json"},
		{"a-lock-copied-with-no-stage-of-its-own", strings.Replace(containerfile, "FROM toolchain AS ffmpeg-src\n", "FROM toolchain AS ffmpeg-src\nCOPY apt.lock.json /tmp/\n", 1), "ffmpeg-carrier", "ffmpeg-src"},
		{"a-divbast-ci-source-outside", strings.Replace(containerfile, "COPY --from=divbast-ci share/apt-lock/apt-locked", "COPY --from=divbast-ci ../apt-locked", 1), "unrar-carrier", "../apt-locked"},
		{"a-divbast-ci-source-missing", strings.Replace(containerfile, "COPY --from=divbast-ci share/apt-lock/apt-locked", "COPY --from=divbast-ci share/apt-lock/absent", 1), "unrar-carrier", "share/apt-lock/absent"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			f := base()
			for name, body := range f.files {
				write(t, filepath.Join(dir, name), body)
			}
			_, err := recipe.Of(dir, []byte(tt.containerfile), tt.target, []byte("PACKAGE=unrar\n"))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Of() error = %v, want one naming %q", err, tt.want)
			}
		})
	}
}

// TestOfRefusesAContainerfileDockerignore: for -f Containerfile BuildKit
// reads Containerfile.dockerignore in place of .dockerignore, and the
// recipe hashes only the latter, so the former is refused.
func TestOfRefusesAContainerfileDockerignore(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, body := range base().files {
		write(t, filepath.Join(dir, name), body)
	}
	if _, err := recipe.Of(dir, []byte(containerfile), "unrar-carrier", []byte("PACKAGE=unrar\n")); err != nil {
		t.Fatalf("Of() without one: %v", err)
	}
	write(t, filepath.Join(dir, "Containerfile.dockerignore"), "build/\n")
	_, err := recipe.Of(dir, []byte(containerfile), "unrar-carrier", []byte("PACKAGE=unrar\n"))
	if err == nil || !strings.Contains(err.Error(), "Containerfile.dockerignore") {
		t.Errorf("Of() error = %v, want one naming Containerfile.dockerignore", err)
	}
}
