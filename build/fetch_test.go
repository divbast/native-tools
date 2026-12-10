// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

package build

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// gitEnv is the environment every git of these tests runs in: no user or
// system configuration, and a fixed author, so the fixture is the same on
// every machine.
func gitEnv(home string) []string {
	return []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid",
	}
}

// git runs git in dir and returns its trimmed output.
func git(t *testing.T, home, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...) //nolint:gosec // G204: git, with this test's own fixture arguments
	cmd.Dir = dir
	cmd.Env = gitEnv(home)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// fixtureRepo makes a repository with two commits: the first tagged
// annotated, v1, the second tagged lightweight, v2, and moved, which
// names the second though a pin of the first would expect it there. It
// serves any commit by its hash, as GitHub and GitLab do. It returns
// the repository's file URL and the two commits.
func fixtureRepo(t *testing.T, home string) (url, first, second string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "upstream")
	git(t, home, "", "init", "-q", dir)
	git(t, home, dir, "config", "uploadpack.allowAnySHA1InWant", "true")
	writeFiles(t, map[string]string{filepath.Join(dir, "file"): "first\n"})
	git(t, home, dir, "add", "file")
	git(t, home, dir, "commit", "-q", "-m", "first")
	first = git(t, home, dir, "rev-parse", "HEAD")
	git(t, home, dir, "tag", "-a", "-m", "v1", "v1")
	writeFiles(t, map[string]string{filepath.Join(dir, "file"): "second\n"})
	git(t, home, dir, "commit", "-q", "-a", "-m", "second")
	second = git(t, home, dir, "rev-parse", "HEAD")
	git(t, home, dir, "tag", "v2")
	git(t, home, dir, "tag", "moved")
	return "file://" + dir, first, second
}

func TestFetchCommit(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	url, first, second := fixtureRepo(t, home)
	const absent = "0123456789abcdef0123456789abcdef01234567"
	tests := []struct {
		name                string
		url, commit, tag    string
		args                []string
		code                int
		want, file, noFetch string
	}{
		// An annotated tag is peeled to its commit; a lightweight one
		// names it already.
		{name: "annotated-tag", url: url, commit: first, tag: "v1", file: "first\n"},
		{name: "lightweight-tag", url: url, commit: second, tag: "v2", file: "second\n"},
		{name: "moved-tag", url: url, commit: first, tag: "moved", code: 1, want: "tag moved names '" + second + "', the Containerfile pins " + first},
		{name: "tag-of-another-commit", url: url, commit: second, tag: "v1", code: 1, want: "tag v1 names '" + first + "'"},
		{name: "missing-tag", url: url, commit: first, tag: "v9", code: 1, want: "tag v9 names '', the Containerfile pins " + first},
		{name: "wrong-commit", url: url, commit: absent, tag: "v1", code: 1, want: "has no commit " + absent},
		{name: "not-a-full-commit", url: url, commit: first[:12], tag: "v1", code: 1, want: "not a full commit"},
		{name: "no-tag", url: url, commit: first, tag: "", code: 1, want: "TAG is empty"},
		{name: "three-arguments", args: []string{url, first, "v1"}, code: 2, want: "usage: fetch-commit URL COMMIT TAG DEST"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dest := filepath.Join(t.TempDir(), "src")
			args := tt.args
			if args == nil {
				args = []string{tt.url, tt.commit, tt.tag, dest}
			}
			r := run(t, "fetch-commit", args, map[string]string{
				"HOME": home, "GIT_CONFIG_NOSYSTEM": "1", "FETCH_COMMIT_DELAYS": "0 0",
			})
			if r.code != tt.code {
				t.Fatalf("fetch-commit.sh exited %d, want %d:\n%s", r.code, tt.code, r.stderr)
			}
			if tt.code != 0 {
				lines := r.errorLines()
				if len(lines) != 1 || !strings.Contains(lines[0], tt.want) {
					t.Errorf("fetch-commit.sh printed the ERROR lines %q, want one naming %q:\n%s", lines, tt.want, r.stderr)
				}
				return
			}
			if got := read(t, filepath.Join(dest, "file")); got != tt.file {
				t.Errorf("the checkout holds %q, want %q", got, tt.file)
			}
			if _, err := os.Stat(filepath.Join(dest, ".git")); !os.IsNotExist(err) {
				t.Errorf("the checkout still holds .git (%v): the build would read the version from it", err)
			}
		})
	}
}
