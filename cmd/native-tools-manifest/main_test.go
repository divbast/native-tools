// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/divbast/native-tools/internal/manifest"
	"github.com/divbast/native-tools/internal/manifest/manifesttest"
	"github.com/divbast/native-tools/internal/recipe"
)

// records reads the ffmpeg:bazarr records from the manifest package's
// testdata, as an arch build would have written them, for the variant
// named: ffmpeg-bazarr, or another tag of ffmpeg.
func records(t *testing.T, variant, arch string) map[string][]byte {
	t.Helper()
	dir := filepath.Join("..", "..", "internal", "manifest", "testdata", "ffmpeg-bazarr")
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
	tag, ok := strings.CutPrefix(variant, "ffmpeg-")
	if !ok {
		t.Fatalf("the testdata holds ffmpeg's records, not %s's", variant)
	}
	files["build-info.txt"] = bytes.Replace(files["build-info.txt"], []byte("tag=bazarr"), []byte("tag="+tag), 1)
	files["build-info.txt"] = bytes.Replace(files["build-info.txt"], []byte("arch=arm64"), []byte("arch="+arch), 1)
	return files
}

// carrier writes one variant's carrier for arch, as the build exports it.
func carrier(t *testing.T, variant, arch string, edit func(*manifesttest.Image)) string {
	t.Helper()
	img := manifesttest.Image{Arch: arch, Records: records(t, variant, arch)}
	if edit != nil {
		edit(&img)
	}
	return manifesttest.Write(t, manifesttest.Archive{Images: []manifesttest.Image{img}})
}

// published writes one variant's published index, with an image for each
// of arches, each changed by edit if it is not nil.
func published(t *testing.T, variant string, edit func(*manifesttest.Image), arches ...string) string {
	t.Helper()
	var a manifesttest.Archive
	for _, arch := range arches {
		img := manifesttest.Image{Arch: arch, Records: records(t, variant, arch)}
		if edit != nil {
			edit(&img)
		}
		a.Images = append(a.Images, img)
	}
	return manifesttest.Write(t, a)
}

// fixture builds a test's arguments.
type fixture struct{ t *testing.T }

func (f fixture) carrier(variant, arch string, edit func(*manifesttest.Image)) string {
	f.t.Helper()
	return carrier(f.t, variant, arch, edit)
}

func (f fixture) published(variant string, edit func(*manifesttest.Image), arches ...string) string {
	f.t.Helper()
	return published(f.t, variant, edit, arches...)
}

func (f fixture) json(m *manifest.Manifest) string {
	f.t.Helper()
	return writeJSON(f.t, m)
}

func (f fixture) file(data string) string {
	f.t.Helper()
	return writeFile(f.t, data)
}

const (
	ffmpegCommit = "9b1e5a7c3d2f4e6a8b0c1d3e5f7a9b2c4d6e8f01"
	commitNew    = "0123456789abcdef0123456789abcdef01234567"
)

// moved is a carrier built from another FFmpeg commit.
func moved(img *manifesttest.Image) {
	img.Records["sbom.cdx.json"] = bytes.Replace(img.Records["sbom.cdx.json"], []byte(ffmpegCommit), []byte(commitNew), 1)
}

// relinked is a carrier whose ffprobe needs fewer libraries.
func relinked(img *manifesttest.Image) {
	img.Records["needs.txt"] = bytes.Replace(img.Records["needs.txt"],
		[]byte("/bin/ffprobe libssl.so.3 libcrypto.so.3 "), []byte("/bin/ffprobe "), 1)
}

// noNeeds is a carrier from before needs.txt was recorded, as a schema that
// adds a record leaves every earlier carrier.
func noNeeds(img *manifesttest.Image) {
	delete(img.Records, "needs.txt")
	img.Files = []manifesttest.File{}
}

// garbled is a carrier with every record, one of which this commit cannot
// read.
func garbled(img *manifesttest.Image) {
	img.Records["sbom.cdx.json"] = []byte("CycloneDX, but not as this reads it\n")
}

func capability(img *manifesttest.Image) {
	img.Files = manifesttest.NeededFiles(img.Records["needs.txt"], img.Arch)
	img.Files[0].PAX = map[string]string{manifesttest.CapabilityPAX: "\x01"}
}

func writeJSON(t *testing.T, m *manifest.Manifest) string {
	t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeFile(t *testing.T, data string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunOCI(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		args       func(f fixture) []string
		wantCode   int
		wantStderr string
	}{
		{
			name: "ok",
			args: func(f fixture) []string {
				return []string{"-oci", f.carrier("ffmpeg-bazarr", "amd64", nil), "-arch", "amd64"}
			},
			wantCode: 0,
		},
		{
			name: "ok-with-variant",
			args: func(f fixture) []string {
				return []string{"-oci", f.carrier("ffmpeg-bazarr", "amd64", nil), "-arch", "amd64", "-variant", "ffmpeg-bazarr"}
			},
			wantCode: 0,
		},
		{
			name: "capability",
			args: func(f fixture) []string {
				return []string{"-oci", f.carrier("ffmpeg-bazarr", "arm64", capability), "-arch", "arm64", "-variant", "ffmpeg-bazarr"}
			},
			wantCode: 1, wantStderr: "file capability",
		},
		{
			name: "another-variant",
			args: func(f fixture) []string {
				return []string{"-oci", f.carrier("ffmpeg-lidarr", "arm64", nil), "-arch", "arm64", "-variant", "ffmpeg-bazarr"}
			},
			wantCode: 1, wantStderr: "ffmpeg-lidarr",
		},
		{
			name: "another-arch",
			args: func(f fixture) []string {
				return []string{"-oci", f.carrier("ffmpeg-bazarr", "arm64", nil), "-arch", "amd64"}
			},
			wantCode: 1, wantStderr: "linux/amd64",
		},
		{
			name:     "no-arch",
			args:     func(f fixture) []string { return []string{"-oci", f.carrier("ffmpeg-bazarr", "arm64", nil)} },
			wantCode: 2, wantStderr: "-arch",
		},
		{
			name: "stray-argument",
			args: func(f fixture) []string {
				return []string{"-oci", f.carrier("ffmpeg-bazarr", "arm64", nil), "-arch", "arm64", "extra"}
			},
			wantCode: 2, wantStderr: "extra",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run(tt.args(fixture{t}), &stdout, &stderr)
			if code != tt.wantCode {
				t.Fatalf("run() = %d, want %d; stderr: %s", code, tt.wantCode, stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to hold %q", stderr.String(), tt.wantStderr)
			}
			if code != 0 {
				if stdout.Len() != 0 {
					t.Errorf("stdout = %q, want nothing", stdout.String())
				}
				return
			}
			var m manifest.Manifest
			dec := json.NewDecoder(&stdout)
			dec.DisallowUnknownFields()
			if err := dec.Decode(&m); err != nil {
				t.Fatalf("stdout is not a manifest: %v", err)
			}
			if m.Variant() != "ffmpeg-bazarr" || m.Arch != "amd64" || len(m.Needs) != 2 {
				t.Errorf("printed %s/%s with %d binaries, want ffmpeg-bazarr/amd64 with 2", m.Variant(), m.Arch, len(m.Needs))
			}
			// The publish job reads the version it annotates the index
			// with from here.
			if c := m.Components[m.Package]; c.Version != "9.1" {
				t.Errorf("printed the component %s as %+v, want version 9.1", m.Package, c)
			}
		})
	}
}

func TestRunCompare(t *testing.T) {
	t.Parallel()
	base, err := manifest.FromOCIArchive(carrier(t, "ffmpeg-bazarr", "arm64", nil), "arm64")
	if err != nil {
		t.Fatal(err)
	}
	bumped := base
	bumped.Recipe = strings.Repeat("2", 64)

	tests := []struct {
		name       string
		args       func(f fixture) []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:     "equal",
			args:     func(f fixture) []string { return []string{"-compare", f.json(&base), f.json(&base)} },
			wantCode: 0,
		},
		{
			name:       "differ",
			args:       func(f fixture) []string { return []string{"-compare", f.json(&base), f.json(&bumped)} },
			wantCode:   1,
			wantStdout: "recipe: " + base.Recipe + " → " + bumped.Recipe + "\n",
		},
		{
			name:       "unreadable",
			args:       func(f fixture) []string { return []string{"-compare", f.json(&base), "/nonexistent/b.json"} },
			wantCode:   2,
			wantStderr: "b.json",
		},
		{
			name: "not-a-manifest",
			args: func(f fixture) []string {
				return []string{"-compare", f.json(&base), f.file(`{"schema":1,"surprise":true}`)}
			},
			wantCode:   2,
			wantStderr: "surprise",
		},
		{
			name:       "one-file",
			args:       func(f fixture) []string { return []string{"-compare", f.json(&base)} },
			wantCode:   2,
			wantStderr: "two",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run(tt.args(fixture{t}), &stdout, &stderr)
			if code != tt.wantCode {
				t.Fatalf("run() = %d, want %d; stderr: %s", code, tt.wantCode, stderr.String())
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to hold %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

func TestRunChanges(t *testing.T) {
	t.Parallel()
	const ff = "ffmpeg-bazarr"
	tests := []struct {
		name       string
		args       func(f fixture) []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name: "nothing-moved",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, nil, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode: 0,
		},
		{
			name: "arm64-relinked",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, nil, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier(ff, "arm64", relinked),
				}
			},
			wantCode:   0,
			wantStdout: "arm64: binary /bin/ffprobe: libssl.so.3 libcrypto.so.3 libm.so.6 libc.so.6 → libm.so.6 libc.so.6\n",
		},
		{
			// Both architectures, as one commit builds both
			name: "source-moved",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, nil, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", moved), "arm64=" + f.carrier(ff, "arm64", moved),
				}
			},
			wantCode: 0,
			wantStdout: "amd64: component ffmpeg: 9.1@commit:" + ffmpegCommit + " (LGPL-2.1-or-later) → 9.1@commit:" + commitNew + " (LGPL-2.1-or-later)\n" +
				"arm64: component ffmpeg: 9.1@commit:" + ffmpegCommit + " (LGPL-2.1-or-later) → 9.1@commit:" + commitNew + " (LGPL-2.1-or-later)\n",
		},
		{
			// A published carrier lacking a record, as a new schema leaves
			// every earlier one: a change, so the first build of the new
			// schema publishes
			name: "published-record-missing",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, noNeeds, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode: 0,
			wantStdout: "amd64: published manifest unreadable (schema 0)\n" +
				"arm64: published manifest unreadable (schema 0)\n",
		},
		{
			name: "published-records-garbled",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, garbled, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode: 0,
			wantStdout: "amd64: published manifest unreadable (schema 1)\n" +
				"arm64: published manifest unreadable (schema 1)\n",
		},
		{
			// A candidate is never let off: a build whose own records
			// cannot be read fails
			name: "candidate-record-missing",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, nil, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", noNeeds), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode:   1,
			wantStderr: "needs.txt",
		},
		{
			// What is published is read before it is let off as
			// unreadable, so a binary with a file capability still fails
			name: "published-capability",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, capability, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode:   1,
			wantStderr: "file capability",
		},
		{
			name: "amd64-unpublished",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, nil, "arm64"),
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode:   0,
			wantStdout: "amd64: not published\n",
		},
		{
			name: "nothing-published",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff,
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode:   0,
			wantStdout: "amd64: not published\narm64: not published\n",
		},
		{
			name: "arm64-missing",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, nil, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", nil),
				}
			},
			wantCode:   1,
			wantStderr: "arm64",
		},
		{
			name: "candidate-capability",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, nil, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", capability), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode:   1,
			wantStderr: "file capability",
		},
		{
			name: "candidate-another-variant",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published(ff, nil, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier("ffmpeg-lidarr", "arm64", nil),
				}
			},
			wantCode:   1,
			wantStderr: "ffmpeg-lidarr",
		},
		{
			name: "published-another-variant",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.published("ffmpeg-lidarr", nil, "amd64", "arm64"),
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode:   1,
			wantStderr: "ffmpeg-lidarr",
		},
		{
			name: "published-unreadable",
			args: func(f fixture) []string {
				return []string{
					"-changes", "-variant", ff, "-published", f.file("junk"),
					"amd64=" + f.carrier(ff, "amd64", nil), "arm64=" + f.carrier(ff, "arm64", nil),
				}
			},
			wantCode:   1,
			wantStderr: "index.json",
		},
		{
			name:       "no-variant",
			args:       func(fixture) []string { return []string{"-changes", "amd64=a.tar", "arm64=b.tar"} },
			wantCode:   2,
			wantStderr: "-variant",
		},
		{
			name:       "not-arch-equals-archive",
			args:       func(fixture) []string { return []string{"-changes", "-variant", ff, "a.tar"} },
			wantCode:   2,
			wantStderr: "a.tar",
		},
		{
			name:       "arch-twice",
			args:       func(fixture) []string { return []string{"-changes", "-variant", ff, "amd64=a.tar", "amd64=b.tar"} },
			wantCode:   2,
			wantStderr: "amd64",
		},
		{
			name:       "no-mode",
			args:       func(fixture) []string { return []string{"-variant", ff} },
			wantCode:   2,
			wantStderr: "usage",
		},
		{
			name:       "two-modes",
			args:       func(fixture) []string { return []string{"-changes", "-compare", "-variant", ff} },
			wantCode:   2,
			wantStderr: "usage",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run(tt.args(fixture{t}), &stdout, &stderr)
			if code != tt.wantCode {
				t.Fatalf("run() = %d, want %d; stderr: %s", code, tt.wantCode, stderr.String())
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("stdout = %q, want %q", stdout.String(), tt.wantStdout)
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to hold %q", stderr.String(), tt.wantStderr)
			}
		})
	}
}

// TestRunRecipe runs -recipe in a build context laid out as the
// repository is: it prints the variant's recipe as internal/recipe
// computes it, refuses a variant file the build would refuse, and moves
// only with what the variant's build reads.
func TestRunRecipe(t *testing.T) {
	t.Parallel()
	const containerfile = "ARG TOOLCHAIN_IMAGE=dhi.io/python:3.13.18-debian13-dev@sha256:aaaa\n" +
		"ARG RUNTIME_PYTHON313=dhi.io/python:3.13.18-debian13@sha256:bbbb\n" +
		"FROM ${RUNTIME_PYTHON313} AS runtime-python313\n" +
		"FROM ${TOOLCHAIN_IMAGE} AS toolchain\n" +
		"FROM scratch AS check-elf\n" +
		"COPY --from=runtime-python313 /usr/lib /runtimes/python3.13/usr/lib\n" +
		"COPY build/check-elf.sh /usr/local/bin/check-elf\n" +
		"FROM toolchain AS unrar\n" +
		"ARG UNRAR_FLAGS\n" +
		"COPY --from=check-elf / /\n" +
		"FROM unrar AS unrar-records\n" +
		"FROM scratch AS unrar-carrier\n" +
		"COPY --from=unrar-records /records/ /records/\n"
	layout := func(t *testing.T, containerfile string) string {
		t.Helper()
		dir := t.TempDir()
		for name, body := range map[string]string{
			"Containerfile":              containerfile,
			"build/check-elf.sh":         "echo check\n",
			"variants/unrar-default.env": "PACKAGE=unrar\nTAG=default\nTARGET=unrar-carrier\nUNRAR_FLAGS=-j1\n",
			"variants/unrar-pinned.env":  "PACKAGE=unrar\nTAG=pinned\nTARGET=unrar-carrier\nTOOLCHAIN_IMAGE=x\n",
		} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	recipeIn := func(t *testing.T, dir, variant string) (int, string, string) {
		t.Helper()
		var stdout, stderr bytes.Buffer
		code := run([]string{"-recipe", variant, "-dir", filepath.Join(dir, "variants"), "-containerfile", filepath.Join(dir, "Containerfile")}, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	dir := layout(t, containerfile)
	code, out, stderr := recipeIn(t, dir, "unrar-default")
	if code != 0 {
		t.Fatalf("-recipe exited %d: %s", code, stderr)
	}
	env, err := os.ReadFile(filepath.Join(dir, "variants", "unrar-default.env")) //nolint:gosec // G304: a file this test wrote
	if err != nil {
		t.Fatal(err)
	}
	want, err := recipe.Of(dir, []byte(containerfile), "unrar-carrier", env)
	if err != nil {
		t.Fatal(err)
	}
	if out != want+"\n" {
		t.Errorf("-recipe printed %q, want %q", out, want+"\n")
	}

	// A runtime's digest is no variant's recipe; the toolchain's is.
	for edit, moves := range map[[2]string]bool{
		{"@sha256:bbbb", "@sha256:bbbc"}: false,
		{"@sha256:aaaa", "@sha256:aaab"}: true,
	} {
		_, again, _ := recipeIn(t, layout(t, strings.Replace(containerfile, edit[0], edit[1], 1)), "unrar-default")
		if (again != out) != moves {
			t.Errorf("an edit of %s to %s moved the recipe: %t, want %t", edit[0], edit[1], again != out, moves)
		}
	}

	where := []string{"-dir", filepath.Join(dir, "variants"), "-containerfile", filepath.Join(dir, "Containerfile")}
	for name, tc := range map[string]struct {
		args []string
		code int
		want string
	}{
		"pinned":       {slices.Concat([]string{"-recipe", "unrar-pinned"}, where), 1, "TOOLCHAIN_IMAGE"},
		"absent":       {slices.Concat([]string{"-recipe", "unrar-calibre"}, where), 1, "unrar-calibre.env"},
		"with-another": {slices.Concat([]string{"-recipe", "unrar-default", "-compare"}, where), 2, "usage"},
		"stray":        {slices.Concat([]string{"-recipe", "unrar-default"}, where, []string{"extra"}), 2, "extra"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			args := tc.args
			if got := run(args, &stdout, &stderr); got != tc.code || !strings.Contains(stderr.String(), tc.want) {
				t.Errorf("run(%q) = %d, stderr %q; want %d naming %q", args, got, stderr.String(), tc.code, tc.want)
			}
		})
	}
}
