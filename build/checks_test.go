// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

// Package build tests the scripts the Containerfile runs inside its build
// stages, check-elf.sh and records.sh. Each runs against fixtures, check-elf
// against a stub readelf answering with what GNU readelf printed for real
// binaries, and every way each script can fail is seen failing.
package build

import (
	"cmp"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// result is how a script ended.
type result struct {
	code           int
	stdout, stderr string
}

// errorLines returns the ERROR lines a script printed.
func (r result) errorLines() []string {
	var lines []string
	for line := range strings.Lines(r.stderr) {
		if strings.HasPrefix(line, "ERROR: ") {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

// run runs ./<script>.sh with args and env, beside a PATH that finds the
// stubs in testdata/stubs, readelf and ar, before the host's own tools, and
// nothing else of the host's environment.
func run(t *testing.T, script string, args []string, env map[string]string) result {
	t.Helper()
	bin := t.TempDir()
	for _, tool := range []string{"readelf", "ar"} {
		stub, err := filepath.Abs(filepath.Join("testdata", "stubs", tool+".sh"))
		if err != nil {
			t.Fatal(err)
		}
		if linkErr := os.Symlink(stub, filepath.Join(bin, tool)); linkErr != nil {
			t.Fatal(linkErr)
		}
	}
	answers, err := filepath.Abs(filepath.Join("testdata", "readelf"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "./"+script+".sh", args...) //nolint:gosec // G204: the script is one of this package's own
	cmd.Env = []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"STUB_READELF=" + answers,
	}
	for name, value := range env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if _, ok := errors.AsType[*exec.ExitError](err); !ok {
			t.Fatalf("%s.sh: %v", script, err)
		}
	}
	return result{code: cmd.ProcessState.ExitCode(), stdout: stdout.String(), stderr: stderr.String()}
}

// write writes data to the file at path, making its directory.
func write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil { //nolint:gosec // G703: a path under the test's own temporary directory
		t.Fatal(err)
	}
}

// writeFiles writes each file of files, path to data, making its
// directory. A test builds the files it needs in a map and calls this once;
// write itself is called from here and from the one test that derives its
// files from the testdata. gosec's taint check, which the directive on
// write relies on, follows only a bounded number of a function's callers
// (securego/gosec#1712), so write must keep far fewer than 32.
func writeFiles(t *testing.T, files map[string]string) {
	t.Helper()
	for path, data := range files {
		write(t, path, data)
	}
}

// runtimes lays out runtime trees as the check-elf stage copies them in,
// one per name, each shipping the libraries listed for it under
// usr/lib/<triplet>, or at the path given when a library names one, and
// returns their root.
func runtimes(t *testing.T, trees map[string][]string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{}
	for name, libs := range trees {
		if len(libs) == 0 {
			if err := os.MkdirAll(filepath.Join(root, name, "usr", "lib"), 0o750); err != nil {
				t.Fatal(err)
			}
		}
		dir := filepath.Join(root, name, "usr", "lib", "aarch64-linux-gnu")
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		for _, lib := range libs {
			if strings.Contains(lib, "/") {
				files[filepath.Join(root, name, lib)] = ""
				continue
			}
			files[filepath.Join(dir, lib)] = ""
		}
	}
	writeFiles(t, files)
	return root
}

// binary writes a stand-in binary for the stub readelf: a file naming the
// testdata/readelf case it answers as.
func binary(t *testing.T, as string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "out", "bin", "ffmpeg")
	writeFiles(t, map[string]string{path: as})
	return path
}

// Every runtime the Containerfile checks against ships these, as the
// Debian 13 runtimes do.
var glibc = []string{"libc.so.6", "libm.so.6"}

func TestCheckELF(t *testing.T) {
	t.Parallel()
	every := map[string][]string{"aspnetcore": glibc, "node22": glibc, "python3.13": glibc, "python3.15": glibc}

	tests := []struct {
		name string
		// as is the testdata/readelf case the binary answers as.
		as string
		// args replace the binary and /bin/ffmpeg, when set.
		args  []string
		trees map[string][]string
		// noTrees points RUNTIMES at a directory that holds no tree.
		noTrees bool
		// carrierLibs are the files of the carrier's own lib directory, which
		// check-elf takes as a third argument when the field is set.
		carrierLibs []string
		// edit rewrites the binary's -d answer, old to new, once.
		edit [2]string
		// wantNeeds is the library list stdout must end with, when it is not
		// the hardened case's.
		wantNeeds string
		// want holds one string per ERROR line the script must print. Empty
		// means it passes.
		want []string
	}{
		{name: "hardened", as: "hardened", trees: every},
		{name: "not-pie", as: "nopie", trees: every, want: []string{"not position-independent"}},
		{name: "lazy", as: "lazy", trees: every, want: []string{"BIND_NOW"}},
		{name: "no-relro", as: "norelro", trees: every, want: []string{"RELRO"}},
		{
			name: "needs-what-one-runtime-lacks", as: "hardened",
			trees: map[string][]string{"aspnetcore": {"libc.so.6"}, "node22": glibc, "python3.13": glibc, "python3.15": glibc},
			want:  []string{"libm.so.6, which the aspnetcore runtime does not ship"},
		},
		// Node 22's runtime is one of the trees: a library the other three
		// ship and it does not is a fault.
		{
			name: "needs-what-node22-lacks", as: "hardened",
			trees: map[string][]string{"aspnetcore": glibc, "node22": {"libc.so.6"}, "python3.13": glibc, "python3.15": glibc},
			want:  []string{"libm.so.6, which the node22 runtime does not ship"},
		},
		{
			name: "needs-what-no-runtime-ships", as: "hardened", trees: every,
			edit: [2]string{"Shared library: [libm.so.6]", "Shared library: [libavcodec.so.62]"},
			want: []string{
				"libavcodec.so.62, which the aspnetcore runtime does not ship",
				"libavcodec.so.62, which the node22 runtime does not ship",
				"libavcodec.so.62, which the python3.13 runtime does not ship",
				"libavcodec.so.62, which the python3.15 runtime does not ship",
			},
		},
		{name: "no-runtime", as: "hardened", noTrees: true, want: []string{"aspnetcore, node22, python3.13 and python3.15"}},
		// The four consumers' trees exactly: one left out would go
		// unchecked, and one more is a tree no consumer runs on.
		{
			name: "a-runtime-missing", as: "hardened", trees: map[string][]string{"aspnetcore": glibc, "python3.13": glibc, "python3.15": glibc},
			want: []string{"aspnetcore, node22, python3.13 and python3.15"},
		},
		{
			name: "a-runtime-more", as: "hardened", trees: map[string][]string{"aspnetcore": glibc, "node22": glibc, "python3.12": glibc, "python3.13": glibc, "python3.15": glibc},
			want: []string{"aspnetcore, node22, python3.13 and python3.15"},
		},
		// A library counts only in usr/lib or usr/lib/<triplet>, where the
		// loader looks, and only by its exact name.
		{
			name: "a-library-in-usr-lib", as: "hardened",
			trees: map[string][]string{"python3.13": {"usr/lib/libc.so.6", "usr/lib/libm.so.6"}, "python3.15": glibc, "aspnetcore": glibc, "node22": glibc},
		},
		{
			name: "a-library-deeper-down", as: "hardened",
			trees: map[string][]string{"python3.13": {"libc.so.6", "usr/lib/python3.13/lib-dynload/libm.so.6"}, "python3.15": glibc, "aspnetcore": glibc, "node22": glibc},
			want:  []string{"libm.so.6, which the python3.13 runtime does not ship"},
		},
		{
			name: "a-library-named-as-a-pattern", as: "hardened", trees: every,
			edit: [2]string{"Shared library: [libm.so.6]", "Shared library: [lib?.so.6]"},
			want: []string{
				"lib?.so.6, which the aspnetcore runtime does not ship",
				"lib?.so.6, which the node22 runtime does not ship",
				"lib?.so.6, which the python3.13 runtime does not ship",
				"lib?.so.6, which the python3.15 runtime does not ship",
			},
		},
		// A library the carrier holds itself, in its own lib directory, needs
		// no runtime to ship it, and only when the carrier root is given.
		{
			name: "a-library-the-carrier-holds", as: "hardened", trees: every,
			edit:        [2]string{"Shared library: [libm.so.6]", "Shared library: [libvips.so.42]"},
			carrierLibs: []string{"libvips.so.42"}, wantNeeds: "libvips.so.42 libc.so.6",
		},
		{
			name: "a-library-the-carrier-lacks", as: "hardened", trees: every,
			edit:        [2]string{"Shared library: [libm.so.6]", "Shared library: [libvips.so.42]"},
			carrierLibs: []string{"libvips.so.8"},
			want: []string{
				"libvips.so.42, which the aspnetcore runtime does not ship",
				"libvips.so.42, which the node22 runtime does not ship",
				"libvips.so.42, which the python3.13 runtime does not ship",
				"libvips.so.42, which the python3.15 runtime does not ship",
			},
		},
		{
			name: "a-library-the-carrier-holds-without-its-root", as: "hardened", trees: every,
			edit: [2]string{"Shared library: [libm.so.6]", "Shared library: [libvips.so.42]"},
			want: []string{
				"libvips.so.42, which the aspnetcore runtime does not ship",
				"libvips.so.42, which the node22 runtime does not ship",
				"libvips.so.42, which the python3.13 runtime does not ship",
				"libvips.so.42, which the python3.15 runtime does not ship",
			},
		},
		{name: "relative-carrier-path", as: "hardened", trees: every, args: []string{"", "bin/ffmpeg"}, want: []string{"bin/ffmpeg"}},
		{name: "carrier-path-in-records", as: "hardened", trees: every, args: []string{"", "/records/ffmpeg"}, want: []string{"/records/ffmpeg"}},
		{name: "no-binary", as: "hardened", trees: every, args: []string{"/nonexistent/ffmpeg", "/bin/ffmpeg"}, want: []string{"/nonexistent/ffmpeg"}},
		{name: "one-argument", as: "hardened", trees: every, args: []string{""}, want: []string{"usage"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			as := tt.as
			if tt.edit[0] != "" {
				answers := t.TempDir()
				for _, f := range []string{"h", "d", "lW"} {
					data, err := os.ReadFile(filepath.Join("testdata", "readelf", tt.as, f+".txt")) //nolint:gosec // G304: the test's own testdata
					if err != nil {
						t.Fatal(err)
					}
					text := string(data)
					if f == "d" {
						if strings.Count(text, tt.edit[0]) != 1 {
							t.Fatalf("%s/d.txt holds %q other than once", tt.as, tt.edit[0])
						}
						text = strings.Replace(text, tt.edit[0], tt.edit[1], 1)
					}
					write(t, filepath.Join(answers, "edited", f+".txt"), text)
				}
				as = filepath.Join(answers, "edited")
			}
			bin := binary(t, as)
			args := []string{bin, "/bin/ffmpeg"}
			if tt.args != nil {
				args = slices.Clone(tt.args)
				if args[0] == "" {
					args[0] = bin
				}
			}
			if tt.carrierLibs != nil {
				carrier := t.TempDir()
				libs := map[string]string{}
				for _, lib := range tt.carrierLibs {
					libs[filepath.Join(carrier, "lib", lib)] = ""
				}
				writeFiles(t, libs)
				args = append(args, carrier)
			}
			root := runtimes(t, tt.trees)
			if tt.noTrees {
				root = t.TempDir()
			}
			r := run(t, "check-elf", args, map[string]string{"RUNTIMES": root})

			if len(tt.want) == 0 {
				if r.code != 0 {
					t.Fatalf("check-elf exited %d:\n%s", r.code, r.stderr)
				}
				want := "/bin/ffmpeg libm.so.6 libc.so.6\n"
				if tt.wantNeeds != "" {
					want = "/bin/ffmpeg " + tt.wantNeeds + "\n"
				}
				if r.stdout != want {
					t.Errorf("stdout = %q, want %q, the line needs.txt takes", r.stdout, want)
				}
				return
			}
			if r.code == 0 {
				t.Fatalf("check-elf passed, want it to fail with %q", tt.want)
			}
			if r.stdout != "" {
				t.Errorf("stdout = %q, want nothing, so that no failed binary reaches needs.txt", r.stdout)
			}
			got := r.errorLines()
			if len(got) != len(tt.want) {
				t.Fatalf("ERROR lines = %q, want %d, one per %q", got, len(tt.want), tt.want)
			}
			slices.Sort(got)
			for i, want := range tt.want {
				if !strings.Contains(got[i], want) {
					t.Errorf("ERROR line %q, want it to hold %q", got[i], want)
				}
			}
		})
	}
}

// The build's inputs to records.sh, as the records stage declares them.
var recordsEnv = map[string]string{
	"PACKAGE":         "ffmpeg",
	"TAG":             "bazarr",
	"TARGETARCH":      "arm64",
	"TOOLCHAIN_IMAGE": "dhi.io/python:3.13.18-debian13-dev@sha256:b0ca86f74c08861459092190d71bac669e7f7147c19939719c13f4d245b2f0ed",
	"RECIPE_SHA256":   "5f0c3e9d7a1b2c4d6e8f0a1b3c5d7e9f1a2b4c6d8e0f1a3b5c7d9e1f2a4b6c8d",
}

// wantBuildInfo is what records.sh writes for recordsEnv, which the
// manifest package's testdata holds too.
const wantBuildInfo = "package=ffmpeg\n" +
	"tag=bazarr\n" +
	"arch=arm64\n" +
	"toolchain=dhi.io/python:3.13.18-debian13-dev@sha256:b0ca86f74c08861459092190d71bac669e7f7147c19939719c13f4d245b2f0ed\n" +
	"recipe=5f0c3e9d7a1b2c4d6e8f0a1b3c5d7e9f1a2b4c6d8e0f1a3b5c7d9e1f2a4b6c8d\n"

func TestRecords(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		set   map[string]string
		unset []string
		// files are what the tool's stage left under RECORDS, beside
		// needs.txt and sbom.cdx.json; a nil value removes one.
		files map[string]*string
		want  []string
	}{
		{name: "ok"},
		{name: "no-package", unset: []string{"PACKAGE"}, want: []string{"PACKAGE"}},
		{name: "package-garbled", set: map[string]string{"PACKAGE": "ff-mpeg"}, want: []string{"PACKAGE"}},
		{name: "tag-garbled", set: map[string]string{"TAG": "Bazarr"}, want: []string{"TAG"}},
		{name: "no-arch", unset: []string{"TARGETARCH"}, want: []string{"TARGETARCH"}},
		{name: "another-arch", set: map[string]string{"TARGETARCH": "riscv64"}, want: []string{"TARGETARCH"}},
		{name: "toolchain-undigested", set: map[string]string{"TOOLCHAIN_IMAGE": "dhi.io/python:3.13.18-debian13-dev"}, want: []string{"TOOLCHAIN_IMAGE"}},
		{name: "recipe-with-file-name", set: map[string]string{"RECIPE_SHA256": recordsEnv["RECIPE_SHA256"] + "  -"}, want: []string{"RECIPE_SHA256"}},
		{name: "no-needs", files: map[string]*string{"needs.txt": nil}, want: []string{"needs.txt"}},
		{name: "empty-needs", files: map[string]*string{"needs.txt": new("")}, want: []string{"needs.txt"}},
		{name: "no-sbom", files: map[string]*string{"sbom.cdx.json": nil}, want: []string{"sbom.cdx.json"}},
		{name: "written-before", files: map[string]*string{"build-info.txt": new("package=x\n")}, want: []string{"build-info.txt"}},
		{
			name: "every-fault", unset: []string{"PACKAGE", "RECIPE_SHA256"}, files: map[string]*string{"sbom.cdx.json": nil},
			want: []string{"PACKAGE", "RECIPE_SHA256", "sbom.cdx.json"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			records := filepath.Join(t.TempDir(), "records")
			files := map[string]*string{
				"needs.txt":     new("/bin/ffmpeg libm.so.6 libc.so.6\n"),
				"sbom.cdx.json": new(`{"bomFormat": "CycloneDX"}` + "\n"),
			}
			maps.Copy(files, tt.files)
			written := map[string]string{}
			for name, body := range files {
				if body != nil {
					written[filepath.Join(records, name)] = *body
				}
			}
			writeFiles(t, written)
			env := map[string]string{"RECORDS": records}
			maps.Copy(env, recordsEnv)
			maps.Copy(env, tt.set)
			for _, k := range tt.unset {
				delete(env, k)
			}
			r := run(t, "records", nil, env)

			got, _ := os.ReadFile(filepath.Join(records, "build-info.txt")) //nolint:gosec // G304: the test's own temporary directory
			if len(tt.want) == 0 {
				if r.code != 0 {
					t.Fatalf("records.sh exited %d:\n%s", r.code, r.stderr)
				}
				if string(got) != wantBuildInfo {
					t.Errorf("build-info.txt = %q, want %q", got, wantBuildInfo)
				}
				return
			}
			if r.code == 0 {
				t.Fatalf("records.sh passed, want it to fail naming %q", tt.want)
			}
			lines := r.errorLines()
			if len(lines) != len(tt.want) {
				t.Fatalf("ERROR lines = %q, want one per %q", lines, tt.want)
			}
			for i, want := range tt.want {
				if !strings.Contains(lines[i], want) {
					t.Errorf("ERROR line %q, want it to hold %q", lines[i], want)
				}
			}
			if before := files["build-info.txt"]; before == nil && got != nil {
				t.Errorf("records.sh failed and still wrote build-info.txt: %q", got)
			} else if before != nil && string(got) != *before {
				t.Errorf("records.sh rewrote the build-info.txt it found: %q", got)
			}
		})
	}
}

// TestManifestTestdataIsWhatRecordsWrites holds the manifest package's
// build-info.txt fixture to what records.sh writes, so the two formats
// cannot part.
func TestManifestTestdataIsWhatRecordsWrites(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "internal", "manifest", "testdata", "ffmpeg-bazarr", "build-info.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != wantBuildInfo {
		t.Errorf("the manifest's testdata build-info.txt is %q, not what records.sh writes, %q", data, wantBuildInfo)
	}
	needs, err := os.ReadFile(filepath.Join("..", "internal", "manifest", "testdata", "ffmpeg-bazarr", "needs.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// check-elf's line: the carrier path, then each library, one space apart
	line := regexp.MustCompile(`^/[^ ]+( [^ ]+)*$`)
	for l := range strings.Lines(string(needs)) {
		if !line.MatchString(strings.TrimSuffix(l, "\n")) {
			t.Errorf("the manifest's testdata needs.txt holds %q, not a line check-elf prints", l)
		}
	}
}

// stubVips stands in for the built vips: asked for --vips-config, it
// prints config.txt beside it, and for -l foreign foreign.txt, as vips
// prints them; it fails when the file it would print is absent, and on any
// other call.
const stubVips = `#!/usr/bin/env bash
set -euo pipefail
here=$(dirname "$0")
case "$*" in
--vips-config) cat "${here}/config.txt" ;;
"-l foreign") cat "${here}/foreign.txt" ;;
*) exit 3 ;;
esac
`

const (
	vipsConfig = "enable modules: false\nGIF save with cgif: true\n"
	// vipsForeign is a cut of what vips -l foreign prints: each line names
	// a class, its nickname, then a description and flags.
	vipsForeign = "    VipsForeign (foreign), load and save image files, priority=0\n" +
		"      VipsForeignLoad (load), loaders, priority=0\n" +
		"          VipsForeignLoadPngBuffer (pngload_buffer), load png from buffer, priority=200, is_a_buffer, header, load\n" +
		"      VipsForeignSave (save), savers, priority=0, \n" +
		"          VipsForeignSaveCgifBuffer (gifsave_buffer), save as gif, nocache (.gif), priority=0, rgb alpha \n"
	// vipsExpect is what check-libvips holds that output to.
	vipsExpect = vipsConfig + "foreign:\n" +
		"    VipsForeign (foreign)\n" +
		"      VipsForeignLoad (load)\n" +
		"          VipsForeignLoadPngBuffer (pngload_buffer)\n" +
		"      VipsForeignSave (save)\n" +
		"          VipsForeignSaveCgifBuffer (gifsave_buffer)\n"
)

func TestCheckLibvips(t *testing.T) {
	t.Parallel()
	noGifsave := strings.Replace(vipsForeign, "          VipsForeignSaveCgifBuffer (gifsave_buffer), save as gif, nocache (.gif), priority=0, rgb alpha \n", "", 1)
	tests := []struct {
		name string
		// config and foreign replace what the stub prints, and noConfig and
		// noForeign make that call fail.
		config, foreign     *string
		noConfig, noForeign bool
		// expect replaces the .expect, and noExpect leaves none.
		expect   *string
		noExpect bool
		// want are the ERROR lines, by a part of each; diff, a line the
		// printed diff must hold.
		want []string
		diff string
	}{
		{name: "ok"},
		// A description or flags reworded upstream do not count.
		{name: "a-description-reworded", foreign: new(strings.ReplaceAll(vipsForeign, "save as gif", "write a GIF"))},
		{name: "a-saver-missing", foreign: new(noGifsave), want: []string{"is not"}, diff: "-          VipsForeignSaveCgifBuffer (gifsave_buffer)"},
		{
			name: "a-loader-more", want: []string{"is not"}, diff: "+          VipsForeignLoadSvgBuffer (svgload_buffer)",
			foreign: new(vipsForeign + "          VipsForeignLoadSvgBuffer (svgload_buffer), load svg, priority=0\n"),
		},
		{name: "an-option-changed", config: new(strings.Replace(vipsConfig, "cgif: true", "cgif: false", 1)), want: []string{"is not"}, diff: "+GIF save with cgif: false"},
		{name: "an-expect-stale", expect: new(vipsExpect + "extra\n"), want: []string{"is not"}, diff: "-extra"},
		{name: "no-expect", noExpect: true, want: []string{"does not exist"}},
		{name: "config-failing", noConfig: true, want: []string{"vips --vips-config failed"}},
		{name: "foreign-failing", noForeign: true, want: []string{"vips -l foreign failed"}},
		{name: "every-fault", noExpect: true, noConfig: true, noForeign: true, want: []string{"does not exist", "vips --vips-config failed", "vips -l foreign failed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			vips := filepath.Join(dir, "bin", "vips")
			stubs := map[string]string{vips: stubVips}
			if !tt.noConfig {
				stubs[filepath.Join(dir, "bin", "config.txt")] = *cmp.Or(tt.config, new(vipsConfig))
			}
			if !tt.noForeign {
				stubs[filepath.Join(dir, "bin", "foreign.txt")] = *cmp.Or(tt.foreign, new(vipsForeign))
			}
			expectFile := filepath.Join(dir, "libvips-x.expect")
			if !tt.noExpect {
				stubs[expectFile] = *cmp.Or(tt.expect, new(vipsExpect))
			}
			writeFiles(t, stubs)
			if err := os.Chmod(vips, 0o700); err != nil { //nolint:gosec // G302: the test's own stub, run by it
				t.Fatal(err)
			}

			r := run(t, "check-libvips", []string{vips, expectFile}, nil)
			if len(tt.want) == 0 {
				if r.code != 0 {
					t.Fatalf("check-libvips.sh exited %d:\n%s", r.code, r.stderr)
				}
				return
			}
			if r.code != 1 {
				t.Fatalf("check-libvips.sh exited %d, want 1 naming %q:\n%s", r.code, tt.want, r.stderr)
			}
			lines := r.errorLines()
			if len(lines) != len(tt.want) {
				t.Fatalf("check-libvips.sh printed %d ERROR lines, want %d (%q):\n%s", len(lines), len(tt.want), tt.want, r.stderr)
			}
			for i, part := range tt.want {
				if !strings.Contains(lines[i], part) {
					t.Errorf("ERROR line %d is %q, want it to name %q", i+1, lines[i], part)
				}
			}
			if tt.diff != "" && !strings.Contains(r.stderr, "\n"+tt.diff+"\n") {
				t.Errorf("check-libvips.sh printed no diff line %q:\n%s", tt.diff, r.stderr)
			}
		})
	}
}

// TestCheckLibvipsUsage checks that a wrong call is a usage error, not a
// failed check.
func TestCheckLibvipsUsage(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"one argument":    {"one"},
		"three arguments": {"one", "two", "three"},
	} {
		if r := run(t, "check-libvips", args, nil); r.code != 2 {
			t.Errorf("check-libvips.sh with %s exited %d, want 2", name, r.code)
		}
	}
}

// TestCheckPIC runs check-pic on a member list as a linker map gives it,
// each archive a directory of members for the ar stub, each member naming
// the testdata/readelf case whose rW.txt the readelf stub answers with:
// what GNU readelf 2.44 printed for object files of DHI's archives and of
// archives built with -fPIC.
func TestCheckPIC(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// members are the archive's members, each by the case it answers as.
		members map[string]string
		// lines replace the MEMBERS file, which otherwise lists every member.
		lines *string
		// want are the ERROR lines, by a part of each, sorted.
		want []string
	}{
		{name: "pic", members: map[string]string{"a.o": "pic-amd64", "b.o": "pic-arm64"}},
		{name: "tls-local-exec-amd64", members: map[string]string{"a.o": "pic-amd64", "setrans_client.o": "tlsle-amd64"}, want: []string{"libx.a(setrans_client.o) is not position-independent code: it has relocations R_X86_64_TPOFF32"}},
		{
			name: "tls-local-exec-arm64", members: map[string]string{"setrans_client.o": "tlsle-arm64"},
			want: []string{"R_AARCH64_TLSLE_ADD_TPREL_"},
		},
		{name: "absolute-amd64", members: map[string]string{"a.o": "abs-amd64"}, want: []string{"libx.a(a.o) is not position-independent code"}},
		{name: "absolute-arm64", members: map[string]string{"a.o": "abs-arm64"}, want: []string{"R_AARCH64_ABS32"}},
		{
			name: "two-members", members: map[string]string{"a.o": "abs-amd64", "b.o": "tlsle-arm64"},
			want: []string{"libx.a(a.o)", "libx.a(b.o)"},
		},
		{name: "a-member-missing", members: map[string]string{"a.o": "pic-amd64"}, lines: new("ARCHIVE(a.o)\nARCHIVE(gone.o)\n"), want: []string{"libx.a(gone.o) cannot be read"}},
		{name: "not-a-member-line", members: map[string]string{"a.o": "pic-amd64"}, lines: new("ARCHIVE(a.o)\nlibvips/libforeign.a\n"), want: []string{"is not ARCHIVE(MEMBER)"}},
		{name: "no-members", members: map[string]string{}, lines: new(""), want: []string{"lists no archive member"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			archive := filepath.Join(dir, "lib", "libx.a")
			if err := os.MkdirAll(archive, 0o750); err != nil {
				t.Fatal(err)
			}
			var lines strings.Builder
			files := map[string]string{}
			for _, member := range slices.Sorted(maps.Keys(tt.members)) {
				answers, err := filepath.Abs(filepath.Join("testdata", "readelf", tt.members[member]))
				if err != nil {
					t.Fatal(err)
				}
				files[filepath.Join(archive, member)] = answers
				lines.WriteString(archive + "(" + member + ")\n")
			}
			text := lines.String()
			if tt.lines != nil {
				text = strings.ReplaceAll(*tt.lines, "ARCHIVE", archive)
			}
			list := filepath.Join(dir, "members")
			files[list] = text
			writeFiles(t, files)

			r := run(t, "check-pic", []string{list}, nil)
			if len(tt.want) == 0 {
				if r.code != 0 {
					t.Fatalf("check-pic.sh exited %d:\n%s", r.code, r.stderr)
				}
				return
			}
			if r.code != 1 {
				t.Fatalf("check-pic.sh exited %d, want 1 naming %q:\n%s", r.code, tt.want, r.stderr)
			}
			got := r.errorLines()
			if len(got) != len(tt.want) {
				t.Fatalf("ERROR lines = %q, want %d, one per %q", got, len(tt.want), tt.want)
			}
			slices.Sort(got)
			for i, part := range tt.want {
				if !strings.Contains(got[i], part) {
					t.Errorf("ERROR line %q, want it to hold %q", got[i], part)
				}
			}
		})
	}
	if r := run(t, "check-pic", nil, nil); r.code != 2 {
		t.Errorf("check-pic.sh with no argument exited %d, want 2", r.code)
	}
}

// vipsMapFixture is the part of libvips.so.42's linker map check-cpp-members
// reads, as GNU ld 2.44 writes it: libvips.so.42 takes members of libhwy.a
// and libcgif.a, and none of libother.a, links two of libvips' own
// objects whole, and the next part, which names a member too, follows.
// LIB stands for the archives' directory.
const vipsMapFixture = `Archive member included to satisfy reference by file (symbol)

libvips/foreign/libnsgif/libnsgif.a.p/gif.c.o
                              --whole-archive
libvips/foreign/libforeign.a.p/archive.c.o
LIB/libhwy.a(hwy_targets.cc.o)
                              libvips/iofuncs/libiofuncs.a.p/vector.cpp.o (hwy::SetSupportedTargetsForTest(long))
LIB/libcgif.a(src_cgif.c.o)   libvips/foreign/libforeign.a.p/cgifsave.c.o (cgif_newgif)
LIB/libcgif.a(src_cgif.c.o)   libvips/foreign/libforeign.a.p/cgifsave.c.o (cgif_addframe)
VIPSEXTRA
Merging program properties

Removed property 0xc0000000 to merge crti.o (not found) and LIB/libother.a(x.o) (0x3)

Discarded input sections

`

// cppMapFixture is libvips-cpp.so.42's map, linked with -Wl,--cref:
// MEMBERS stands for the "Archive member included" lines, and its Cross
// Reference Table lists who references each symbol the members define,
// a long name with its file on the same line, a short one padded to the
// file's column.
const cppMapFixture = `Archive member included to satisfy reference by file (symbol)

MEMBERS
Merging program properties

Removed property 0xc0000000 to merge crti.o (not found) and LIB/libhwy.a(hwy_abort.cc.o) (0x3)

Cross Reference Table

Symbol                                            File
cgif_raw_close                                    LIB/libcgif.a(src_cgif_raw.c.o)
                                                  cplusplus/libvips-cpp.so.42.21.0.p/VImage.cpp.o
                                                  cplusplus/libvips-cpp.so.42.21.0.p/VError.cpp.o
cgif_raw_newgif                                   LIB/libcgif.a(src_cgif_raw.c.o)
std::__cxx11::basic_string<char, std::char_traits<char>, std::allocator<char> >::_M_dispose() LIB/libhwy.a(hwy_abort.cc.o)
                                                  cplusplus/libvips-cpp.so.42.21.0.p/VError.cpp.o
vips_sve_add                                      LIB/libcgif.a(sve.o)
                                                  cplusplus/libvips-cpp.so.42.21.0.p/VImage.cpp.o
`

// The member lines of cppMapFixture's cases, as GNU ld writes them.
const (
	hwyAbortLine = "LIB/libhwy.a(hwy_abort.cc.o)\n                              cplusplus/libvips-cpp.so.42.21.0.p/VError.cpp.o (_M_dispose())\n"
	cgifRawLine  = "LIB/libcgif.a(src_cgif_raw.c.o)\n                              cplusplus/libvips-cpp.so.42.21.0.p/VImage.cpp.o (cgif_raw_close)\n"
)

// TestCheckCPPMembers runs check-cpp-members on linker maps as GNU ld
// writes them, each archive a directory of members for the ar stub, each
// member naming the testdata/readelf case whose sW.txt the readelf stub
// answers with: what GNU readelf 2.44 printed for -C -sW of libhwy.a's
// hwy_abort.cc.o, whose symbols are all hidden; of libcgif.a's
// src_cgif_raw.c.o, whose are not; of an object with an SVE function,
// which readelf marks [VARIANT_PCS]; and of an object that defines no
// global symbol.
func TestCheckCPPMembers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// members are libvips-cpp.so.42's map's member lines.
		members string
		// vipsExtra are lines added to libvips.so.42's map's members.
		vipsExtra string
		// cppMap replaces libvips-cpp.so.42's map when set.
		cppMap *string
		// allowed are parts of the lines printed, in order.
		allowed []string
		// want are the ERROR lines, by a part of each, sorted.
		want []string
	}{
		{name: "no-member", members: ""},
		{name: "hidden-member-of-a-shared-archive", members: hwyAbortLine, allowed: []string{"libhwy.a(hwy_abort.cc.o): every symbol it defines is hidden"}},
		{
			name:    "exported-member-of-another-archive",
			members: "LIB/libother.a(x.o)            cplusplus/libvips-cpp.so.42.21.0.p/VImage.cpp.o (cgif_raw_close)\n",
			allowed: []string{"libother.a(x.o): libvips.so.42 links nothing of libother.a"},
		},
		{
			name:    "exported-member-of-a-shared-archive",
			members: cgifRawLine + hwyAbortLine,
			allowed: []string{"libhwy.a(hwy_abort.cc.o): every symbol it defines is hidden"},
			want: []string{
				"defines cgif_raw_addframe, which is not hidden, referenced by no file",
				"libcgif.a(src_cgif_raw.c.o), whose archive libvips.so.42 links too, and it defines cgif_raw_close, which is not hidden, referenced by cplusplus/libvips-cpp.so.42.21.0.p/VImage.cpp.o, cplusplus/libvips-cpp.so.42.21.0.p/VError.cpp.o",
				"defines cgif_raw_newgif, which is not hidden, referenced by no file",
			},
		},
		{
			name:    "the-same-archive-by-another-path",
			members: "LIB/../lib/libcgif.a(src_cgif_raw.c.o)\n",
			want:    []string{"cgif_raw_addframe", "cgif_raw_close", "cgif_raw_newgif"},
		},
		{
			name:    "variant-pcs",
			members: "LIB/libcgif.a(sve.o)          cplusplus/libvips-cpp.so.42.21.0.p/VImage.cpp.o (vips_sve_add)\n",
			want:    []string{"libcgif.a(sve.o), whose archive libvips.so.42 links too, and it defines vips_sve_add, which is not hidden, referenced by cplusplus/libvips-cpp.so.42.21.0.p/VImage.cpp.o"},
		},
		{
			name: "readelf-not-understood", members: "LIB/libcgif.a(empty.o)\n",
			want: []string{"libcgif.a(empty.o): readelf output not understood"},
		},
		{
			name: "a-member-missing", members: "LIB/libhwy.a(gone.o)            cplusplus/libvips-cpp.so.42.21.0.p/VError.cpp.o (x)\n",
			want: []string{"libhwy.a(gone.o) cannot be read"},
		},
		{
			name: "an-archive-missing", members: "LIB/libgone.a(x.o)\n",
			want: []string{"libgone.a is not there"},
		},
		{
			name: "a-relative-member", members: "lib/libcgif.a(src_cgif_raw.c.o)\n",
			want: []string{"unexpected line in its archive members: lib/libcgif.a(src_cgif_raw.c.o)"},
		},
		{
			name: "own-object-in-libvips-cpp", members: "libvips/foreign/libforeign.a.p/archive.c.o\n",
			want: []string{"unexpected line in its archive members: libvips/foreign/libforeign.a.p/archive.c.o"},
		},
		{
			name: "a-member-with-a-space", members: "LIB/libcgif.a(src cgif.o)\n",
			want: []string{"unexpected line in its archive members: "},
		},
		{
			name: "an-unknown-line-in-libvips", members: "", vipsExtra: "LIB/libhwy.a[hwy_targets.cc.o]\n",
			want: []string{"unexpected line in its archive members: "},
		},
		{
			name: "libvips-names-a-missing-archive", members: "", vipsExtra: "LIB/libgone.a(x.o)\n",
			want: []string{"libgone.a, which is not there"},
		},
		{
			name: "no-cross-reference-table", members: "",
			cppMap: new("Archive member included to satisfy reference by file (symbol)\n\nDiscarded input sections\n"),
			want:   []string{"has no Cross Reference Table: libvips-cpp.so.42 was not linked with -Wl,--cref"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			lib := filepath.Join(dir, "lib")
			files := map[string]string{}
			for member, answers := range map[string]string{
				"libhwy.a/hwy_abort.cc.o":    "hidden-arm64",
				"libcgif.a/src_cgif_raw.c.o": "exported-arm64",
				"libcgif.a/sve.o":            "variant-pcs-arm64",
				"libcgif.a/empty.o":          "no-symbols-arm64",
				"libother.a/x.o":             "exported-arm64",
			} {
				path, err := filepath.Abs(filepath.Join("testdata", "readelf", answers))
				if err != nil {
					t.Fatal(err)
				}
				files[filepath.Join(lib, member)] = path
			}
			vipsMap := strings.Replace(vipsMapFixture, "VIPSEXTRA\n", tt.vipsExtra, 1)
			cppMap := strings.Replace(cppMapFixture, "MEMBERS\n", tt.members, 1)
			if tt.cppMap != nil {
				cppMap = *tt.cppMap
			}
			files[filepath.Join(dir, "vips.map")] = strings.ReplaceAll(vipsMap, "LIB", lib)
			files[filepath.Join(dir, "cpp.map")] = strings.ReplaceAll(cppMap, "LIB", lib)
			writeFiles(t, files)

			out := filepath.Join(dir, "members")
			r := run(t, "check-cpp-members", []string{filepath.Join(dir, "vips.map"), filepath.Join(dir, "cpp.map"), out}, nil)
			printed := slices.Collect(strings.Lines(r.stdout))
			if len(printed) != len(tt.allowed) {
				t.Errorf("printed %q, want one line per %q", printed, tt.allowed)
			}
			for i, part := range tt.allowed {
				if i < len(printed) && !strings.Contains(printed[i], part) {
					t.Errorf("printed %q, want it to hold %q", printed[i], part)
				}
			}
			written, err := os.ReadFile(out) //nolint:gosec // G304: a file under the test's own temporary directory
			if len(tt.want) == 0 {
				if r.code != 0 {
					t.Fatalf("check-cpp-members.sh exited %d:\n%s", r.code, r.stderr)
				}
				want := lib + "/libcgif.a(src_cgif.c.o)\n" + lib + "/libhwy.a(hwy_targets.cc.o)\n"
				if err != nil || string(written) != want {
					t.Errorf("MEMBERS = %q (%v), want %q", written, err, want)
				}
				return
			}
			if r.code != 1 {
				t.Fatalf("check-cpp-members.sh exited %d, want 1 naming %q:\n%s", r.code, tt.want, r.stderr)
			}
			if !errors.Is(err, os.ErrNotExist) {
				t.Errorf("check-cpp-members.sh failed and wrote MEMBERS anyway: %q", written)
			}
			got := r.errorLines()
			if len(got) != len(tt.want) {
				t.Fatalf("ERROR lines = %q, want %d, one per %q", got, len(tt.want), tt.want)
			}
			slices.Sort(got)
			for i, part := range tt.want {
				if !strings.Contains(got[i], part) {
					t.Errorf("ERROR line %q, want it to hold %q", got[i], part)
				}
			}
		})
	}
	if r := run(t, "check-cpp-members", []string{"one", "two"}, nil); r.code != 2 {
		t.Errorf("check-cpp-members.sh with two arguments exited %d, want 2", r.code)
	}
}

// stubPdftohtml stands in for the built pdftohtml. Asked for -v, it prints
// version.txt beside it to stderr, as pdftohtml prints its version. Asked
// to convert, as changedetection.io asks it, `pdftohtml -stdout - -s
// out.pdf -i` with the PDF on stdin, it prints html.txt beside it, and
// only when stdin is a PDF. It fails when the file it would print is
// absent, and on any other call.
const stubPdftohtml = `#!/usr/bin/env bash
set -euo pipefail
here=$(dirname "$0")
if [[ "$*" == -v ]]; then
	cat "${here}/version.txt" >&2
	exit 0
fi
[[ "$*" == "-stdout - -s out.pdf -i" ]] || exit 3
[[ "$(head -c 5)" == %PDF- ]] || exit 4
cat "${here}/html.txt"
`

func TestCheckPoppler(t *testing.T) {
	t.Parallel()
	expected := read(t, filepath.Join("testdata", "poppler", "expected.txt"))
	// html is what pdftohtml prints for the fixture, cut down: a page that
	// holds each line of expected.txt.
	var page strings.Builder
	page.WriteString("<!DOCTYPE html>\n<html>\n<body>\n")
	for line := range strings.Lines(expected) {
		page.WriteString(`<p style="position:absolute" class="ft10"` + strings.TrimSuffix(line, "\n") + "\n")
	}
	page.WriteString("</body>\n</html>\n")
	html := page.String()
	const versionOK = "pdftohtml version 26.11.0\nCopyright 2005-2026 The Poppler Developers - http://poppler.freedesktop.org\n"
	tests := []struct {
		name string
		// version replaces what pdftohtml -v prints, and noVersion makes it
		// fail.
		version   *string
		noVersion bool
		// html replaces what the conversion prints, and noHTML makes it
		// fail.
		html   *string
		noHTML bool
		// noBinary leaves no pdftohtml at all.
		noBinary bool
		// want are the ERROR lines, by a part of each.
		want []string
	}{
		{name: "ok"},
		{name: "no-binary", noBinary: true, want: []string{"is not an executable file"}},
		{name: "another-version", version: new(strings.Replace(versionOK, "26.11.0", "26.10.0", 1)), want: []string{"names no pdftohtml version 26.11.0"}},
		{name: "a-version-with-more", version: new(strings.Replace(versionOK, "26.11.0", "26.11.01", 1)), want: []string{"names no pdftohtml version 26.11.0"}},
		{name: "version-failing", noVersion: true, want: []string{"pdftohtml -v failed"}},
		{name: "conversion-failing", noHTML: true, want: []string{"failed on the fixture"}},
		{
			name: "text-missing", html: new(strings.Replace(html, "Tea 3.50 EUR", "Tea", 1)),
			want: []string{"holds no line >Tea 3.50 EUR &amp; coffee 2.75 EUR</p>"},
		},
		{name: "text-unescaped", html: new(strings.ReplaceAll(html, "&amp;", "&")), want: []string{"holds no line >Tea 3.50 EUR &amp; coffee"}},
		{name: "every-fault", noVersion: true, noHTML: true, want: []string{"pdftohtml -v failed", "failed on the fixture"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			bin := filepath.Join(dir, "out", "pdftohtml")
			files := map[string]string{}
			if !tt.noBinary {
				files[bin] = stubPdftohtml
			}
			if !tt.noVersion {
				files[filepath.Join(dir, "out", "version.txt")] = *cmp.Or(tt.version, new(versionOK))
			}
			if !tt.noHTML {
				files[filepath.Join(dir, "out", "html.txt")] = *cmp.Or(tt.html, new(html))
			}
			writeFiles(t, files)
			if !tt.noBinary {
				if err := os.Chmod(bin, 0o700); err != nil { //nolint:gosec // G302: the test's own stub, run by it
					t.Fatal(err)
				}
			}
			fixture, err := filepath.Abs(filepath.Join("testdata", "poppler", "fixture.pdf"))
			if err != nil {
				t.Fatal(err)
			}
			text, err := filepath.Abs(filepath.Join("testdata", "poppler", "expected.txt"))
			if err != nil {
				t.Fatal(err)
			}

			r := run(t, "check-poppler", []string{bin, "26.11.0", fixture, text}, nil)
			if len(tt.want) == 0 {
				if r.code != 0 {
					t.Fatalf("check-poppler.sh exited %d:\n%s", r.code, r.stderr)
				}
				return
			}
			if r.code != 1 {
				t.Fatalf("check-poppler.sh exited %d, want 1 naming %q:\n%s", r.code, tt.want, r.stderr)
			}
			lines := r.errorLines()
			if len(lines) != len(tt.want) {
				t.Fatalf("check-poppler.sh printed %d ERROR lines, want %d (%q):\n%s", len(lines), len(tt.want), tt.want, r.stderr)
			}
			for i, part := range tt.want {
				if !strings.Contains(lines[i], part) {
					t.Errorf("ERROR line %d is %q, want it to name %q", i+1, lines[i], part)
				}
			}
		})
	}
}

// TestCheckPopplerUsage checks that a wrong call is a usage error, not a
// failed check, and that the fixture's text is not empty, which would
// pass any output.
func TestCheckPopplerUsage(t *testing.T) {
	t.Parallel()
	if r := run(t, "check-poppler", []string{"one", "two", "three"}, nil); r.code != 2 {
		t.Errorf("check-poppler.sh with three arguments exited %d, want 2", r.code)
	}
	empty := filepath.Join(t.TempDir(), "empty.txt")
	writeFiles(t, map[string]string{empty: ""})
	fixture, err := filepath.Abs(filepath.Join("testdata", "poppler", "fixture.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if r := run(t, "check-poppler", []string{"/nonexistent", "26.11.0", fixture, empty}, nil); r.code != 2 {
		t.Errorf("check-poppler.sh with an empty TEXT exited %d, want 2", r.code)
	}
}
