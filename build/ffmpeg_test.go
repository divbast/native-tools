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

// The lists check-ffmpeg asks for, in its order.
var ffmpegLists = []string{"-demuxers", "-decoders", "-encoders", "-muxers", "-protocols", "-filters", "-bsfs"}

// stubFFmpeg stands in for the built ffmpeg: it prints lists<option>.txt
// beside it for the list it is asked for, as `ffmpeg -hide_banner -<list>`
// does, and fails when there is no such file. Asked to write a file whose
// name ends .mka, it writes one, unless no-mka beside it says the build
// has no muxer for that name, or empty-mka that it writes nothing into it.
const stubFFmpeg = `#!/usr/bin/env bash
set -euo pipefail
here=$(dirname "$0")
out="${*: -1}"
if [[ "${out}" == *.mka ]]; then
	[[ ! -e "${here}/no-mka" ]] || exit 1
	if [[ -e "${here}/empty-mka" ]]; then : >"${out}"; else echo matroska >"${out}"; fi
	exit 0
fi
[[ "$1" == -hide_banner && $# -eq 2 ]] || exit 3
cat "${here}/lists$2.txt"
`

// stubFFprobe stands in for the built ffprobe: it prints tls.txt beside it
// for `ffprobe -hide_banner -h protocol=tls`, and fails when there is none.
const stubFFprobe = `#!/usr/bin/env bash
set -euo pipefail
[[ "$*" == "-hide_banner -h protocol=tls" ]] || exit 3
cat "$(dirname "$0")/tls.txt"
`

const (
	tlsTrue  = "tls AVOptions:\n  -tls_verify        <boolean>    ED......... Verify the peer certificate (default true)\n  -verify            <boolean>    ED......... Verify the peer certificate (default true)\n"
	tlsFalse = "tls AVOptions:\n  -tls_verify        <boolean>    ED......... Verify the peer certificate (default false)\n  -verify            <boolean>    ED......... Verify the peer certificate (default false)\n"
	tlsAlias = "tls AVOptions:\n  -verify            <boolean>    ED......... Verify the peer certificate (default true)\n"
)

// listOutput is what the stub prints for a list: a header and one entry.
func listOutput(list string) string {
	return strings.TrimPrefix(list, "-") + ":\n entry-of" + list + "\n"
}

func TestCheckFFmpeg(t *testing.T) {
	t.Parallel()
	var expect strings.Builder
	for _, list := range ffmpegLists {
		expect.WriteString(listOutput(list))
	}
	tests := []struct {
		name string
		// lists replaces what the stub prints for a list; a nil value
		// makes that list's run fail.
		lists map[string]*string
		// expect replaces the .expect, and noExpect leaves none.
		expect   *string
		noExpect bool
		// tls replaces ffprobe's answer, and noTLS makes ffprobe fail.
		tls   *string
		noTLS bool
		// noMKA is a build with no muxer for a .mka file name, and
		// emptyMKA one that writes an empty file under that name.
		noMKA, emptyMKA bool
		// want are the ERROR lines, by a part of each; diff, a line the
		// printed diff must hold.
		want []string
		diff string
	}{
		{name: "ok"},
		{name: "a-component-more", lists: map[string]*string{"-decoders": new(listOutput("-decoders") + " mov_text\n")}, want: []string{"are not"}, diff: "+ mov_text"},
		{name: "a-component-less", lists: map[string]*string{"-muxers": new("muxers:\n")}, want: []string{"are not"}, diff: "- entry-of-muxers"},
		{name: "an-expect-stale", expect: new(expect.String() + "extra\n"), want: []string{"are not"}, diff: "-extra"},
		{name: "a-list-failing", lists: map[string]*string{"-bsfs": nil}, want: []string{"ffmpeg -bsfs failed"}},
		{name: "no-expect", noExpect: true, want: []string{"does not exist"}},
		{name: "tls-unverified", tls: new(tlsFalse), want: []string{"tls_verify does not default to true"}},
		{name: "tls-only-the-alias", tls: new(tlsAlias), want: []string{"tls_verify does not default to true"}},
		{name: "no-matroska-audio", noMKA: true, want: []string{"no muxer for a .mka file"}},
		{name: "an-empty-mka", emptyMKA: true, want: []string{"no muxer for a .mka file"}},
		{name: "ffprobe-failing", noTLS: true, want: []string{"ffprobe -h protocol=tls failed"}},
		{name: "every-fault", noExpect: true, lists: map[string]*string{"-demuxers": nil}, noTLS: true, want: []string{"does not exist", "ffmpeg -demuxers failed", "ffprobe -h protocol=tls failed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			bindir := filepath.Join(dir, "out", "bin")
			write(t, filepath.Join(bindir, "ffmpeg"), stubFFmpeg)
			write(t, filepath.Join(bindir, "ffprobe"), stubFFprobe)
			for _, stub := range []string{"ffmpeg", "ffprobe"} {
				if err := os.Chmod(filepath.Join(bindir, stub), 0o700); err != nil { //nolint:gosec // G302: the test's own stub, run by it
					t.Fatal(err)
				}
			}
			for _, list := range ffmpegLists {
				out, set := tt.lists[list]
				if !set {
					out = new(listOutput(list))
				}
				if out != nil {
					write(t, filepath.Join(bindir, "lists"+list+".txt"), *out)
				}
			}
			if tt.noMKA {
				write(t, filepath.Join(bindir, "no-mka"), "")
			}
			if tt.emptyMKA {
				write(t, filepath.Join(bindir, "empty-mka"), "")
			}
			if !tt.noTLS {
				write(t, filepath.Join(bindir, "tls.txt"), *cmp.Or(tt.tls, new(tlsTrue)))
			}
			expectFile := filepath.Join(dir, "ffmpeg-x.expect")
			if !tt.noExpect {
				write(t, expectFile, *cmp.Or(tt.expect, new(expect.String())))
			}

			r := run(t, "check-ffmpeg", []string{bindir, expectFile}, nil)
			if len(tt.want) == 0 {
				if r.code != 0 {
					t.Fatalf("check-ffmpeg.sh exited %d:\n%s", r.code, r.stderr)
				}
				return
			}
			if r.code != 1 {
				t.Fatalf("check-ffmpeg.sh exited %d, want 1 naming %q:\n%s", r.code, tt.want, r.stderr)
			}
			lines := r.errorLines()
			if len(lines) != len(tt.want) {
				t.Fatalf("check-ffmpeg.sh printed %d ERROR lines, want %d (%q):\n%s", len(lines), len(tt.want), tt.want, r.stderr)
			}
			for i, part := range tt.want {
				if !strings.Contains(lines[i], part) {
					t.Errorf("ERROR line %d is %q, want it to name %q", i+1, lines[i], part)
				}
			}
			if tt.diff != "" && !strings.Contains(r.stderr, "\n"+tt.diff+"\n") {
				t.Errorf("check-ffmpeg.sh printed no diff line %q:\n%s", tt.diff, r.stderr)
			}
		})
	}
}

// TestCheckFFmpegUsage checks that a wrong call is a usage error, not a
// failed check.
func TestCheckFFmpegUsage(t *testing.T) {
	t.Parallel()
	if r := run(t, "check-ffmpeg", []string{"one"}, nil); r.code != 2 {
		t.Errorf("check-ffmpeg.sh with one argument exited %d, want 2", r.code)
	}
}
