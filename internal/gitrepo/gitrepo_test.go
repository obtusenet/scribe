// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package gitrepo

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/page"
)

func setup(t *testing.T) (*Repo, string) {
	t.Helper()
	dir := t.TempDir()
	r, err := Init(dir)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	return r, dir
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// write stores a page the way the editor does: the working copy, and a
// commit for it.
func write(r *Repo, slug string, body []byte, action, user string) error {
	if err := r.WriteDraft(slug, body); err != nil {
		return err
	}
	return r.Commit(slug, action, user)
}

func TestInitOpen(t *testing.T) {
	_, dir := setup(t)
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Fatalf("Init must create a git repo: %v", err)
	}
	// Open must refuse non-repos.
	plain := t.TempDir()
	if _, err := Open(plain); err == nil {
		t.Error("Open on non-repo should fail")
	}
	if _, err := Open(dir); err != nil {
		t.Errorf("re-open should succeed: %v", err)
	}
}

func TestWriteReadList(t *testing.T) {
	r, dir := setup(t)
	body := []byte("---\ntitle: A\npublished: false\n---\n\nBody\n")
	if err := write(r, "a", body, "create", "alice"); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := r.Read("a")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(got) != string(body) {
		t.Errorf("Read = %q, want %q", got, body)
	}
	slugs, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(slugs) != 1 || slugs[0] != "a" {
		t.Errorf("List = %v", slugs)
	}
	// Commit message, identity, email.
	subj := gitOut(t, dir, "log", "-1", "--format=%s|%an|%ae")
	if want := "a: create by alice|alice|alice@scribe"; subj != want {
		t.Errorf("log = %q, want %q", subj, want)
	}
	h, err := r.HeadHash("a")
	if err != nil || len(h) != 40 {
		t.Errorf("HeadHash = %q, %v", h, err)
	}
}

func TestSaveProducesNewCommit(t *testing.T) {
	r, dir := setup(t)
	v1 := []byte("---\ntitle: A\n---\n\none\n")
	v2 := []byte("---\ntitle: A\n---\n\ntwo\n")
	if err := write(r, "a", v1, "create", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := write(r, "a", v2, "save", "alice"); err != nil {
		t.Fatal(err)
	}
	log := gitOut(t, dir, "log", "--oneline")
	if n := strings.Count(log, "\n") + 1; n != 2 {
		t.Errorf("want 2 commits, got %d:\n%s", n, log)
	}
	got, _ := r.Read("a")
	if page.Etag(got) != page.Etag(v2) {
		t.Errorf("etag should reflect newest write")
	}
	if page.Etag(v1) == page.Etag(v2) {
		t.Fatal("fixture broken: etags equal")
	}
}

func TestIdenticalWriteNoCommit(t *testing.T) {
	r, dir := setup(t)
	v := []byte("---\ntitle: A\n---\n\nsame\n")
	if err := write(r, "a", v, "create", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := write(r, "a", v, "save", "alice"); err != nil {
		t.Fatalf("identical save must not error: %v", err)
	}
	log := gitOut(t, dir, "log", "--oneline")
	if strings.Count(log, "\n")+1 != 1 {
		t.Errorf("identical content should not commit:\n%s", log)
	}
}

func TestAssetWriteAndDelete(t *testing.T) {
	r, dir := setup(t)
	if err := write(r, "a", []byte("---\ntitle: A\n---\n\nx\n"), "create", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteAsset("a", "abcd1234-pic.png", []byte("data"), "asset", "alice"); err != nil {
		t.Fatalf("WriteAsset: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "assets", "a", "abcd1234-pic.png")); err != nil {
		t.Fatalf("asset not written: %v", err)
	}
	if err := r.Delete("a", "bob"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	// Page and asset dir both gone from working tree.
	if _, err := r.Read("a"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Read after delete = %v, want fs.ErrNotExist", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "assets", "a")); !os.IsNotExist(err) {
		t.Errorf("asset dir must be removed")
	}
	subj := gitOut(t, dir, "log", "-1", "--format=%s")
	if subj != "a: delete by bob" {
		t.Errorf("delete commit = %q", subj)
	}
	// Both files gone from the index too (not just working tree).
	staged := gitOut(t, dir, "ls-files")
	if strings.Contains(staged, "a") {
		t.Errorf("deleted files still tracked:\n%s", staged)
	}
}

func TestDeleteMissingPage(t *testing.T) {
	r, _ := setup(t)
	if err := r.Delete("ghost", "bob"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Delete missing = %v, want fs.ErrNotExist", err)
	}
}

func TestUnrelatedWorkTreeChangesStayUncommitted(t *testing.T) {
	r, dir := setup(t)
	if err := write(r, "a", []byte("---\ntitle: A\n---\n\none\n"), "create", "alice"); err != nil {
		t.Fatal(err)
	}
	// A hand-edited file that the app must NOT sweep into its commits.
	if err := os.MkdirAll(filepath.Join(dir, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "templates", "custom.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := write(r, "a", []byte("---\ntitle: A\n---\n\ntwo\n"), "save", "alice"); err != nil {
		t.Fatal(err)
	}
	staged := gitOut(t, dir, "show", "--stat", "--format=", "HEAD")
	if strings.Contains(staged, "custom.html") {
		t.Errorf("commit swept unrelated hand edits:\n%s", staged)
	}
	status := gitOut(t, dir, "status", "--porcelain")
	// Porcelain collapses untracked dirs, so expect "?? templates/".
	if !strings.Contains(status, "templates/") {
		t.Errorf("hand edit should remain uncommitted in status:\n%s", status)
	}
}

func TestRejectsBadSlug(t *testing.T) {
	r, _ := setup(t)
	for _, bad := range []string{"../escape", "UPPER", "a b", ""} {
		if err := r.WriteDraft(bad, []byte("x")); err == nil {
			t.Errorf("Write(%q) should fail", bad)
		}
	}
	if err := r.WriteAsset("a", "../evil.png", []byte("x"), "asset", "u"); err == nil {
		t.Error("WriteAsset with bad filename should fail")
	}
}

// A commit with nothing to record is a success with no commit, whatever
// else is lying in the tree.  git words "nothing to commit" differently
// when there are untracked files, and the wording once decided this.
func TestNoOpCommitWithUntrackedFiles(t *testing.T) {
	r, dir := setup(t)
	if err := r.WriteDraft("a", []byte("---\ntitle: A\n---\n\nBody.\n")); err != nil {
		t.Fatal(err)
	}
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scribe.yaml"), []byte("listen: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := gitOut(t, dir, "rev-parse", "HEAD")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatalf("republishing an unchanged page: %v", err)
	}
	if err := r.Commit("a", "save", "alice"); err != nil {
		t.Fatalf("committing an unchanged page: %v", err)
	}
	if after := gitOut(t, dir, "rev-parse", "HEAD"); after != before {
		t.Errorf("a commit was made with nothing to record")
	}
}

// A file staged by hand is not swept into an editor commit, and it is
// still staged afterwards.
func TestHandStagedFilesStayOutOfEditorCommits(t *testing.T) {
	r, dir := setup(t)
	if err := write(r, "a", []byte("---\ntitle: A\n---\n\none\n"), "create", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, dir, "add", "notes.txt")

	if err := write(r, "a", []byte("---\ntitle: A\n---\n\ntwo\n"), "save", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	if files := gitOut(t, dir, "log", "--name-only", "--format="); strings.Contains(files, "notes.txt") {
		t.Errorf("an editor commit swept in a hand-staged file:\n%s", files)
	}
	if staged := gitOut(t, dir, "diff", "--cached", "--name-only"); !strings.Contains(staged, "notes.txt") {
		t.Errorf("the hand-staged file is no longer staged: %q", staged)
	}
}
