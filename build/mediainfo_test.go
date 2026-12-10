// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package build

import (
	"cmp"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// stubMediaInfo stands in for the built mediainfo: asked for --Version, it
// prints version.txt beside it; asked for --Output=JSON on the sample, a
// 1644-byte RIFF file as check-mediainfo writes it, it prints json.txt.
// It fails when the file it would print is absent, and on any other call.
const stubMediaInfo = `#!/usr/bin/env bash
set -euo pipefail
here=$(dirname "$0")
if [[ "$*" == --Version ]]; then
	cat "${here}/version.txt"
	exit 0
fi
[[ $# -eq 2 && "$1" == --Output=JSON ]] || exit 3
[[ "$(head -c 4 "$2")" == RIFF && "$(wc -c <"$2")" -eq 1644 ]] || exit 4
cat "${here}/json.txt"
`

// stubPython stands in for python3 loading the library through ctypes
// and opening the sample: the library check-mediainfo names is, in a test,
// a text file holding the two lines the real one answers, its
// Info_Version and the sample's audio Format. With no such file, it fails
// as ctypes does on a library it cannot load.
const stubPython = `#!/usr/bin/env bash
set -euo pipefail
[[ $# -eq 5 && "$1" == -I && "$2" == -c && -s "$5" ]] || exit 3
lib="$4"
if [[ ! -f "${lib}" ]]; then
	echo "OSError: ${lib}: cannot open shared object file" >&2
	exit 1
fi
cat "${lib}"
`

const (
	bannerOK  = "MediaInfo Command line, \nMediaInfoLib - v26.10\n"
	bannerOld = "MediaInfo Command line, \nMediaInfoLib - v26.05\n"
	libOK     = "MediaInfoLib - v26.10\nPCM\n"
	// jsonOK is what mediainfo --Output=JSON prints for the sample, cut
	// down to the lines check-mediainfo reads.
	jsonOK = "{\n\"media\":{\"@ref\":\"sample.wav\",\"track\":[{\"@type\":\"General\",\"AudioCount\":\"1\",\n\"Format\":\"Wave\",\n\"FileSize\":\"1644\"},{\"@type\":\"Audio\",\"Format\":\"PCM\",\n\"SamplingRate\":\"8000\"}]}\n}\n"
	// jsonNoTrack is a sample mediainfo found no audio track in.
	jsonNoTrack = "{\n\"media\":{\"@ref\":\"sample.wav\",\"track\":[{\"@type\":\"General\",\n\"Format\":\"Wave\"}]}\n}\n"
)

func TestCheckMediaInfo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		// banner replaces what mediainfo --Version prints, and noBanner
		// makes it fail.
		banner   *string
		noBanner bool
		// json replaces what mediainfo --Output=JSON prints, and noJSON
		// makes it fail.
		json   *string
		noJSON bool
		// lib replaces what the library reports, its version and then the
		// sample's audio Format, and noLib leaves no library to load.
		lib   *string
		noLib bool
		// want are the ERROR lines, by a part of each.
		want []string
	}{
		{name: "ok"},
		{name: "program-another-version", banner: new(bannerOld), want: []string{"mediainfo --Version printed"}},
		{name: "program-failing", noBanner: true, want: []string{"mediainfo --Version failed"}},
		{name: "no-library", noLib: true, want: []string{"cannot load"}},
		{name: "json-failing", noJSON: true, want: []string{"mediainfo --Output=JSON failed"}},
		{name: "json-another-format", json: new(strings.ReplaceAll(jsonOK, "Wave", "AIFF")), want: []string{"no Wave"}},
		{name: "json-no-audio-track", json: new(jsonNoTrack), want: []string{"no Audio track"}},
		{name: "json-another-audio-format", json: new(strings.ReplaceAll(jsonOK, "PCM", "ADPCM")), want: []string{"no Audio track"}},
		{name: "library-another-version", lib: new("MediaInfoLib - v26.05\nPCM\n"), want: []string{"reports MediaInfoLib - v26.05"}},
		{name: "library-no-handle", lib: new("\n\n"), want: []string{"reports nothing"}},
		{name: "library-no-audio-format", lib: new("MediaInfoLib - v26.10\n\n"), want: []string{"reads the sample's audio Format as \"\""}},
		{name: "library-another-audio-format", lib: new("MediaInfoLib - v26.10\nAAC\n"), want: []string{"reads the sample's audio Format as \"AAC\""}},
		{name: "every-fault", noBanner: true, noJSON: true, noLib: true, want: []string{"mediainfo --Version failed", "mediainfo --Output=JSON failed", "cannot load"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			bindir := filepath.Join(dir, "out", "bin")
			libdir := filepath.Join(dir, "out", "lib")
			stubs := filepath.Join(dir, "stubs")
			files := map[string]string{
				filepath.Join(bindir, "mediainfo"): stubMediaInfo,
				filepath.Join(stubs, "python3"):    stubPython,
			}
			if !tt.noBanner {
				files[filepath.Join(bindir, "version.txt")] = *cmp.Or(tt.banner, new(bannerOK))
			}
			if !tt.noJSON {
				files[filepath.Join(bindir, "json.txt")] = *cmp.Or(tt.json, new(jsonOK))
			}
			if !tt.noLib {
				files[filepath.Join(libdir, "libmediainfo.so.0")] = *cmp.Or(tt.lib, new(libOK))
			}
			writeFiles(t, files)
			for _, stub := range []string{filepath.Join(bindir, "mediainfo"), filepath.Join(stubs, "python3")} {
				if err := os.Chmod(stub, 0o700); err != nil { //nolint:gosec // G302: the test's own stub, run by it
					t.Fatal(err)
				}
			}

			env := map[string]string{"PATH": stubs + string(os.PathListSeparator) + os.Getenv("PATH")}
			r := run(t, "check-mediainfo", []string{bindir, libdir, "26.10"}, env)
			if len(tt.want) == 0 {
				if r.code != 0 {
					t.Fatalf("check-mediainfo.sh exited %d:\n%s", r.code, r.stderr)
				}
				return
			}
			if r.code != 1 {
				t.Fatalf("check-mediainfo.sh exited %d, want 1 naming %q:\n%s", r.code, tt.want, r.stderr)
			}
			lines := r.errorLines()
			if len(lines) != len(tt.want) {
				t.Fatalf("check-mediainfo.sh printed %d ERROR lines, want %d (%q):\n%s", len(lines), len(tt.want), tt.want, r.stderr)
			}
			for i, part := range tt.want {
				if !strings.Contains(lines[i], part) {
					t.Errorf("ERROR line %d is %q, want it to name %q", i+1, lines[i], part)
				}
			}
		})
	}
}

// TestCheckMediaInfoUsage checks that a wrong call is a usage error, not a
// failed check.
func TestCheckMediaInfoUsage(t *testing.T) {
	t.Parallel()
	if r := run(t, "check-mediainfo", []string{"one", "two"}, nil); r.code != 2 {
		t.Errorf("check-mediainfo.sh with two arguments exited %d, want 2", r.code)
	}
}
