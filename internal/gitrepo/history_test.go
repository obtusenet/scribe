// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package gitrepo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistoryListsTheCommits(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nFirst.\n")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	draft(t, r, "a", "---\ntitle: A\n---\n\nSecond.\n")

	versions, err := r.History("a")
	if err != nil {
		t.Fatal(err)
	}
	// The save, the publish and the second save.
	if len(versions) != 3 {
		t.Fatalf("history has %d entries, want 3: %+v", len(versions), versions)
	}
	// The newest first.
	if !strings.Contains(versions[0].Message, "save") {
		t.Errorf("the newest entry is %q", versions[0].Message)
	}
	if !strings.Contains(versions[1].Message, "publish") {
		t.Errorf("the middle entry is %q", versions[1].Message)
	}
	if versions[0].Author != "alice" {
		t.Errorf("author = %q, want alice", versions[0].Author)
	}
	if versions[0].Short == "" || versions[0].Hash == "" {
		t.Errorf("the entry has no hash: %+v", versions[0])
	}
}

func TestReadVersion(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nFirst.\n")
	versions, err := r.History("a")
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) == 0 {
		t.Fatal("no history")
	}
	data, err := r.ReadVersion("a", versions[0].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "First.") {
		t.Errorf("the version does not hold the content: %q", data)
	}
}

func TestRestoreAfterUnpublish(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nFirst.\n")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	versions, err := r.History("a")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Unpublish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	// The page is off the site; its work is in the working copy.
	if err := r.Restore("a", versions[0].Hash, "bob", ""); err != nil {
		t.Fatalf("restore: %v", err)
	}
	work, err := os.ReadFile(filepath.Join(r.Dir(), "drafts", "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(work), "First.") {
		t.Errorf("the working copy does not hold the restored version: %q", work)
	}
}

func TestRestoreRejectsABadHash(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nFirst.\n")
	// A hash that is not a hash must never reach git.
	for _, bad := range []string{
		"..",
		"HEAD:pages/a.md",
		"--upload-pack=touch /tmp/x",
		"abc;rm -rf /",
		"ABCDEF1",
	} {
		if _, err := r.ReadVersion("a", bad); err == nil {
			t.Errorf("the hash %q was accepted", bad)
		}
	}
}

func TestRestorePutsTheVersionInTheWorkingCopy(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nFirst.\n")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	versions, err := r.History("a")
	if err != nil {
		t.Fatal(err)
	}
	// Restore the version that says "First." over a page that now says
	// something else.
	draft(t, r, "a", "---\ntitle: A\n---\n\nSecond.\n")
	if err := r.Restore("a", versions[0].Hash, "bob", ""); err != nil {
		t.Fatal(err)
	}
	work, err := os.ReadFile(filepath.Join(r.Dir(), "drafts", "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(work), "First.") {
		t.Errorf("the working copy does not hold the restored version: %q", work)
	}
	// The live version is untouched: a restore is an edit, not a change
	// to what is on the site.
	live, err := os.ReadFile(filepath.Join(r.Dir(), "pages", "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(live), "First.") || strings.Contains(string(live), "Second.") {
		t.Errorf("the live version changed: %q", live)
	}
	// And it is committed, so the history keeps it.
	out, err := r.git("log", "-1", "--format=%s")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "restore") {
		t.Errorf("the restore was not committed: %q", out)
	}
}

// A save of a published page commits the working copy while the live
// file is still there.  That commit's version is what was saved, not
// what was live.
func TestReadVersionOfASaveOnAPublishedPage(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nLive text.\n")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	draft(t, r, "a", "---\ntitle: A\npublished: true\n---\n\nSaved text.\n")

	versions, err := r.History("a")
	if err != nil {
		t.Fatal(err)
	}
	data, err := r.ReadVersion("a", versions[0].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Saved text.") {
		t.Errorf("the version of the save holds %q, want the saved text", data)
	}

	// The publish commit has no draft: its version is the live file.
	data, err = r.ReadVersion("a", versions[1].Hash)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "Live text.") {
		t.Errorf("the version of the publish holds %q, want the live text", data)
	}
}
