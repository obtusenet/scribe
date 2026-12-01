// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"os"
	"path/filepath"
	"testing"
)

// copySite copies the test site into a fresh directory, so a build that
// went wrong cannot touch testdata.
func copySite(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "content")
	if err := (copier{tmp: dst}).dir(filepath.Join("testdata", "site"), dst); err != nil {
		t.Fatal(err)
	}
	return dst
}

// The builder replaces its output directory whole.  It must refuse a
// target that would take the content repository with it, whatever its
// caller asked for.
func TestBuildRefusesADangerousOutputDir(t *testing.T) {
	content := copySite(t)
	if err := os.Mkdir(filepath.Join(content, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	withGit := filepath.Join(t.TempDir(), "other-repo")
	if err := os.MkdirAll(filepath.Join(withGit, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{
		"the content repo":         content,
		"the content repo, dotted": filepath.Join(content, "pages", ".."),
		"an ancestor":              filepath.Dir(content),
		"a git repository":         withGit,
	} {
		t.Run(name, func(t *testing.T) {
			if err := Run(content, out); err == nil {
				t.Fatalf("Run(%q) succeeded, want a refusal", out)
			}
			for _, keep := range []string{".git", "site.yaml", "pages"} {
				if _, err := os.Stat(filepath.Join(content, keep)); err != nil {
					t.Errorf("%s is gone: %v", keep, err)
				}
			}
			if _, err := os.Stat(filepath.Join(withGit, ".git")); err != nil {
				t.Errorf("the other repository lost its .git: %v", err)
			}
		})
	}
}

// An output directory inside the content repo is allowed (the scaffold's
// .gitignore lists out/ for it), and so is one next to it.
func TestBuildAllowsASafeOutputDir(t *testing.T) {
	content := copySite(t)
	for _, out := range []string{
		filepath.Join(content, "out"),
		filepath.Join(filepath.Dir(content), "site-out"),
	} {
		if err := Run(content, out); err != nil {
			t.Errorf("Run(%q): %v", out, err)
		}
	}
}
