// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package build

import (
	"cmp"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
// for `ffprobe -hide_banner -h protocol=tls`, and fails when there is none;
// and for a list it prints lists<option>.txt beside it, as ffmpeg's stub
// does, since ffprobe answers the same list options.
const stubFFprobe = `#!/usr/bin/env bash
set -euo pipefail
here=$(dirname "$0")
if [[ "$*" == "-hide_banner -h protocol=tls" ]]; then
	cat "${here}/tls.txt"
	exit 0
fi
[[ "$1" == -hide_banner && $# -eq 2 ]] || exit 3
cat "${here}/lists$2.txt"
`

const (
	tlsTrue  = "tls AVOptions:\n  -tls_verify        <boolean>    ED......... Verify the peer certificate (default true)\n  -verify            <boolean>    ED......... Verify the peer certificate (default true)\n"
	tlsFalse = "tls AVOptions:\n  -tls_verify        <boolean>    ED......... Verify the peer certificate (default false)\n  -verify            <boolean>    ED......... Verify the peer certificate (default false)\n"
	tlsAlias = "tls AVOptions:\n  -verify            <boolean>    ED......... Verify the peer certificate (default true)\n"
)

// listOutput is what the stub prints for a list: a header and one entry,
// and for the protocols tls too, which ffmpeg -protocols prints indented
// under Input: and Output:, as it prints every protocol.
func listOutput(list string) string {
	out := strings.TrimPrefix(list, "-") + ":\n entry-of" + list + "\n"
	if list == "-protocols" {
		out += "  tls\n"
	}
	return out
}

// noTLS is the protocols list of a build without tls.
const noTLS = "protocols:\n entry-of-protocols\n  tlsx\n"

func TestCheckFFmpeg(t *testing.T) {
	t.Parallel()
	var expect, expectNoTLS strings.Builder
	for _, list := range ffmpegLists {
		expect.WriteString(listOutput(list))
		if list == "-protocols" {
			expectNoTLS.WriteString(noTLS)
		} else {
			expectNoTLS.WriteString(listOutput(list))
		}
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
		// noFFmpeg is a BINDIR with ffprobe alone in it.
		noFFmpeg bool
		// args replace the arguments after BINDIR and EXPECT, mka by
		// default, as ffmpeg-bazarr's stage passes it.
		args []string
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
		// A build without tls has no TLS to verify, and ffprobe is not
		// asked; one whose app writes no .mka is not held to one.
		{name: "no-tls-built", lists: map[string]*string{"-protocols": new(noTLS)}, expect: new(expectNoTLS.String()), tls: new(tlsFalse)},
		{name: "no-tls-built-no-ffprobe-answer", lists: map[string]*string{"-protocols": new(noTLS)}, expect: new(expectNoTLS.String()), noTLS: true},
		{name: "no-mka-asked", args: []string{}, noMKA: true},
		{name: "no-mka-asked-tls-unverified", args: []string{}, noMKA: true, tls: new(tlsFalse), want: []string{"tls_verify does not default to true"}},
		// ffprobe alone, as ffmpeg-servarr's stage builds it: the lists
		// are ffprobe's, no .mka is asked for, and no ffmpeg may be
		// beside it.
		{name: "ffprobe-alone", args: []string{"ffprobe"}, noFFmpeg: true, noMKA: true},
		{name: "ffprobe-alone-with-ffmpeg", args: []string{"ffprobe"}, want: []string{"holds ffmpeg"}},
		{name: "ffprobe-alone-a-component-more", args: []string{"ffprobe"}, noFFmpeg: true, lists: map[string]*string{"-decoders": new(listOutput("-decoders") + " hevc\n")}, want: []string{"ffprobe's lists, diffed above, are not"}, diff: "+ hevc"},
		{name: "ffprobe-alone-a-component-less", args: []string{"ffprobe"}, noFFmpeg: true, lists: map[string]*string{"-decoders": new("decoders:\n")}, want: []string{"ffprobe's lists, diffed above, are not"}, diff: "- entry-of-decoders"},
		{name: "ffprobe-alone-a-list-failing", args: []string{"ffprobe"}, noFFmpeg: true, lists: map[string]*string{"-bsfs": nil}, want: []string{"ffprobe -bsfs failed"}},
		{name: "ffprobe-alone-tls-unverified", args: []string{"ffprobe"}, noFFmpeg: true, tls: new(tlsFalse), want: []string{"tls_verify does not default to true"}},
		{name: "ffprobe-alone-no-tls-built", args: []string{"ffprobe"}, noFFmpeg: true, lists: map[string]*string{"-protocols": new(noTLS)}, expect: new(expectNoTLS.String()), noTLS: true},
		{name: "every-fault", noExpect: true, lists: map[string]*string{"-demuxers": nil}, noTLS: true, want: []string{"does not exist", "ffmpeg -demuxers failed", "ffprobe -h protocol=tls failed"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			bindir := filepath.Join(dir, "out", "bin")
			stubs := []string{"ffprobe"}
			files := map[string]string{filepath.Join(bindir, "ffprobe"): stubFFprobe}
			if !tt.noFFmpeg {
				stubs = append(stubs, "ffmpeg")
				files[filepath.Join(bindir, "ffmpeg")] = stubFFmpeg
			}
			for _, list := range ffmpegLists {
				out, set := tt.lists[list]
				if !set {
					out = new(listOutput(list))
				}
				if out != nil {
					files[filepath.Join(bindir, "lists"+list+".txt")] = *out
				}
			}
			if tt.noMKA {
				files[filepath.Join(bindir, "no-mka")] = ""
			}
			if tt.emptyMKA {
				files[filepath.Join(bindir, "empty-mka")] = ""
			}
			if !tt.noTLS {
				files[filepath.Join(bindir, "tls.txt")] = *cmp.Or(tt.tls, new(tlsTrue))
			}
			expectFile := filepath.Join(dir, "ffmpeg-x.expect")
			if !tt.noExpect {
				files[expectFile] = *cmp.Or(tt.expect, new(expect.String()))
			}
			writeFiles(t, files)
			for _, stub := range stubs {
				if err := os.Chmod(filepath.Join(bindir, stub), 0o700); err != nil { //nolint:gosec // G302: the test's own stub, run by it
					t.Fatal(err)
				}
			}

			args := []string{"mka"}
			if tt.args != nil {
				args = tt.args
			}
			r := run(t, "check-ffmpeg", append([]string{bindir, expectFile}, args...), nil)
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
// failed check: too few or too many arguments, and a third that is not
// mka or ffprobe.
func TestCheckFFmpegUsage(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"one argument":    {"one"},
		"four arguments":  {"one", "two", "mka", "four"},
		"a third not mka": {"one", "two", "mkv"},
		"ffprobe and mka": {"one", "two", "ffprobe", "mka"},
		"ffmpeg":          {"one", "two", "ffmpeg"},
	} {
		if r := run(t, "check-ffmpeg", args, nil); r.code != 2 {
			t.Errorf("check-ffmpeg.sh with %s exited %d, want 2", name, r.code)
		}
	}
}

// stubConfigure stands in for FFmpeg's configure in the source directory:
// it writes each argument it was given on a line of configure.args, then
// prints a WARNING line if warn is beside it, and the License: line of the
// licence in licence, as configure prints both; and fails if fail is
// beside it.
const stubConfigure = `#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$@" >configure.args
[[ ! -e fail ]] || exit 1
echo "install prefix            /usr/local"
[[ ! -e warn ]] || echo "WARNING: Option --enable-decoder=nosuch did not match anything"
echo "License: $(cat licence)"
`

// stubMake stands in for make on PATH: it fails if make-fails is in the
// working directory, and otherwise writes ffmpeg and ffprobe there, each
// printing the banner its file of that name beside them holds, as
// -hide_banner -version prints it first.
const stubMake = `#!/usr/bin/env bash
set -euo pipefail
[[ ! -e make-fails ]] || exit 2
for program in ffmpeg ffprobe; do
	printf '#!/usr/bin/env bash\ncat %q\necho more\n' "$(pwd)/${program}.banner" >"${program}"
	chmod 0755 "${program}"
done
`

// buildFFmpegEnv is every input build-ffmpeg reads, for an arm64 build of
// FFmpeg 9.1, each list of two names but the protocols, of one.
func buildFFmpegEnv() map[string]string {
	return map[string]string{
		"TARGETARCH":              "arm64",
		"FFMPEG_VERSION":          "n9.1",
		"FFMPEG_ENABLE_DEMUXERS":  "mov,ogg",
		"FFMPEG_ENABLE_DECODERS":  "aac,opus",
		"FFMPEG_ENABLE_ENCODERS":  "flac,libopus",
		"FFMPEG_ENABLE_MUXERS":    "ogg,mp4",
		"FFMPEG_ENABLE_PARSERS":   "aac,opus",
		"FFMPEG_ENABLE_BSFS":      "aac_adtstoasc,null",
		"FFMPEG_ENABLE_FILTERS":   "aresample,scale",
		"FFMPEG_ENABLE_PROTOCOLS": "file",
	}
}

// The configure arguments build-ffmpeg passes for buildFFmpegEnv's arm64
// build and the switches --enable-libopus --disable-network: the fixed
// ones, the stage's, each name of each list on its own, then the
// hardening.
var buildFFmpegArgs = []string{
	"--disable-everything", "--disable-autodetect", "--disable-avdevice",
	"--disable-programs", "--enable-ffmpeg", "--enable-ffprobe", "--disable-doc", "--disable-debug",
	"--enable-static", "--disable-shared",
	"--enable-libopus", "--disable-network",
	"--enable-demuxer=mov", "--enable-demuxer=ogg", "--enable-decoder=aac", "--enable-decoder=opus",
	"--enable-encoder=flac", "--enable-encoder=libopus", "--enable-muxer=ogg", "--enable-muxer=mp4",
	"--enable-parser=aac", "--enable-parser=opus", "--enable-bsf=aac_adtstoasc", "--enable-bsf=null",
	"--enable-filter=aresample", "--enable-filter=scale", "--enable-protocol=file",
	"--toolchain=hardened", "--extra-cflags=-U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3",
}

// The configure arguments for the same build of ffprobe alone, with no
// encoder, muxer or filter list.
var buildFFprobeArgs = []string{
	"--disable-everything", "--disable-autodetect", "--disable-avdevice",
	"--disable-programs", "--enable-ffprobe", "--disable-doc", "--disable-debug",
	"--enable-static", "--disable-shared",
	"--enable-libopus", "--disable-network",
	"--enable-demuxer=mov", "--enable-demuxer=ogg", "--enable-decoder=aac", "--enable-decoder=opus",
	"--enable-parser=aac", "--enable-parser=opus", "--enable-bsf=aac_adtstoasc", "--enable-bsf=null",
	"--enable-protocol=file",
	"--toolchain=hardened", "--extra-cflags=-U_FORTIFY_SOURCE -D_FORTIFY_SOURCE=3",
}

// ffprobeAlone is buildFFmpegEnv's inputs for ffprobe alone: PROGRAMS set,
// and the lists ffprobe never runs unset; then each of more.
func ffprobeAlone(more map[string]string) map[string]string {
	env := map[string]string{"PROGRAMS": "ffprobe", "FFMPEG_ENABLE_ENCODERS": "", "FFMPEG_ENABLE_MUXERS": "", "FFMPEG_ENABLE_FILTERS": ""}
	maps.Copy(env, more)
	return env
}

// buildFFmpegCase is one run of build-ffmpeg against the stubs.
type buildFFmpegCase struct {
	name string
	// env replaces inputs of buildFFmpegEnv; an empty value unsets it.
	env map[string]string
	// licence is what configure reports, LGPL version 2.1 or later
	// unless set.
	licence string
	// warn, configureFails and makeFails are a configure that warns or
	// fails, and a make that fails.
	warn, configureFails, makeFails bool
	// banners replace what a program prints first for -version.
	banners map[string]string
	// want is a part of the ERROR line the script must print, and
	// exitOnly a failure that prints none of its own: configure's and
	// make's, which print their own.
	want     string
	exitOnly bool
	// args are the configure arguments it must pass, and spdx and
	// copying the licence it must write and ship.
	args          []string
	spdx, copying string
	// programs are what it must install in bin, ffmpeg and ffprobe
	// unless set; no other may be there.
	programs []string
}

func TestBuildFFmpeg(t *testing.T) {
	t.Parallel()
	const (
		ffmpegBanner  = "ffmpeg version 9.1 Copyright (c) 2000-2026 the FFmpeg developers\n"
		ffprobeBanner = "ffprobe version 9.1 Copyright (c) 2007-2026 the FFmpeg developers\n"
	)

	// A list left empty or unset, for each family in turn.
	families := []string{"demuxer", "decoder", "encoder", "muxer", "parser", "bsf", "filter", "protocol"}
	empty := make([]buildFFmpegCase, 0, 2*len(families))
	for _, family := range families {
		list := "FFMPEG_ENABLE_" + strings.ToUpper(family) + "S"
		empty = append(empty, buildFFmpegCase{name: "no-" + family, env: map[string]string{list: ""}, want: "the variant enables no " + family + ": " + list})
		// ffprobe alone refuses a list of a family it never runs, and
		// an empty list of any other.
		alone := buildFFmpegCase{name: "ffprobe-alone-no-" + family, env: ffprobeAlone(map[string]string{list: ""}), want: "the variant enables no " + family + ": " + list}
		if family == "encoder" || family == "muxer" || family == "filter" {
			alone = buildFFmpegCase{name: "ffprobe-alone-a-" + family, env: ffprobeAlone(map[string]string{list: "x"}), want: "ffprobe alone runs no " + family + ": " + list + ` must be empty or unset, not "x"`}
		}
		empty = append(empty, alone)
	}
	tests := slices.Concat([]buildFFmpegCase{
		{name: "lgpl", args: buildFFmpegArgs, spdx: "LGPL-2.1-or-later", copying: "COPYING.LGPLv2.1"},
		{name: "amd64", env: map[string]string{"TARGETARCH": "amd64"}, args: append(slices.Clone(buildFFmpegArgs), "--disable-x86asm"), spdx: "LGPL-2.1-or-later", copying: "COPYING.LGPLv2.1"},
		{name: "gpl3", licence: "GPL version 3 or later", spdx: "GPL-3.0-or-later", copying: "COPYING.GPLv3"},
		{name: "gpl2", licence: "GPL version 2 or later", spdx: "GPL-2.0-or-later", copying: "COPYING.GPLv2"},
		{name: "lgpl3", licence: "LGPL version 3 or later", spdx: "LGPL-3.0-or-later", copying: "COPYING.LGPLv3"},
		{name: "a-licence-unshipped", licence: "nonfree and unredistributable", want: `the licence "nonfree and unredistributable"`},
		{name: "no-arch", env: map[string]string{"TARGETARCH": ""}, want: "no FFmpeg build for TARGETARCH"},
		{name: "another-arch", env: map[string]string{"TARGETARCH": "riscv64"}, want: `no FFmpeg build for TARGETARCH "riscv64"`},
		{name: "no-version", env: map[string]string{"FFMPEG_VERSION": ""}, want: "FFMPEG_VERSION"},
		{name: "a-version-not-a-release", env: map[string]string{"FFMPEG_VERSION": "n9.1-dev"}, want: `FFMPEG_VERSION is "n9.1-dev"`},
		{name: "configure-warns", warn: true, want: "configure warned"},
		{name: "configure-fails", configureFails: true, exitOnly: true},
		{name: "make-fails", makeFails: true, exitOnly: true},
		{name: "ffmpeg-another-release", banners: map[string]string{"ffmpeg": "ffmpeg version 9.0.3 Copyright (c) 2000-2026 the FFmpeg developers\n"}, want: `ffmpeg -version prints "ffmpeg version 9.0.3`},
		{name: "ffmpeg-a-longer-release", banners: map[string]string{"ffmpeg": "ffmpeg version 9.10 Copyright (c) 2000-2026 the FFmpeg developers\n"}, want: "ffmpeg -version prints"},
		{name: "ffprobe-another-release", banners: map[string]string{"ffprobe": "ffprobe version 9.2 Copyright (c) 2007-2026 the FFmpeg developers\n"}, want: "ffprobe -version prints"},
		{name: "ffprobe-as-ffmpeg", banners: map[string]string{"ffprobe": ffmpegBanner}, want: "ffprobe -version prints"},
		{name: "ffprobe-another-start-year", banners: map[string]string{"ffprobe": "ffprobe version 9.1 Copyright (c) 2000-2026 the FFmpeg developers\n"}, want: "ffprobe -version prints"},
		// ffprobe alone: no --enable-ffmpeg, only ffprobe installed, and
		// only its banner read, so ffmpeg's, which make never writes for
		// it, cannot fail it.
		{name: "ffprobe-alone", env: ffprobeAlone(nil), args: buildFFprobeArgs, spdx: "LGPL-2.1-or-later", copying: "COPYING.LGPLv2.1", programs: []string{"ffprobe"}},
		{name: "ffprobe-alone-amd64", env: ffprobeAlone(map[string]string{"TARGETARCH": "amd64"}), args: append(slices.Clone(buildFFprobeArgs), "--disable-x86asm"), spdx: "LGPL-2.1-or-later", copying: "COPYING.LGPLv2.1", programs: []string{"ffprobe"}},
		{name: "ffprobe-alone-ffmpeg-unread", env: ffprobeAlone(nil), banners: map[string]string{"ffmpeg": "ffmpeg version 9.0.3 Copyright (c) 2000-2026 the FFmpeg developers\n"}, spdx: "LGPL-2.1-or-later", copying: "COPYING.LGPLv2.1", programs: []string{"ffprobe"}},
		{name: "ffprobe-alone-another-release", env: ffprobeAlone(nil), banners: map[string]string{"ffprobe": "ffprobe version 9.2 Copyright (c) 2007-2026 the FFmpeg developers\n"}, want: "ffprobe -version prints"},
		{name: "programs-another", env: map[string]string{"PROGRAMS": "ffmpeg"}, want: `PROGRAMS is "ffmpeg", not "ffmpeg ffprobe" or ffprobe`},
		{name: "programs-reordered", env: map[string]string{"PROGRAMS": "ffprobe ffmpeg"}, want: `PROGRAMS is "ffprobe ffmpeg"`},
	}, empty)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			src := filepath.Join(dir, "src")
			bin := filepath.Join(dir, "bin")
			files := map[string]string{
				filepath.Join(src, "configure"):      stubConfigure,
				filepath.Join(bin, "make"):           stubMake,
				filepath.Join(src, "licence"):        cmp.Or(tt.licence, "LGPL version 2.1 or later") + "\n",
				filepath.Join(src, "ffmpeg.banner"):  cmp.Or(tt.banners["ffmpeg"], ffmpegBanner),
				filepath.Join(src, "ffprobe.banner"): cmp.Or(tt.banners["ffprobe"], ffprobeBanner),
			}
			for _, notice := range []string{"LICENSE.md", "COPYING.GPLv2", "COPYING.GPLv3", "COPYING.LGPLv2.1", "COPYING.LGPLv3"} {
				files[filepath.Join(src, notice)] = notice + "\n"
			}
			for flag, file := range map[bool]string{tt.warn: "warn", tt.configureFails: "fail", tt.makeFails: "make-fails"} {
				if flag {
					files[filepath.Join(src, file)] = ""
				}
			}
			writeFiles(t, files)
			for _, stub := range []string{filepath.Join(src, "configure"), filepath.Join(bin, "make")} {
				if err := os.Chmod(stub, 0o700); err != nil { //nolint:gosec // G302: the test's own stub, run by it
					t.Fatal(err)
				}
			}
			out := filepath.Join(dir, "out")
			spdx := filepath.Join(dir, "spdx")
			env := buildFFmpegEnv()
			maps.Copy(env, tt.env)
			script, err := filepath.Abs("build-ffmpeg.sh")
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), script, "--enable-libopus", "--disable-network") //nolint:gosec // G204: this package's own script
			cmd.Dir = src
			cmd.Env = []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "OUT=" + out, "SPDX=" + spdx}
			for name, value := range env {
				if value != "" {
					cmd.Env = append(cmd.Env, name+"="+value)
				}
			}
			var stderr strings.Builder
			cmd.Stderr = &stderr
			runErr := cmd.Run()
			r := result{code: cmd.ProcessState.ExitCode(), stderr: stderr.String()}
			if runErr != nil {
				if _, ok := errors.AsType[*exec.ExitError](runErr); !ok {
					t.Fatal(runErr)
				}
			}

			if tt.want != "" || tt.exitOnly {
				if r.code == 0 {
					t.Fatalf("build-ffmpeg.sh passed, want a failure naming %q", tt.want)
				}
				lines := r.errorLines()
				switch {
				case tt.exitOnly && len(lines) != 0:
					t.Errorf("build-ffmpeg.sh printed %q, want only the failing tool's own output", lines)
				case !tt.exitOnly && (len(lines) != 1 || !strings.Contains(lines[0], tt.want)):
					t.Errorf("build-ffmpeg.sh printed the ERROR lines %q, want one naming %q:\n%s", lines, tt.want, r.stderr)
				}
				if _, err := os.Stat(spdx); err == nil {
					t.Error("build-ffmpeg.sh failed and still wrote the licence")
				}
				return
			}
			if r.code != 0 {
				t.Fatalf("build-ffmpeg.sh exited %d:\n%s", r.code, r.stderr)
			}
			if tt.args != nil {
				got := strings.Split(strings.TrimSuffix(read(t, filepath.Join(src, "configure.args")), "\n"), "\n")
				if !slices.Equal(got, tt.args) {
					t.Errorf("configure was given\n\t%q\nnot\n\t%q", got, tt.args)
				}
			}
			if got := read(t, spdx); got != tt.spdx+"\n" {
				t.Errorf("the licence written is %q, want %q", got, tt.spdx)
			}
			for _, file := range []string{"doc/ffmpeg/LICENSE.md", "doc/ffmpeg/" + tt.copying} {
				if _, err := os.Stat(filepath.Join(out, file)); err != nil {
					t.Errorf("build-ffmpeg.sh installed no %s: %v", file, err)
				}
			}
			var bins []string
			if entries, err := os.ReadDir(filepath.Join(out, "bin")); err == nil {
				for _, entry := range entries {
					bins = append(bins, entry.Name())
				}
			}
			want := tt.programs
			if want == nil {
				want = []string{"ffmpeg", "ffprobe"}
			}
			if !slices.Equal(bins, want) {
				t.Errorf("build-ffmpeg.sh installed %q in bin, want %q", bins, want)
			}
			if entries, err := os.ReadDir(filepath.Join(out, "doc", "ffmpeg")); err != nil || len(entries) != 2 {
				t.Errorf("doc/ffmpeg holds %d files, want LICENSE.md and %s alone (%v)", len(entries), tt.copying, err)
			}
		})
	}
}
