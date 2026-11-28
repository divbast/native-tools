// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	variants := filepath.Join(dir, "variants")
	if err := os.Mkdir(variants, 0o750); err != nil {
		t.Fatal(err)
	}
	containerfile := filepath.Join(dir, "Containerfile")
	if err := os.WriteFile(containerfile, []byte("ARG FFMPEG_COMMIT=0123\nFROM scratch AS ffmpeg\nARG FFMPEG_ENABLE_DECODERS\nARG FFMPEG_NOTE\nFROM scratch AS ffmpeg-carrier\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"ffmpeg-bazarr.env": "# comment\n" +
			"PACKAGE=ffmpeg\n" +
			"TAG=bazarr\n" +
			"TARGET=ffmpeg-carrier\n" +
			"FFMPEG_ENABLE_DECODERS=ass,srt\n" +
			"FFMPEG_NOTE=two words",
		"ffmpeg-pinned.env": "PACKAGE=ffmpeg\n" +
			"TAG=pinned\n" +
			"TARGET=ffmpeg-carrier\n" +
			"FFMPEG_COMMIT=4567\n",
		"ffmpeg-undeclared.env": "PACKAGE=ffmpeg\n" +
			"TAG=undeclared\n" +
			"TARGET=ffmpeg-carrier\n" +
			"FFMPEG_TYPO=ass\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(variants, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base := []string{"-dir", variants, "-containerfile", containerfile}
	// The variants a matrix lists: two good files and what else a variants
	// directory holds.
	matrixDir := filepath.Join(dir, "matrix")
	if err := os.Mkdir(matrixDir, 0o750); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"ffmpeg-bazarr.env":    files["ffmpeg-bazarr.env"],
		"unrar-default.env":    "PACKAGE=unrar\nTAG=default\nTARGET=unrar-carrier\n",
		"ffmpeg-bazarr.expect": "lists\n",
	} {
		if err := os.WriteFile(filepath.Join(matrixDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:     "ok",
			args:     append(base[:4:4], "ffmpeg-bazarr"),
			wantCode: 0,
			wantStdout: "PACKAGE=ffmpeg\n" +
				"TAG=bazarr\n" +
				"FFMPEG_ENABLE_DECODERS=ass,srt\n" +
				"FFMPEG_NOTE=two words\n",
		},
		{
			name:       "target",
			args:       append(base[:4:4], "-target", "ffmpeg-bazarr"),
			wantCode:   0,
			wantStdout: "ffmpeg-carrier\n",
		},
		{
			name:       "pin-refused",
			args:       append(base[:4:4], "ffmpeg-pinned"),
			wantCode:   1,
			wantStderr: filepath.Join(variants, "ffmpeg-pinned.env") + ":4: FFMPEG_COMMIT:",
		},
		{
			name:       "undeclared",
			args:       append(base[:4:4], "ffmpeg-undeclared"),
			wantCode:   1,
			wantStderr: filepath.Join(variants, "ffmpeg-undeclared.env") + ":4: FFMPEG_TYPO:",
		},
		{
			name:       "missing",
			args:       append(base[:4:4], "unrar-default"),
			wantCode:   1,
			wantStderr: "unrar-default.env",
		},
		{
			name:       "no-containerfile",
			args:       []string{"-dir", variants, "-containerfile", filepath.Join(dir, "nothing"), "ffmpeg-bazarr"},
			wantCode:   1,
			wantStderr: "nothing",
		},
		{
			name:     "matrix",
			args:     []string{"-dir", matrixDir, "-containerfile", containerfile, "-matrix"},
			wantCode: 0,
			wantStdout: `variants=["ffmpeg-bazarr","unrar-default"]` + "\n" +
				`publish=[{"variant":"ffmpeg-bazarr","package":"ffmpeg","tag":"bazarr"},{"variant":"unrar-default","package":"unrar","tag":"default"}]` + "\n",
		},
		{
			name:       "matrix-empty",
			args:       []string{"-dir", filepath.Join(dir, "none"), "-containerfile", containerfile, "-matrix"},
			wantCode:   0,
			wantStdout: "variants=[]\npublish=[]\n",
		},
		{
			name:       "matrix-refused",
			args:       append(base[:4:4], "-matrix"),
			wantCode:   1,
			wantStderr: "FFMPEG_COMMIT",
		},
		{
			name:       "matrix-and-variant",
			args:       []string{"-dir", matrixDir, "-containerfile", containerfile, "-matrix", "ffmpeg-bazarr"},
			wantCode:   2,
			wantStderr: "usage",
		},
		{
			name:       "no-variant",
			args:       base,
			wantCode:   2,
			wantStderr: "usage",
		},
		{
			name:       "two-variants",
			args:       append(base[:4:4], "ffmpeg-bazarr", "ffmpeg-pinned"),
			wantCode:   2,
			wantStderr: "usage",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var stdout, stderr bytes.Buffer
			code := run(tt.args, &stdout, &stderr)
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
