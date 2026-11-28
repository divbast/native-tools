// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestUnrarChecksum(t *testing.T) {
	t.Parallel()
	tarball := []byte("unrar source, as RARLAB serves it")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rar/unrarsrc-7.3.2.tar.gz" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(tarball)
	}))
	t.Cleanup(srv.Close)
	h := sha256.Sum256(tarball)

	got, err := unrarSHA256(t.Context(), srv.Client(), srv.URL, "7.3.2", nil)
	if err != nil || got != hex.EncodeToString(h[:]) {
		t.Errorf("unrarSHA256(7.3.2) = %s, %v; want %x", got, err, h)
	}
	if got, err = unrarSHA256(t.Context(), srv.Client(), srv.URL, "7.3.3", nil); err == nil || !strings.Contains(err.Error(), "unrarsrc-7.3.3.tar.gz") || !strings.Contains(err.Error(), "404") {
		t.Errorf("unrarSHA256(7.3.3) = %s, %v; want an error naming the tarball and the 404", got, err)
	}
}

// TestRun holds the command to its rule: it fills an empty UNRAR_SHA256
// and never rewrites a set one.
func TestRun(t *testing.T) {
	t.Parallel()
	tarball := []byte("unrar source, as RARLAB serves it")
	h := sha256.Sum256(tarball)
	sum := hex.EncodeToString(h[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rar/unrarsrc-7.3.2.tar.gz" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(tarball)
	}))
	t.Cleanup(srv.Close)
	const other = "f61a1160d6e2ebbda2ad353c8e82f62ab4312f97fde23c6c2c982d25e0014f99"
	containerfile := func(version, checksum string) string {
		return "# a comment\nARG UNRAR_VERSION=" + version + "\nARG UNRAR_SHA256=" + checksum + "\n\nFROM toolchain AS unrar\nARG UNRAR_VERSION\nARG UNRAR_SHA256\n"
	}
	tests := []struct {
		name       string
		file       string
		args       []string
		want       int
		wantFile   string
		wantStderr string
	}{
		{"fills an empty checksum", containerfile("7.3.2", ""), nil, 0, containerfile("7.3.2", sum), ""},
		{"leaves a matching one", containerfile("7.3.2", sum), nil, 0, containerfile("7.3.2", sum), ""},
		{"refuses a changed tarball", containerfile("7.3.2", other), nil, 1, containerfile("7.3.2", other), "changed the file"},
		{"refuses a tarball RARLAB lacks", containerfile("7.3.3", ""), nil, 1, containerfile("7.3.3", ""), "404"},
		{"check writes nothing", containerfile("7.3.2", ""), []string{"-check"}, 1, containerfile("7.3.2", ""), "UNRAR_SHA256"},
		{"check passes when current", containerfile("7.3.2", sum), []string{"-check"}, 0, containerfile("7.3.2", sum), ""},
		{"refuses a missing ARG", "ARG UNRAR_VERSION=7.3.2\n", nil, 1, "ARG UNRAR_VERSION=7.3.2\n", "UNRAR_SHA256"},
		{"refuses a checksum that is no sha256", containerfile("7.3.2", "abc"), nil, 1, containerfile("7.3.2", "abc"), "UNRAR_SHA256"},
		{"refuses an argument", containerfile("7.3.2", ""), []string{"x"}, 2, containerfile("7.3.2", ""), "unexpected argument"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = root.Close() })
			if err = root.WriteFile("Containerfile", []byte(tt.file), 0o600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			got := run(t.Context(), append([]string{"-C", dir}, tt.args...), sources{rarlab: srv.URL, client: srv.Client(), delays: []time.Duration{}}, &stdout, &stderr)
			if got != tt.want {
				t.Errorf("run() = %d, want %d; stderr %q", got, tt.want, stderr.String())
			}
			if !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want it to hold %q", stderr.String(), tt.wantStderr)
			}
			if b, err := root.ReadFile("Containerfile"); err != nil || string(b) != tt.wantFile {
				t.Errorf("Containerfile = %q, %v; want %q", b, err, tt.wantFile)
			}
		})
	}
}
