// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package gitrepo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What a hook writes, changes or removes under assets/<slug>/ is
// committed in one commit that says which hook it was.
func TestCommitAssetsRecordsWhatAHookDid(t *testing.T) {
	r, dir := setup(t)
	if err := r.WriteAsset("p", "ab12-cat.jpg", []byte("big"), "asset", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteAsset("p", "ab12-old.jpg", []byte("old"), "asset", "alice"); err != nil {
		t.Fatal(err)
	}
	before := gitOut(t, dir, "rev-list", "--count", "HEAD")
	a := filepath.Join(dir, "assets", "p")
	os.WriteFile(filepath.Join(a, "ab12-cat-600w.jpg"), []byte("small"), 0o644)
	os.WriteFile(filepath.Join(a, "ab12-cat.jpg"), []byte("stripped"), 0o644)
	os.Remove(filepath.Join(a, "ab12-old.jpg"))
	// Something else in the tree is left alone.
	os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("x"), 0o644)

	if err := r.CommitAssets("p", "pre-publish", "alice"); err != nil {
		t.Fatal(err)
	}
	if n := gitOut(t, dir, "rev-list", "--count", "HEAD"); n == before {
		t.Fatal("no commit")
	}
	msg := gitOut(t, dir, "log", "-1", "--format=%s")
	if strings.TrimSpace(msg) != "p: assets changed by pre-publish" {
		t.Errorf("message = %q", msg)
	}
	files := gitOut(t, dir, "show", "--name-status", "--format=", "HEAD")
	for _, want := range []string{"A\tassets/p/ab12-cat-600w.jpg", "M\tassets/p/ab12-cat.jpg", "D\tassets/p/ab12-old.jpg"} {
		if !strings.Contains(files, want) {
			t.Errorf("commit has %q, want %q in it", files, want)
		}
	}
	if strings.Contains(files, "stray") {
		t.Errorf("committed a file outside the page's assets: %q", files)
	}
	if st := gitOut(t, dir, "status", "--porcelain", "--", "assets"); strings.TrimSpace(st) != "" {
		t.Errorf("assets left dirty: %q", st)
	}

	// Nothing changed: no commit.
	head := gitOut(t, dir, "rev-parse", "HEAD")
	if err := r.CommitAssets("p", "pre-publish", "alice"); err != nil {
		t.Fatal(err)
	}
	if gitOut(t, dir, "rev-parse", "HEAD") != head {
		t.Error("committed with nothing changed")
	}
	// A page with no assets at all: nothing to do, no error.
	if err := r.CommitAssets("none", "pre-publish", "alice"); err != nil {
		t.Errorf("no assets directory: %v", err)
	}
}

// A hook that removes the whole directory: the removals are committed.
func TestCommitAssetsAfterTheDirectoryIsGone(t *testing.T) {
	r, dir := setup(t)
	if err := r.WriteAsset("p", "ab12-cat.jpg", []byte("big"), "asset", "alice"); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(filepath.Join(dir, "assets", "p"))
	if err := r.CommitAssets("p", "post-asset-upload", "alice"); err != nil {
		t.Fatal(err)
	}
	if files := gitOut(t, dir, "show", "--name-status", "--format=", "HEAD"); !strings.Contains(files, "D\tassets/p/ab12-cat.jpg") {
		t.Errorf("the removal was not committed: %q", files)
	}
}

func TestWorkingFile(t *testing.T) {
	r, _ := setup(t)
	if err := r.WriteDraft("p", []byte("---\ntitle: P\n---\nx\n")); err != nil {
		t.Fatal(err)
	}
	if got := r.WorkingFile("p"); got != "drafts/p.md" {
		t.Errorf("with a draft: %q", got)
	}
	if err := r.Publish("p", "alice"); err != nil {
		t.Fatal(err)
	}
	if got := r.WorkingFile("p"); got != "pages/p.md" {
		t.Errorf("published, no draft: %q", got)
	}
}
