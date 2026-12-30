// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package manifest_test

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/divbast/native-tools/internal/manifest"
	"github.com/divbast/native-tools/internal/manifest/manifesttest"
)

// The records in testdata/ffmpeg-bazarr are an arm64 carrier's of the
// ffmpeg:bazarr variant, written by hand in the formats records.sh,
// check-elf and a tool's SBOM step write, before any tool's stage existed:
// build-info.txt is records.sh's, needs.txt check-elf's lines, and
// sbom.cdx.json the CycloneDX document a tool's stage writes. The commit
// and the recipe are made up.
const (
	toolchainDigest = "sha256:b0ca86f74c08861459092190d71bac669e7f7147c19939719c13f4d245b2f0ed"
	recipe          = "5f0c3e9d7a1b2c4d6e8f0a1b3c5d7e9f1a2b4c6d8e0f1a3b5c7d9e1f2a4b6c8d"
	ffmpegCommit    = "9b1e5a7c3d2f4e6a8b0c1d3e5f7a9b2c4d6e8f01"
)

var ffmpegNeeds = []string{"libssl.so.3", "libcrypto.so.3", "libm.so.6", "libc.so.6"}

// records reads testdata/ffmpeg-bazarr's records.
func records(t *testing.T) map[string][]byte {
	t.Helper()
	dir := filepath.Join("testdata", "ffmpeg-bazarr")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".license") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name())) //nolint:gosec // G304: a file of the test's own testdata
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = data
	}
	return files
}

// rootOf writes files into a temporary directory and opens it as a root.
func rootOf(t *testing.T, files map[string][]byte) *os.Root {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	return root
}

// edited returns a copy of files with old replaced by new in the named
// file, which must hold old exactly once.
func edited(t *testing.T, files map[string][]byte, name, old, replacement string) map[string][]byte {
	t.Helper()
	if n := bytes.Count(files[name], []byte(old)); n != 1 {
		t.Fatalf("%s holds %q %d times, not once", name, old, n)
	}
	out := maps.Clone(files)
	out[name] = bytes.Replace(files[name], []byte(old), []byte(replacement), 1)
	return out
}

// without returns a copy of files without the records named.
func without(files map[string][]byte, names ...string) map[string][]byte {
	out := maps.Clone(files)
	for _, n := range names {
		delete(out, n)
	}
	return out
}

// fromRecords is the manifest of testdata/ffmpeg-bazarr's records.
func fromRecords(t *testing.T) manifest.Manifest {
	t.Helper()
	m, err := manifest.FromRecords(rootOf(t, records(t)))
	if err != nil {
		t.Fatal(err)
	}
	// The tests built on this one edit its maps.
	if len(m.Components) == 0 || len(m.Needs) == 0 {
		t.Fatal("FromRecords() of ffmpeg-bazarr's records lists no components or binaries")
	}
	return m
}

func clone(orig *manifest.Manifest) manifest.Manifest {
	m := *orig
	m.Components = maps.Clone(m.Components)
	m.Needs = maps.Clone(m.Needs)
	return m
}

// wantFFmpeg is the manifest of testdata/ffmpeg-bazarr.
func wantFFmpeg() manifest.Manifest {
	return manifest.Manifest{
		Schema: 1, Package: "ffmpeg", Tag: "bazarr", Arch: "arm64",
		Toolchain: toolchainDigest, Recipe: recipe,
		Components: map[string]manifest.Component{
			"ffmpeg": {Version: "9.1", Source: "commit:" + ffmpegCommit, License: "LGPL-2.1-or-later"},
		},
		Needs: map[string][]string{"/bin/ffmpeg": ffmpegNeeds, "/bin/ffprobe": ffmpegNeeds},
	}
}

func TestFromRecords(t *testing.T) {
	t.Parallel()
	got := fromRecords(t)
	if want := wantFFmpeg(); !reflect.DeepEqual(got, want) {
		t.Errorf("FromRecords() = %+v, want %+v", got, want)
	}
	if got.Variant() != "ffmpeg-bazarr" {
		t.Errorf("Variant() = %q, want ffmpeg-bazarr", got.Variant())
	}
}

// TestFromRecordsIdentifiers reads each way a component may name what a
// scanner matches it by: a purl, a cpe, or both, each well formed.
func TestFromRecordsIdentifiers(t *testing.T) {
	t.Parallel()
	ff := records(t)
	const cpe = `"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`
	for name, replacement := range map[string]string{
		"cpe":                cpe,
		"purl-github":        `"purl": "pkg:github/FFmpeg/FFmpeg@n9.1",`,
		"purl-generic":       `"purl": "pkg:generic/aes-gladman",`,
		"purl-version-only":  `"purl": "pkg:generic/base64@R1",`,
		"purl-qualified":     `"purl": "pkg:generic/ffmpeg@9.1?download_url=https%3A%2F%2Fffmpeg.org#libavcodec",`,
		"purl-escaped":       `"purl": "pkg:generic/ff%20mpeg@9.1%2Bdfsg",`,
		"purl-and-cpe":       `"purl": "pkg:github/ffmpeg/ffmpeg@n9.1",` + cpe,
		"purl-type-with-dot": `"purl": "pkg:c.pp+x-y/ffmpeg@9.1",`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if _, err := manifest.FromRecords(rootOf(t, edited(t, ff, "sbom.cdx.json", cpe, replacement))); err != nil {
				t.Errorf("FromRecords() with %s = %v, want it read", replacement, err)
			}
		})
	}
}

// TestFromRecordsSources reads each way a component names its source: a
// tarball's sha256, as unrar's does, a commit, as FFmpeg's does, and both;
// and a licence given by SPDX id, by name, and as two entries.
func TestFromRecordsSources(t *testing.T) {
	t.Parallel()
	ff := records(t)
	const pedigree = `"pedigree": {
        "commits": [
          {
            "uid": "` + ffmpegCommit + `"
          }
        ]
      },`
	const sha = "f61a1160d6e2ebbda2ad353c8e82f62ab4312f97fde23c6c2c982d25e0014f99"
	const hashes = `"hashes": [{"alg": "SHA-256", "content": "` + sha + `"}],`
	const licence = `"licenses": [
        {
          "expression": "LGPL-2.1-or-later"
        }
      ],`
	tests := []struct {
		name          string
		files         map[string][]byte
		source, licen string
	}{
		{name: "tarball", files: edited(t, ff, "sbom.cdx.json", pedigree, hashes), source: "sha256:" + sha, licen: "LGPL-2.1-or-later"},
		{name: "both", files: edited(t, ff, "sbom.cdx.json", pedigree, pedigree+hashes), source: "commit:" + ffmpegCommit + ",sha256:" + sha, licen: "LGPL-2.1-or-later"},
		{name: "spdx-id", files: edited(t, ff, "sbom.cdx.json", licence, `"licenses": [{"license": {"id": "BSD-2-Clause"}}],`), source: "commit:" + ffmpegCommit, licen: "BSD-2-Clause"},
		{name: "by-name", files: edited(t, ff, "sbom.cdx.json", licence, `"licenses": [{"license": {"name": "UnRAR"}}],`), source: "commit:" + ffmpegCommit, licen: "UnRAR"},
		{name: "two", files: edited(t, ff, "sbom.cdx.json", licence, `"licenses": [{"license": {"id": "GPL-2.0-or-later"}}, {"expression": "LGPL-2.1-or-later"}],`), source: "commit:" + ffmpegCommit, licen: "GPL-2.0-or-later AND LGPL-2.1-or-later"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			m, err := manifest.FromRecords(rootOf(t, tt.files))
			if err != nil {
				t.Fatal(err)
			}
			if c := m.Components["ffmpeg"]; c.Source != tt.source || c.License != tt.licen {
				t.Errorf("Components[ffmpeg] = %+v, want source %q and licence %q", c, tt.source, tt.licen)
			}
		})
	}
}

// TestFromRecordsTwoVersions reads two versions of one library, as a Rust
// program can link: the first by its name, the second by name@version. The
// same version twice is refused.
func TestFromRecordsTwoVersions(t *testing.T) {
	t.Parallel()
	ff := records(t)
	with := func(second string) map[string][]byte {
		const crate = `{"name": "roxmltree", "version": "%s", "purl": "pkg:cargo/roxmltree@%[1]s", "licenses": [{"expression": "MIT"}], "pedigree": {"commits": [{"uid": "` + ffmpegCommit + `"}]}},`
		return edited(t, ff, "sbom.cdx.json", `"components": [`, `"components": [`+fmt.Sprintf(crate, "0.20.0")+fmt.Sprintf(crate, second))
	}
	m, err := manifest.FromRecords(rootOf(t, with("0.21.1")))
	if err != nil {
		t.Fatal(err)
	}
	if first, second := m.Components["roxmltree"].Version, m.Components["roxmltree@0.21.1"].Version; first != "0.20.0" || second != "0.21.1" {
		t.Errorf("Components hold roxmltree %q and roxmltree@0.21.1 %q, want 0.20.0 and 0.21.1", first, second)
	}
	if _, err := manifest.FromRecords(rootOf(t, with("0.20.0"))); err == nil || !strings.Contains(err.Error(), "second component") {
		t.Errorf("FromRecords() with one version twice = %v, want a second component refused", err)
	}
}

func TestFromRecordsRefuses(t *testing.T) {
	t.Parallel()
	ff := records(t)
	// Every record there, and one this commit cannot read
	const full = manifest.SchemaVersion
	sbom := func(old, replacement string) map[string][]byte {
		return edited(t, ff, "sbom.cdx.json", old, replacement)
	}
	info := func(old, replacement string) map[string][]byte {
		return edited(t, ff, "build-info.txt", old, replacement)
	}

	tests := []struct {
		name  string
		files map[string][]byte
		// want is a substring the error must hold.
		want string
		// wantIs is an error the error must wrap, if any.
		wantIs error
		// schema is the UnreadableError's Schema: the newest schema whose
		// records are all there.
		schema int
	}{
		{name: "no-build-info", files: without(ff, "build-info.txt"), want: "build-info.txt", wantIs: fs.ErrNotExist},
		{name: "no-needs", files: without(ff, "needs.txt"), want: "needs.txt", wantIs: fs.ErrNotExist},
		{name: "no-sbom", files: without(ff, "sbom.cdx.json"), want: "sbom.cdx.json", wantIs: fs.ErrNotExist},
		{name: "no-package", files: info("package=ffmpeg\n", ""), want: "package", schema: full},
		{name: "package-garbled", files: info("package=ffmpeg", "package=ff mpeg"), want: "package", schema: full},
		{name: "tag-garbled", files: info("tag=bazarr", "tag=Bazarr"), want: "tag", schema: full},
		{name: "arch-unknown", files: info("arch=arm64", "arch=riscv64"), want: "riscv64", schema: full},
		{name: "toolchain-undigested", files: info("@"+toolchainDigest, ""), want: "toolchain", schema: full},
		{name: "recipe-with-file-name", files: info(recipe, recipe+"  -"), want: "recipe", schema: full},
		{name: "unknown-key", files: info("tag=bazarr\n", "tag=bazarr\nmood=good\n"), want: "mood", schema: full},
		{name: "key-twice", files: info("tag=bazarr\n", "tag=bazarr\ntag=lidarr\n"), want: "tag", schema: full},
		{name: "not-key-value", files: info("tag=bazarr\n", "tag=bazarr\nlost\n"), want: "lost", schema: full},
		{name: "needs-empty", files: edited(t, ff, "needs.txt", string(ff["needs.txt"]), "\n"), want: "needs.txt", schema: full},
		{name: "needs-relative", files: edited(t, ff, "needs.txt", "/bin/ffprobe", "bin/ffprobe"), want: "bin/ffprobe", schema: full},
		{name: "needs-records", files: edited(t, ff, "needs.txt", "/bin/ffprobe", "/records/ffprobe"), want: "/records/ffprobe", schema: full},
		{name: "needs-twice", files: edited(t, ff, "needs.txt", "/bin/ffprobe", "/bin/ffmpeg"), want: "/bin/ffmpeg", schema: full},
		{name: "sbom-garbled", files: sbom(`"components": [`, `"components": {`), want: "sbom.cdx.json", schema: full},
		{name: "sbom-then-more", files: edited(t, ff, "sbom.cdx.json", string(ff["sbom.cdx.json"]), string(ff["sbom.cdx.json"])+`{"bomFormat": "CycloneDX", "components": []}`+"\n"), want: "sbom.cdx.json", schema: full},
		{name: "sbom-not-cyclonedx", files: sbom(`"bomFormat": "CycloneDX"`, `"bomFormat": "SPDX"`), want: "bomFormat", schema: full},
		{name: "sbom-no-components", files: edited(t, ff, "sbom.cdx.json", string(ff["sbom.cdx.json"]), `{"bomFormat": "CycloneDX", "specVersion": "1.6", "components": []}`), want: "component", schema: full},
		{name: "component-unnamed", files: sbom(`"name": "ffmpeg"`, `"name": ""`), want: "name", schema: full},
		{name: "component-unversioned", files: sbom(`"version": "9.1"`, `"version": ""`), want: "version", schema: full},
		{name: "component-unlicensed", files: sbom(`"expression": "LGPL-2.1-or-later"`, `"expression": ""`), want: "licen", schema: full},
		{name: "component-no-source", files: sbom(`"uid": "`+ffmpegCommit+`"`, `"uid": ""`), want: "commit", schema: full},
		{name: "component-short-commit", files: sbom(ffmpegCommit, ffmpegCommit[:12]), want: ffmpegCommit[:12], schema: full},
		{name: "component-another-hash", files: sbom(`"pedigree": {`, `"hashes": [{"alg": "SHA-1", "content": "aa"}], "pedigree": {`), want: "SHA-1", schema: full},
		{name: "no-component-for-the-package", files: sbom(`"name": "ffmpeg"`, `"name": "libav"`), want: "ffmpeg", schema: full},
		{name: "component-neither-purl-nor-cpe", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, ``), want: "neither a purl nor a cpe", schema: full},
		{name: "purl-without-scheme", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"purl": "github/FFmpeg/FFmpeg@n9.1",`), want: "purl", schema: full},
		{name: "purl-without-type", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"purl": "pkg:ffmpeg",`), want: "purl", schema: full},
		{name: "purl-type-with-a-digit-first", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"purl": "pkg:7z/ffmpeg@9.1",`), want: "purl", schema: full},
		{name: "purl-type-with-a-space", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"purl": "pkg:gen eric/ffmpeg@9.1",`), want: "purl", schema: full},
		{name: "purl-without-name", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"purl": "pkg:github/FFmpeg/@9.1",`), want: "purl", schema: full},
		{name: "purl-empty-namespace-segment", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"purl": "pkg:github/FFmpeg//FFmpeg@9.1",`), want: "purl", schema: full},
		{name: "purl-empty-version", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"purl": "pkg:generic/ffmpeg@",`), want: "purl", schema: full},
		{name: "purl-bad-escape", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"purl": "pkg:generic/ff%zzmpeg@9.1",`), want: "purl", schema: full},
		{name: "cpe-not-2.3", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"cpe": "cpe:/a:ffmpeg:ffmpeg:9.1",`), want: "cpe", schema: full},
		{name: "cpe-too-few-fields", files: sbom(`"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1:*:*:*:*:*:*:*",`, `"cpe": "cpe:2.3:a:ffmpeg:ffmpeg:9.1",`), want: "cpe", schema: full},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := manifest.FromRecords(rootOf(t, tt.files))
			if err == nil {
				t.Fatalf("FromRecords() succeeded, want an error holding %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("FromRecords() error = %q, want it to hold %q", err, tt.want)
			}
			if tt.wantIs != nil && !errors.Is(err, tt.wantIs) {
				t.Errorf("FromRecords() error = %v, want one wrapping %v", err, tt.wantIs)
			}
			if ue, ok := errors.AsType[*manifest.UnreadableError](err); !ok {
				t.Errorf("FromRecords() error = %v, want an *UnreadableError", err)
			} else if ue.Schema != tt.schema {
				t.Errorf("UnreadableError.Schema = %d, want %d", ue.Schema, tt.schema)
			}
		})
	}
}

// asArch returns records whose build info names arch, as an amd64 build's
// would.
func asArch(t *testing.T, files map[string][]byte, arch string) map[string][]byte {
	t.Helper()
	if arch == "arm64" {
		return files
	}
	return edited(t, files, "build-info.txt", "arch=arm64", "arch="+arch)
}

func TestFromOCIArchive(t *testing.T) {
	t.Parallel()
	ff := records(t)
	want := fromRecords(t)
	wantAMD64 := clone(&want)
	wantAMD64.Arch = "amd64"
	// What a carrier holds beside its binaries: a licence notice and a
	// link, neither of which needs.txt lists.
	withDocs := manifesttest.NeededFiles(ff["needs.txt"], "arm64")
	withDocs = append(withDocs,
		manifesttest.File{Name: "doc/ffmpeg/LICENSE.md", Body: []byte("FFmpeg is licensed under the LGPL\n")},
		manifesttest.File{Name: "bin/avprobe", Link: "ffprobe"},
	)

	published := manifesttest.Archive{Images: []manifesttest.Image{
		{Arch: "amd64", Records: asArch(t, ff, "amd64")},
		{Arch: "arm64", Records: ff},
	}}

	tests := []struct {
		name    string
		archive manifesttest.Archive
		arch    string
		want    manifest.Manifest
	}{
		{
			name:    "build",
			archive: manifesttest.Archive{Images: []manifesttest.Image{{Arch: "arm64", Records: ff}}},
			arch:    "arm64",
			want:    want,
		},
		{name: "published-arm64", archive: published, arch: "arm64", want: want},
		{name: "published-amd64", archive: published, arch: "amd64", want: wantAMD64},
		{
			name:    "flat",
			archive: manifesttest.Archive{Flat: true, Images: []manifesttest.Image{{Arch: "amd64", Records: asArch(t, ff, "amd64")}}},
			arch:    "amd64",
			want:    wantAMD64,
		},
		{
			name:    "uncompressed",
			archive: manifesttest.Archive{Images: []manifesttest.Image{{Arch: "arm64", Records: ff, LayerMediaType: manifesttest.MediaLayerTar}}},
			arch:    "arm64",
			want:    want,
		},
		{
			name:    "docs-and-links",
			archive: manifesttest.Archive{Images: []manifesttest.Image{{Arch: "arm64", Records: ff, Files: withDocs}}},
			arch:    "arm64",
			want:    want,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := manifest.FromOCIArchive(manifesttest.Write(t, tt.archive), tt.arch)
			if err != nil {
				t.Fatalf("FromOCIArchive() error = %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("FromOCIArchive() differs from the records: %q", manifest.Diff(tt.want, got))
			}
		})
	}
}

func TestFromOCIArchiveRefuses(t *testing.T) {
	t.Parallel()
	ff := records(t)
	one := func(img manifesttest.Image) *manifesttest.Archive {
		if img.Arch == "" {
			img.Arch = "arm64"
		}
		if img.Records == nil {
			img.Records = ff
		}
		return &manifesttest.Archive{Images: []manifesttest.Image{img}}
	}
	ffmpegOnly := []manifesttest.File{{Name: "bin/ffmpeg", Body: manifesttest.ELF("arm64")}}
	both := func(extra ...manifesttest.File) []manifesttest.File {
		return append(manifesttest.NeededFiles(ff["needs.txt"], "arm64"), extra...)
	}
	capability := map[string]string{manifesttest.CapabilityPAX: "\x01\x00\x00\x02\x00\x04\x00\x00"}
	// ELF files of another class or byte order than every carrier's, which
	// are still ELF files check-elf must have read.
	elf := func(class, data byte) []byte {
		head := manifesttest.ELF("arm64")
		head[4], head[5] = class, data
		return head
	}

	tests := []struct {
		name    string
		archive *manifesttest.Archive
		// path replaces the archive with a file holding these bytes.
		path []byte
		arch string
		// want is a substring the error must hold.
		want string
		// wantIs is an error the error must wrap, if any.
		wantIs error
		// unreadable is whether the error must wrap an *UnreadableError,
		// as only records that cannot be read do.
		unreadable bool
	}{
		{name: "arch-absent", archive: one(manifesttest.Image{}), arch: "amd64", want: "amd64", wantIs: manifest.ErrNoImage},
		{
			name: "capability", arch: "arm64", want: "/bin/ffprobe", wantIs: manifest.ErrFileCapability,
			archive: one(manifesttest.Image{Files: []manifesttest.File{ffmpegOnly[0], {Name: "bin/ffprobe", Body: manifesttest.ELF("arm64"), PAX: capability}}}),
		},
		{
			name: "capability-on-a-notice", arch: "arm64", want: "/doc/ffmpeg/LICENSE.md", wantIs: manifest.ErrFileCapability,
			archive: one(manifesttest.Image{Files: both(manifesttest.File{Name: "doc/ffmpeg/LICENSE.md", Body: []byte("x"), PAX: capability})}),
		},
		{name: "binary-missing", archive: one(manifesttest.Image{Files: ffmpegOnly}), arch: "arm64", want: "/bin/ffprobe"},
		{name: "no-files", archive: one(manifesttest.Image{NoFiles: true}), arch: "arm64", want: "/bin/ffmpeg"},
		{
			name: "binary-a-link", arch: "arm64", want: "/bin/ffprobe",
			archive: one(manifesttest.Image{Files: []manifesttest.File{ffmpegOnly[0], {Name: "bin/ffprobe", Link: "ffmpeg"}}}),
		},
		{
			name: "binary-not-elf", arch: "arm64", want: "/bin/ffprobe",
			archive: one(manifesttest.Image{Files: []manifesttest.File{ffmpegOnly[0], {Name: "bin/ffprobe", Body: []byte("#!/bin/sh\n")}}}),
		},
		{name: "binary-another-arch", archive: one(manifesttest.Image{ELFArch: "amd64"}), arch: "arm64", want: "/bin/ffmpeg", wantIs: manifest.ErrArch},
		{
			name: "elf-unlisted", arch: "arm64", want: "/lib/libavcodec.so.62",
			archive: one(manifesttest.Image{Files: both(manifesttest.File{Name: "lib/libavcodec.so.62", Body: manifesttest.ELF("arm64")})}),
		},
		{
			name: "binary-32-bit", arch: "arm64", want: "/bin/ffprobe",
			archive: one(manifesttest.Image{Files: []manifesttest.File{ffmpegOnly[0], {Name: "bin/ffprobe", Body: elf(1, 1)}}}),
		},
		{
			name: "binary-big-endian", arch: "arm64", want: "/bin/ffprobe",
			archive: one(manifesttest.Image{Files: []manifesttest.File{ffmpegOnly[0], {Name: "bin/ffprobe", Body: elf(2, 2)}}}),
		},
		{
			name: "elf-unlisted-32-bit", arch: "arm64", want: "/lib/libavcodec.so.62",
			archive: one(manifesttest.Image{Files: both(manifesttest.File{Name: "lib/libavcodec.so.62", Body: elf(1, 1)})}),
		},
		{
			name: "elf-unlisted-big-endian", arch: "arm64", want: "/lib/libavcodec.so.62",
			archive: one(manifesttest.Image{Files: both(manifesttest.File{Name: "lib/libavcodec.so.62", Body: elf(2, 2)})}),
		},
		{name: "records-missing", archive: one(manifesttest.Image{Records: without(ff, "sbom.cdx.json")}), arch: "arm64", want: "sbom.cdx.json", wantIs: fs.ErrNotExist, unreadable: true},
		{name: "build-info-disagrees", archive: one(manifesttest.Image{Arch: "amd64", ELFArch: "amd64"}), arch: "amd64", want: "arm64", wantIs: manifest.ErrArch},
		{name: "config-disagrees", archive: one(manifesttest.Image{ConfigArch: "amd64"}), arch: "arm64", want: "amd64", wantIs: manifest.ErrArch},
		{name: "whiteout", archive: one(manifesttest.Image{Extra: []manifesttest.Entry{{Name: "records/.wh.needs.txt"}}}), arch: "arm64", want: ".wh."},
		{name: "zstd", archive: one(manifesttest.Image{LayerMediaType: manifesttest.MediaLayerZstd}), arch: "arm64", want: "zstd"},
		{
			name: "two-images",
			archive: &manifesttest.Archive{Images: []manifesttest.Image{
				{Arch: "arm64", Records: ff}, {Arch: "arm64", Records: edited(t, ff, "build-info.txt", "tag=bazarr", "tag=lidarr")},
			}},
			arch: "arm64", want: "2 images",
		},
		{name: "not-a-tar", path: []byte("this is not an archive\n"), arch: "arm64", want: "index.json"},
		{name: "absent", arch: "arm64", want: "nothing-here.tar", wantIs: fs.ErrNotExist},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "nothing-here.tar")
			switch {
			case tt.archive != nil:
				path = manifesttest.Write(t, *tt.archive)
			case tt.path != nil:
				if err := os.WriteFile(path, tt.path, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err := manifest.FromOCIArchive(path, tt.arch)
			if err == nil {
				t.Fatalf("FromOCIArchive() succeeded, want an error holding %q", tt.want)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("FromOCIArchive() error = %q, want it to hold %q", err, tt.want)
			}
			if tt.wantIs != nil && !errors.Is(err, tt.wantIs) {
				t.Errorf("FromOCIArchive() error = %v, want one wrapping %v", err, tt.wantIs)
			}
			for _, other := range []error{manifest.ErrNoImage, manifest.ErrFileCapability, manifest.ErrArch} {
				if !errors.Is(other, tt.wantIs) && errors.Is(err, other) {
					t.Errorf("FromOCIArchive() error = %v wraps %v as well", err, other)
				}
			}
			if _, ok := errors.AsType[*manifest.UnreadableError](err); ok != tt.unreadable {
				t.Errorf("FromOCIArchive() error = %v wraps an *UnreadableError: %t, want %t", err, ok, tt.unreadable)
			}
		})
	}
}

const (
	commitNew    = "0123456789abcdef0123456789abcdef01234567"
	toolchainNew = "sha256:00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"
	recipeNew    = "2222222222222222222222222222222222222222222222222222222222222222"
)

func TestDiff(t *testing.T) {
	t.Parallel()
	base := fromRecords(t)
	ffmpegNow := "9.1@commit:" + ffmpegCommit + " (LGPL-2.1-or-later)"

	tests := []struct {
		name string
		edit func(m *manifest.Manifest)
		want []string
	}{
		{name: "equal", edit: func(*manifest.Manifest) {}, want: nil},
		{
			name: "component-moved",
			edit: func(m *manifest.Manifest) {
				m.Components["ffmpeg"] = manifest.Component{Version: "9.2", Source: "commit:" + commitNew, License: "LGPL-2.1-or-later"}
			},
			want: []string{"component ffmpeg: " + ffmpegNow + " → 9.2@commit:" + commitNew + " (LGPL-2.1-or-later)"},
		},
		{
			name: "licence-moved",
			edit: func(m *manifest.Manifest) {
				c := m.Components["ffmpeg"]
				c.License = "GPL-2.0-or-later"
				m.Components["ffmpeg"] = c
			},
			want: []string{"component ffmpeg: " + ffmpegNow + " → 9.1@commit:" + ffmpegCommit + " (GPL-2.0-or-later)"},
		},
		{
			name: "component-added",
			edit: func(m *manifest.Manifest) {
				m.Components["zenlib"] = manifest.Component{Version: "0.4.41", Source: "commit:" + commitNew, License: "BSD-2-Clause"}
			},
			want: []string{"component zenlib: added at 0.4.41@commit:" + commitNew + " (BSD-2-Clause)"},
		},
		{
			name: "needs-moved",
			edit: func(m *manifest.Manifest) { m.Needs["/bin/ffprobe"] = []string{"libm.so.6", "libc.so.6"} },
			want: []string{"binary /bin/ffprobe: libssl.so.3 libcrypto.so.3 libm.so.6 libc.so.6 → libm.so.6 libc.so.6"},
		},
		{
			name: "binary-removed",
			edit: func(m *manifest.Manifest) { delete(m.Needs, "/bin/ffprobe") },
			want: []string{"binary /bin/ffprobe: removed, was libssl.so.3 libcrypto.so.3 libm.so.6 libc.so.6"},
		},
		{
			name: "static-binary-added",
			edit: func(m *manifest.Manifest) { m.Needs["/bin/ffplay"] = nil },
			want: []string{"binary /bin/ffplay: added at (none)"},
		},
		{
			name: "everything-in-order",
			edit: func(m *manifest.Manifest) {
				m.Needs["/bin/ffmpeg"] = []string{"libc.so.6"}
				m.Components["ffmpeg"] = manifest.Component{Version: "9.2", Source: "commit:" + commitNew, License: "LGPL-2.1-or-later"}
				m.Recipe = recipeNew
				m.Toolchain = toolchainNew
				m.Tag = "lidarr"
			},
			want: []string{
				"tag: bazarr → lidarr",
				"toolchain: " + toolchainDigest + " → " + toolchainNew,
				"recipe: " + recipe + " → " + recipeNew,
				"component ffmpeg: " + ffmpegNow + " → 9.2@commit:" + commitNew + " (LGPL-2.1-or-later)",
				"binary /bin/ffmpeg: libssl.so.3 libcrypto.so.3 libm.so.6 libc.so.6 → libc.so.6",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			b := clone(&base)
			tt.edit(&b)
			if got := manifest.Diff(base, b); !slices.Equal(got, tt.want) {
				t.Errorf("Diff() = %q, want %q", got, tt.want)
			}
		})
	}
}

// unreadable returns the UnreadableError FromRecords gives for files.
func unreadable(t *testing.T, files map[string][]byte) *manifest.UnreadableError {
	t.Helper()
	_, err := manifest.FromRecords(rootOf(t, files))
	ue, ok := errors.AsType[*manifest.UnreadableError](err)
	if !ok {
		t.Fatalf("FromRecords() error = %v, want an *UnreadableError", err)
	}
	return ue
}

func TestChanges(t *testing.T) {
	t.Parallel()
	ff := records(t)
	arm := fromRecords(t)
	amd := clone(&arm)
	amd.Arch = "amd64"
	moved := func(m *manifest.Manifest, edit func(*manifest.Manifest)) manifest.Manifest {
		out := clone(m)
		edit(&out)
		return out
	}
	setToolchain := func(m *manifest.Manifest) { m.Toolchain = toolchainNew }
	setRecipe := func(m *manifest.Manifest) { m.Recipe = recipeNew }
	armNeeds := moved(&arm, func(m *manifest.Manifest) { m.Needs["/bin/ffprobe"] = []string{"libc.so.6"} })
	// Two reads of the same records, as two builds of the same inputs give
	again := fromRecords(t)
	againAMD := clone(&again)
	againAMD.Arch = "amd64"

	tests := []struct {
		name    string
		pairs   map[string]manifest.Pair
		want    string
		wantErr string
	}{
		{
			name: "one-arch-moved",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: amd, Published: new(amd)},
				"arm64": {Candidate: armNeeds, Published: new(arm)},
			},
			want: "arm64: binary /bin/ffprobe: libssl.so.3 libcrypto.so.3 libm.so.6 libc.so.6 → libc.so.6",
		},
		{
			name: "identical_is_empty",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: againAMD, Published: new(amd)},
				"arm64": {Candidate: again, Published: new(arm)},
			},
			want: "",
		},
		{
			name: "toolchain_moved",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: moved(&amd, setToolchain), Published: new(amd)},
				"arm64": {Candidate: moved(&arm, setToolchain), Published: new(arm)},
			},
			want: "amd64: toolchain: " + toolchainDigest + " → " + toolchainNew + "\narm64: toolchain: " + toolchainDigest + " → " + toolchainNew,
		},
		{
			name: "recipe_moved",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: moved(&amd, setRecipe), Published: new(amd)},
				"arm64": {Candidate: moved(&arm, setRecipe), Published: new(arm)},
			},
			want: "amd64: recipe: " + recipe + " → " + recipeNew + "\narm64: recipe: " + recipe + " → " + recipeNew,
		},
		{
			// A published carrier with a record missing, as one from before
			// a schema that added it would be
			name: "record_missing_published_is_a_change",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: amd, Unreadable: unreadable(t, without(asArch(t, ff, "amd64"), "needs.txt"))},
				"arm64": {Candidate: arm, Unreadable: unreadable(t, without(ff, "needs.txt"))},
			},
			want: "amd64: published manifest unreadable (schema 0)\narm64: published manifest unreadable (schema 0)",
		},
		{
			// Every record there, and one this commit cannot read
			name: "unreadable_published_is_a_change",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: amd, Published: new(amd)},
				"arm64": {Candidate: arm, Unreadable: unreadable(t, edited(t, ff, "build-info.txt", "arch=arm64", "arch=x"))},
			},
			want: "arm64: published manifest unreadable (schema 1)",
		},
		{
			name: "published-and-unreadable",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: amd, Published: new(amd)},
				"arm64": {Candidate: arm, Published: new(arm), Unreadable: unreadable(t, without(ff, "needs.txt"))},
			},
			wantErr: "arm64",
		},
		{
			name: "one-arch-unpublished",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: amd},
				"arm64": {Candidate: arm, Published: new(arm)},
			},
			want: "amd64: not published",
		},
		{
			name:    "arm64-missing",
			pairs:   map[string]manifest.Pair{"amd64": {Candidate: amd, Published: new(amd)}},
			wantErr: "arm64",
		},
		{
			name:    "amd64-missing",
			pairs:   map[string]manifest.Pair{"arm64": {Candidate: arm, Published: new(arm)}},
			wantErr: "amd64",
		},
		{
			name: "unknown-arch",
			pairs: map[string]manifest.Pair{
				"amd64":   {Candidate: amd, Published: new(amd)},
				"arm64":   {Candidate: arm, Published: new(arm)},
				"riscv64": {Candidate: arm},
			},
			wantErr: "riscv64",
		},
		{
			name: "candidate-for-another-arch",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: arm, Published: new(amd)},
				"arm64": {Candidate: arm, Published: new(arm)},
			},
			wantErr: "amd64",
		},
		{
			name: "published-for-another-arch",
			pairs: map[string]manifest.Pair{
				"amd64": {Candidate: amd, Published: new(amd)},
				"arm64": {Candidate: arm, Published: new(amd)},
			},
			wantErr: "arm64",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := manifest.Changes(tt.pairs)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Changes() = %q, %v; want an error holding %q", got, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Changes() error = %v", err)
			}
			if got != tt.want {
				t.Errorf("Changes() = %q, want %q", got, tt.want)
			}
		})
	}
}
