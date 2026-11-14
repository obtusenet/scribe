// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package gitrepo

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newRepo(t *testing.T) *Repo {
	t.Helper()
	dir := t.TempDir()
	r, err := Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func writePage(t *testing.T, r *Repo, slug, body string) {
	t.Helper()
	if err := r.WriteDraft(slug, []byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(slug, "create", "alice"); err != nil {
		t.Fatal(err)
	}
}

func TestWriteAsRenamesPage(t *testing.T) {
	r := newRepo(t)
	writePage(t, r, "old", "---\ntitle: Old\n---\n\nBody.\n")

	if err := r.WriteAs("old", "new", []byte("---\ntitle: Old\n---\n\nBody.\n"), "save", "alice"); err != nil {
		t.Fatalf("WriteAs: %v", err)
	}

	if _, err := os.Stat(filepath.Join(r.Dir(), "drafts", "old.md")); !os.IsNotExist(err) {
		t.Error("old working copy still exists")
	}
	if _, err := os.Stat(filepath.Join(r.Dir(), "drafts", "new.md")); err != nil {
		t.Errorf("new working copy missing: %v", err)
	}
	if _, err := r.Read("old"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("old slug still readable: %v", err)
	}
	raw, err := r.Read("new")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Body.") {
		t.Errorf("content lost in rename: %q", raw)
	}
}

func TestWriteAsMovesAssets(t *testing.T) {
	r := newRepo(t)
	writePage(t, r, "old", "---\ntitle: Old\n---\n\nBody.\n")
	if err := r.WriteAsset("old", "pic.png", []byte("png"), "asset", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteAs("old", "new", []byte("---\ntitle: Old\n---\n\nBody.\n"), "save", "alice"); err != nil {
		t.Fatalf("WriteAs: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir(), "assets", "old")); !os.IsNotExist(err) {
		t.Error("old asset dir still exists")
	}
	if _, err := os.Stat(filepath.Join(r.Dir(), "assets", "new", "pic.png")); err != nil {
		t.Errorf("asset not moved: %v", err)
	}
}

func TestWriteAsRejectsTakenSlug(t *testing.T) {
	r := newRepo(t)
	writePage(t, r, "one", "---\ntitle: One\n---\n\nA.\n")
	writePage(t, r, "two", "---\ntitle: Two\n---\n\nB.\n")

	err := r.WriteAs("one", "two", []byte("---\ntitle: One\n---\n\nA.\n"), "save", "alice")
	if !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("expected ErrSlugTaken, got %v", err)
	}
	// The original must survive the failed rename.
	if _, err := r.Read("one"); err != nil {
		t.Errorf("source page lost: %v", err)
	}
	raw, err := r.Read("two")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "B.") {
		t.Errorf("target page was overwritten: %q", raw)
	}
}

func TestWriteAsRejectsInvalidSlug(t *testing.T) {
	r := newRepo(t)
	writePage(t, r, "one", "---\ntitle: One\n---\n\nA.\n")
	if err := r.WriteAs("one", "Not A Slug", []byte("x"), "save", "alice"); err == nil {
		t.Error("expected an error for an invalid slug")
	}
}

func TestWriteAsSameSlugIsPlainWrite(t *testing.T) {
	r := newRepo(t)
	writePage(t, r, "one", "---\ntitle: One\n---\n\nA.\n")
	if err := r.WriteAs("one", "one", []byte("---\ntitle: One\n---\n\nA2.\n"), "save", "alice"); err != nil {
		t.Fatal(err)
	}
	raw, err := r.Read("one")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "A2.") {
		t.Errorf("content not written: %q", raw)
	}
}

// A published page that is renamed keeps its live file in git, under the
// new name, and the live file follows its assets to the new directory.
func TestWriteAsKeepsAPublishedPageInGit(t *testing.T) {
	r := newRepo(t)
	body := "---\ntitle: Old\n---\n\n![x](/assets/old/abcd1234-x.png)\n"
	writePage(t, r, "old", body)
	if err := r.WriteAsset("old", "abcd1234-x.png", []byte("png"), "asset", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := r.Publish("old", "alice"); err != nil {
		t.Fatal(err)
	}

	edited := []byte("---\ntitle: Old\n---\n\n![x](/assets/new/abcd1234-x.png)\n\nMore.\n")
	if err := r.WriteAs("old", "new", edited, "save", "alice"); err != nil {
		t.Fatalf("WriteAs: %v", err)
	}

	tracked := gitOut(t, r.Dir(), "ls-files")
	for _, want := range []string{"pages/new.md", "drafts/new.md", "assets/new/abcd1234-x.png"} {
		if !strings.Contains(tracked, want) {
			t.Errorf("%s is not tracked:\n%s", want, tracked)
		}
	}
	if strings.Contains(tracked, "old") {
		t.Errorf("the old slug is still tracked:\n%s", tracked)
	}
	if status := gitOut(t, r.Dir(), "status", "--porcelain"); strings.TrimSpace(status) != "" {
		t.Errorf("the rename left changes behind:\n%s", status)
	}
	live, err := r.ReadLive("new")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(live), "/assets/old/") || !strings.Contains(string(live), "/assets/new/abcd1234-x.png") {
		t.Errorf("the live file does not follow its assets:\n%s", live)
	}
	if strings.Contains(string(live), "More.") {
		t.Errorf("the rename published the draft:\n%s", live)
	}
	if tags := gitOut(t, r.Dir(), "tag", "--list"); !strings.Contains(tags, "published/new") || strings.Contains(tags, "published/old") {
		t.Errorf("published tag did not follow: %q", tags)
	}
}
