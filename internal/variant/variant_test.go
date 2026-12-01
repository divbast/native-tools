// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package variant_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/divbast/native-tools/internal/variant"
)

// inputs are what a Containerfile says of its build arguments: every ARG
// it declares, and those it gives a default, its pins, which no variant may
// set: the toolchain and a tool's pinned source. A variant may set only the
// others, which a stage declares and so reads. HTTP_PROXY and
// BUILDKIT_SYNTAX are declared here only to show a variant cannot set
// them even then.
var inputs = variant.Inputs{
	Declared: []string{
		"BUILDKIT_SYNTAX", "FFMPEG_COMMIT", "FFMPEG_ENABLE_DECODERS", "FFMPEG_ENABLE_FILTERS",
		"FFMPEG_EXTRA", "FFMPEG_NOTE", "FFMPEG_VERSION", "FFMPEG_X", "HTTP_PROXY", "PACKAGE", "TAG",
		"TOOLCHAIN_IMAGE",
	},
	Pinned: []string{"FFMPEG_COMMIT", "FFMPEG_VERSION", "TOOLCHAIN_IMAGE"},
}

// good is a variant file shaped as FFmpeg's for Bazarr is: its lists of
// what to enable, a value left empty and one with spaces.
const good = "# FFmpeg for Bazarr\n" +
	"PACKAGE=ffmpeg\n" +
	"TAG=bazarr\n" +
	"TARGET=ffmpeg-carrier\n" +
	"\n" +
	"# What it decodes\n" +
	"FFMPEG_ENABLE_DECODERS=ass,srt,mov_text\n" +
	"FFMPEG_ENABLE_FILTERS=aresample,atrim\n" +
	"FFMPEG_EXTRA=\n" +
	"FFMPEG_NOTE=a value with spaces"

func TestParse(t *testing.T) {
	t.Parallel()
	got, err := variant.Parse("variants/ffmpeg-bazarr.env", "ffmpeg-bazarr", []byte(good), inputs)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "ffmpeg-bazarr" || got.Package != "ffmpeg" || got.Tag != "bazarr" || got.Target != "ffmpeg-carrier" {
		t.Errorf("Parse() = %+v, want ffmpeg-bazarr, ffmpeg, bazarr, ffmpeg-carrier", got)
	}
	want := []string{
		"PACKAGE=ffmpeg",
		"TAG=bazarr",
		"FFMPEG_ENABLE_DECODERS=ass,srt,mov_text",
		"FFMPEG_ENABLE_FILTERS=aresample,atrim",
		"FFMPEG_EXTRA=",
		"FFMPEG_NOTE=a value with spaces",
	}
	if args := got.BuildArgs(); !slices.Equal(args, want) {
		t.Errorf("BuildArgs() = %q, want %q", args, want)
	}
}

func TestParseRefuses(t *testing.T) {
	t.Parallel()
	const head = "PACKAGE=ffmpeg\nTAG=bazarr\nTARGET=ffmpeg-carrier\n"
	tests := []struct {
		name string
		// variant is the file's name, ffmpeg-bazarr when empty.
		variant string
		data    string
		// want are the substrings the error must hold, each naming the
		// line or key at fault.
		want   []string
		wantIs error
	}{
		{name: "not-key-value", data: head + "FFMPEG_ENABLE\n", want: []string{":4:"}, wantIs: variant.ErrMalformed},
		{name: "no-key", data: head + "=x\n", want: []string{":4:"}, wantIs: variant.ErrMalformed},
		{name: "quoted", data: head + "FFMPEG_X=\"a\"\n", want: []string{":4: FFMPEG_X"}, wantIs: variant.ErrQuote},
		{name: "padded-key", data: head + "FFMPEG_X =a\n", want: []string{":4: FFMPEG_X"}, wantIs: variant.ErrPadding},
		{name: "padded-value", data: head + "FFMPEG_X= a\n", want: []string{":4: FFMPEG_X"}, wantIs: variant.ErrPadding},
		{name: "trailing-comment", data: head + "FFMPEG_X=a # why\n", want: []string{":4: FFMPEG_X"}, wantIs: variant.ErrComment},
		{name: "lower-case-key", data: head + "ffmpeg_x=a\n", want: []string{":4: ffmpeg_x"}, wantIs: variant.ErrKey},
		{name: "duplicate", data: head + "FFMPEG_X=a\nFFMPEG_X=b\n", want: []string{":5: FFMPEG_X", "line 4"}, wantIs: variant.ErrDuplicate},
		{name: "package-twice", data: head + "PACKAGE=ffmpeg\n", want: []string{":4: PACKAGE"}, wantIs: variant.ErrDuplicate},
		{name: "pin", data: head + "FFMPEG_COMMIT=0123456789abcdef0123456789abcdef01234567\n", want: []string{":4: FFMPEG_COMMIT"}, wantIs: variant.ErrPin},
		{name: "recipe", data: head + "RECIPE_SHA256=00\n", want: []string{":4: RECIPE_SHA256"}, wantIs: variant.ErrReserved},
		{name: "targetarch", data: head + "TARGETARCH=arm64\n", want: []string{":4: TARGETARCH"}, wantIs: variant.ErrReserved},
		{name: "source-date", data: head + "SOURCE_DATE_EPOCH=0\n", want: []string{":4: SOURCE_DATE_EPOCH"}, wantIs: variant.ErrReserved},
		// BuildKit's own arguments, which no stage need declare: another
		// frontend, the Containerfile's checks turned off, a proxy every RUN
		// would see. Refused even where a stage declares one.
		{name: "frontend", data: head + "BUILDKIT_SYNTAX=docker/dockerfile:1\n", want: []string{":4: BUILDKIT_SYNTAX"}, wantIs: variant.ErrReserved},
		{name: "checks-off", data: head + "BUILDKIT_DOCKERFILE_CHECK=skip=all\n", want: []string{":4: BUILDKIT_DOCKERFILE_CHECK"}, wantIs: variant.ErrReserved},
		{name: "proxy", data: head + "HTTP_PROXY=http://proxy.example:3128\n", want: []string{":4: HTTP_PROXY"}, wantIs: variant.ErrReserved},
		{name: "no-proxy", data: head + "NO_PROXY=example.org\n", want: []string{":4: NO_PROXY"}, wantIs: variant.ErrReserved},
		{name: "lower-case-proxy", data: head + "https_proxy=http://proxy.example:3128\n", want: []string{":4: https_proxy"}, wantIs: variant.ErrReserved},
		// A key no stage declares reaches no stage, as a misspelling would.
		{name: "undeclared", data: head + "FFMPEG_ENABLE_DECODER=ass\n", want: []string{":4: FFMPEG_ENABLE_DECODER"}, wantIs: variant.ErrUndeclared},
		{name: "no-package", data: "TAG=bazarr\nTARGET=ffmpeg-carrier\n", want: []string{": PACKAGE"}, wantIs: variant.ErrMissing},
		{name: "no-tag", data: "PACKAGE=ffmpeg\nTARGET=ffmpeg-carrier\n", want: []string{": TAG"}, wantIs: variant.ErrMissing},
		{name: "no-target", data: "PACKAGE=ffmpeg\nTAG=bazarr\n", want: []string{": TARGET"}, wantIs: variant.ErrMissing},
		// Only the packages this repository publishes, so a new one is a
		// change to internal/variant, never a file alone.
		{name: "package-unknown", variant: "sabnzbd-latest", data: "PACKAGE=sabnzbd\nTAG=latest\nTARGET=sabnzbd-carrier\n", want: []string{":1: PACKAGE"}, wantIs: variant.ErrValue},
		{name: "package-hyphen", variant: "ff-mpeg-bazarr", data: "PACKAGE=ff-mpeg\nTAG=bazarr\nTARGET=ffmpeg-carrier\n", want: []string{":1: PACKAGE"}, wantIs: variant.ErrValue},
		{name: "tag-upper", variant: "ffmpeg-Bazarr", data: "PACKAGE=ffmpeg\nTAG=Bazarr\nTARGET=ffmpeg-carrier\n", want: []string{":2: TAG"}, wantIs: variant.ErrValue},
		{name: "tag-staging", variant: "ffmpeg-bazarr-staging", data: "PACKAGE=ffmpeg\nTAG=bazarr-staging\nTARGET=ffmpeg-carrier\n", want: []string{":2: TAG"}, wantIs: variant.ErrValue},
		{name: "tag-arch", variant: "ffmpeg-x-arm64", data: "PACKAGE=ffmpeg\nTAG=x-arm64\nTARGET=ffmpeg-carrier\n", want: []string{":2: TAG"}, wantIs: variant.ErrValue},
		{name: "target-not-carrier", data: "PACKAGE=ffmpeg\nTAG=bazarr\nTARGET=ffmpeg\n", want: []string{":3: TARGET"}, wantIs: variant.ErrValue},
		{name: "file-another-variant", variant: "ffmpeg-lidarr", data: head, want: []string{"ffmpeg-bazarr"}, wantIs: variant.ErrName},
		{
			name: "every-fault", data: "PACKAGE=ffmpeg\nTAG=bazarr\nFFMPEG_VERSION=n9.1\nx\n",
			want: []string{"FFMPEG_VERSION", ":4:", ": TARGET"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			name := tt.variant
			if name == "" {
				name = "ffmpeg-bazarr"
			}
			file := "variants/" + name + ".env"
			got, err := variant.Parse(file, name, []byte(tt.data), inputs)
			if err == nil {
				t.Fatalf("Parse() = %+v, want an error", got)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), file+want) && !strings.Contains(err.Error(), want) {
					t.Errorf("Parse() error = %q, want it to hold %q", err, want)
				}
			}
			if tt.wantIs != nil && !errors.Is(err, tt.wantIs) {
				t.Errorf("Parse() error = %v, want one wrapping %v", err, tt.wantIs)
			}
			if !reflectZero(&got) {
				t.Errorf("Parse() = %+v with its error, want the zero Variant", got)
			}
		})
	}
}

// TestPackagesLibvips accepts libvips as a package, and refuses a name
// that only starts like it, with the message any unknown package gets.
func TestPackagesLibvips(t *testing.T) {
	t.Parallel()
	got, err := variant.Parse("variants/libvips-seerr.env", "libvips-seerr", []byte("PACKAGE=libvips\nTAG=seerr\nTARGET=libvips-carrier\n"), inputs)
	if err != nil {
		t.Fatalf("Parse(PACKAGE=libvips) error = %v, want none", err)
	}
	if got.Package != "libvips" || got.Tag != "seerr" {
		t.Errorf("Parse(PACKAGE=libvips) = %+v, want package libvips, tag seerr", got)
	}
	_, err = variant.Parse("variants/libvipsx-seerr.env", "libvipsx-seerr", []byte("PACKAGE=libvipsx\nTAG=seerr\nTARGET=libvips-carrier\n"), inputs)
	if !errors.Is(err, variant.ErrValue) || !strings.Contains(err.Error(), "variants/libvipsx-seerr.env:1: PACKAGE") {
		t.Errorf("Parse(PACKAGE=libvipsx) error = %v, want ErrValue naming :1: PACKAGE", err)
	}
}

// TestPackagesPoppler accepts poppler as a package, and refuses a name that
// only starts like it, with the message any unknown package gets.
func TestPackagesPoppler(t *testing.T) {
	t.Parallel()
	got, err := variant.Parse("variants/poppler-changedetection.env", "poppler-changedetection", []byte("PACKAGE=poppler\nTAG=changedetection\nTARGET=poppler-carrier\n"), inputs)
	if err != nil {
		t.Fatalf("Parse(PACKAGE=poppler) error = %v, want none", err)
	}
	if got.Package != "poppler" || got.Tag != "changedetection" {
		t.Errorf("Parse(PACKAGE=poppler) = %+v, want package poppler, tag changedetection", got)
	}
	_, err = variant.Parse("variants/popplerx-changedetection.env", "popplerx-changedetection", []byte("PACKAGE=popplerx\nTAG=changedetection\nTARGET=poppler-carrier\n"), inputs)
	if !errors.Is(err, variant.ErrValue) || !strings.Contains(err.Error(), "variants/popplerx-changedetection.env:1: PACKAGE") {
		t.Errorf("Parse(PACKAGE=popplerx) error = %v, want ErrValue naming :1: PACKAGE", err)
	}
}

func reflectZero(v *variant.Variant) bool {
	return v.Name == "" && v.Package == "" && v.Tag == "" && v.Target == "" && len(v.BuildArgs()) == 0
}

func TestLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg-bazarr.env"), []byte(good), 0o600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })

	if v, err := variant.Load(root, "ffmpeg-bazarr", inputs); err != nil || v.Target != "ffmpeg-carrier" {
		t.Errorf("Load(ffmpeg-bazarr) = %+v, %v", v, err)
	}
	if _, err := variant.Load(root, "unrar-default", inputs); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Load(unrar-default) error = %v, want fs.ErrNotExist", err)
	}
	for _, name := range []string{"../ffmpeg-bazarr", "ffmpeg", "FFmpeg-bazarr", ""} {
		if _, err := variant.Load(root, name, inputs); !errors.Is(err, variant.ErrName) {
			t.Errorf("Load(%q) error = %v, want ErrName", name, err)
		}
	}
}

func TestReadContainerfile(t *testing.T) {
	t.Parallel()
	const containerfile = "# check=error=true\n" +
		"ARG TOOLCHAIN_IMAGE=dhi.io/python:3.13.18-debian13-dev@sha256:00\n" +
		"ARG RUNTIME_PYTHON313=dhi.io/python:3.13.18-debian13@sha256:00\n" +
		"FROM ${TOOLCHAIN_IMAGE} AS toolchain\n" +
		"ARG TOOLCHAIN_IMAGE\n" +
		"  ARG FFMPEG_VERSION=n9.1\n" +
		"ARG PACKAGE\n" +
		"ARG FFMPEG_ENABLE_DECODERS\n" +
		"arg lower=1\n" +
		"# ARG COMMENTED=1\n" +
		"# ARG COMMENTED_TOO\n"
	got, err := variant.ReadContainerfile([]byte(containerfile))
	if err != nil {
		t.Fatal(err)
	}
	want := variant.Inputs{
		Declared: []string{"FFMPEG_ENABLE_DECODERS", "FFMPEG_VERSION", "PACKAGE", "RUNTIME_PYTHON313", "TOOLCHAIN_IMAGE", "lower"},
		Pinned:   []string{"FFMPEG_VERSION", "RUNTIME_PYTHON313", "TOOLCHAIN_IMAGE", "lower"},
	}
	if !slices.Equal(got.Declared, want.Declared) || !slices.Equal(got.Pinned, want.Pinned) {
		t.Errorf("ReadContainerfile() = %+v, want %+v", got, want)
	}
}

// TestReadContainerfileRefusesTwoNames refuses an ARG line of more than one
// name, whose second name this would not read as declared or pinned: a
// variant could then set a pin.
func TestReadContainerfileRefusesTwoNames(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"ARG A=1 B=2", "ARG A B", "  arg A B=2"} {
		if _, err := variant.ReadContainerfile([]byte("FROM scratch\n" + line + "\n")); err == nil || !strings.Contains(err.Error(), "one name") {
			t.Errorf("ReadContainerfile(%q): error = %v, want one saying one name", line, err)
		}
	}
}

func TestList(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"ffmpeg-bazarr.env":            good,
		"unrar-default.env":            "PACKAGE=unrar\nTAG=default\nTARGET=unrar-carrier\n",
		"ffmpeg-bazarr.expect":         "a variant's expected output, which is not a variant\n",
		"ffmpeg-bazarr.expect.license": "a sidecar, which is not a variant\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := variant.List(dir, inputs)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(got))
	for _, v := range got {
		names = append(names, v.Name+" "+v.Package+" "+v.Tag)
	}
	if want := []string{"ffmpeg-bazarr ffmpeg bazarr", "unrar-default unrar default"}; !slices.Equal(names, want) {
		t.Errorf("List() = %q, want %q", names, want)
	}

	// No directory is no variants, as a checkout with none holds none.
	if got, err := variant.List(filepath.Join(dir, "absent"), inputs); err != nil || len(got) != 0 {
		t.Errorf("List(absent) = %v, %v; want none", got, err)
	}

	// One bad file fails the whole list, naming it.
	if err := os.WriteFile(filepath.Join(dir, "unrar-sabnzbd.env"), []byte("PACKAGE=unrar\nTAG=default\nTARGET=unrar-carrier\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := variant.List(dir, inputs); !errors.Is(err, variant.ErrName) || !strings.Contains(err.Error(), "unrar-sabnzbd.env") {
		t.Errorf("List() with a misnamed file: error = %v, want ErrName naming unrar-sabnzbd.env", err)
	}
}
