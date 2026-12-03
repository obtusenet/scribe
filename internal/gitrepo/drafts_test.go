// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package gitrepo

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func draft(t *testing.T, r *Repo, slug, body string) {
	t.Helper()
	if err := r.WriteDraft(slug, []byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(slug, "save", "alice"); err != nil {
		t.Fatal(err)
	}
}

func TestDraftIsNotPublishedUntilItIs(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nBody.\n")

	if got := r.State("a"); got != StateDraft {
		t.Errorf("state = %q, want %q", got, StateDraft)
	}
	if _, err := os.Stat(filepath.Join(r.Dir(), "drafts", "a.md")); err != nil {
		t.Errorf("the working copy is missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir(), "pages", "a.md")); !os.IsNotExist(err) {
		t.Error("a draft must not have a live file")
	}
}

func TestPublishPromotesTheDraft(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nBody.\n")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	if got := r.State("a"); got != StatePublished {
		t.Errorf("state = %q, want %q", got, StatePublished)
	}
	live, err := os.ReadFile(filepath.Join(r.Dir(), "pages", "a.md"))
	if err != nil {
		t.Fatalf("the live file is missing: %v", err)
	}
	if !strings.Contains(string(live), "Body.") {
		t.Errorf("the live file lost the content: %q", live)
	}
	if !strings.Contains(string(live), "published: true") {
		t.Errorf("the live file is not marked as published: %q", live)
	}
	if _, err := os.Stat(filepath.Join(r.Dir(), "drafts", "a.md")); !os.IsNotExist(err) {
		t.Error("the working copy should be gone after a publish")
	}
}

func TestPublishedPageKeepsItsLiveVersionUntilPublishedAgain(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nFirst.\n")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	// Now edit it: the draft appears, and the live file does not change.
	draft(t, r, "a", "---\ntitle: A\n---\n\nSecond.\n")
	if got := r.State("a"); got != StateModified {
		t.Errorf("state = %q, want %q", got, StateModified)
	}
	live, err := os.ReadFile(filepath.Join(r.Dir(), "pages", "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(live), "First.") {
		t.Errorf("the live version changed before it was published: %q", live)
	}
	work, err := os.ReadFile(filepath.Join(r.Dir(), "drafts", "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(work), "Second.") {
		t.Errorf("the working copy lost the edit: %q", work)
	}
	// Publishing again puts the edit live.
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	live, err = os.ReadFile(filepath.Join(r.Dir(), "pages", "a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(live), "Second.") {
		t.Errorf("the edit did not go live: %q", live)
	}
}

func TestUnpublishKeepsTheWork(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nBody.\n")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := r.Unpublish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(r.Dir(), "pages", "a.md")); !os.IsNotExist(err) {
		t.Error("the page is still live")
	}
	work, err := os.ReadFile(filepath.Join(r.Dir(), "drafts", "a.md"))
	if err != nil {
		t.Fatalf("the work was lost: %v", err)
	}
	if !strings.Contains(string(work), "Body.") {
		t.Errorf("the work lost its content: %q", work)
	}
	if got := r.State("a"); got != StateDraft {
		t.Errorf("state = %q, want %q", got, StateDraft)
	}
}

func TestPublishedTagRecordsThePublish(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nBody.\n")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	out, err := r.git("tag", "--list", PublishedTag("a"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != PublishedTag("a") {
		t.Errorf("the tag is missing: %q", out)
	}
	// Unpublishing drops it again.
	if err := r.Unpublish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	out, err = r.git("tag", "--list", PublishedTag("a"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "" {
		t.Errorf("the tag is still there: %q", out)
	}
}

func TestEtagCoversTheLiveFileAndTheDraft(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nFirst.\n")
	before, err := r.Etag("a")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	after, err := r.Etag("a")
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Error("the etag did not change when the page was published")
	}
	// A draft on top of the live file changes it as well.
	draft(t, r, "a", "---\ntitle: A\n---\n\nSecond.\n")
	changed, err := r.Etag("a")
	if err != nil {
		t.Fatal(err)
	}
	if changed == after {
		t.Error("the etag did not change when a draft was written")
	}
}

func TestDeleteRemovesBoth(t *testing.T) {
	r := newRepo(t)
	draft(t, r, "a", "---\ntitle: A\n---\n\nBody.\n")
	if err := r.Publish("a", "alice"); err != nil {
		t.Fatal(err)
	}
	draft(t, r, "a", "---\ntitle: A\n---\n\nChanged.\n")
	if err := r.Delete("a", "alice"); err != nil {
		t.Fatal(err)
	}
	if got := r.State("a"); got != "" {
		t.Errorf("state = %q, want the page to be gone", got)
	}
	for _, p := range []string{"pages/a.md", "drafts/a.md"} {
		if _, err := os.Stat(filepath.Join(r.Dir(), p)); !os.IsNotExist(err) {
			t.Errorf("%s is still there", p)
		}
	}
}

// Renaming a page site.yaml's membership section names renames it there
// too, in the same commit, so the build still finds it.
func TestRenameFollowsAnAddonPage(t *testing.T) {
	r := newRepo(t)
	addon := filepath.Join(r.Dir(), "addons", "populi", "addon.yaml")
	os.MkdirAll(filepath.Dir(addon), 0o755)
	if err := os.WriteFile(addon, []byte("contract: 1\npages:\n  - {role: subscribe, slug: join}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.CommitAll("alice", "add-on", false); err != nil {
		t.Fatal(err)
	}
	draft(t, r, "join", "---\ntitle: Join\n---\n\nJoin us.\n")
	if err := r.WriteAs("join", "members", []byte("---\ntitle: Join\n---\n\nJoin us.\n"), "rename", "alice"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(addon)
	if !strings.Contains(string(b), "{role: subscribe, slug: members}") {
		t.Errorf("addon.yaml:\n%s", b)
	}
	if status := gitOut(t, r.Dir(), "status", "--porcelain"); strings.TrimSpace(status) != "" {
		t.Errorf("the rename left changes behind:\n%s", status)
	}
	if files := gitOut(t, r.Dir(), "show", "--name-only", "--format=", "HEAD"); !strings.Contains(files, "addons/populi/addon.yaml") {
		t.Errorf("the rename's commit:\n%s", files)
	}
}

// Deleting a page that the navigation names takes it out of the
// navigation in the same commit, so the next build does not fail.
func TestDeleteTakesThePageOutOfTheNav(t *testing.T) {
	r := newRepo(t)
	site := "title: T\noutput_dir: ../out\nnav:\n  - a\n  - b\n"
	if err := os.WriteFile(filepath.Join(r.Dir(), "site.yaml"), []byte(site), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := r.CommitAll("alice", "site", false); err != nil {
		t.Fatal(err)
	}
	draft(t, r, "a", "---\ntitle: A\n---\n\nA.\n")
	if err := r.Delete("a", "alice"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(r.Dir(), "site.yaml"))
	if strings.Contains(string(b), "- a\n") || !strings.Contains(string(b), "- b") {
		t.Errorf("site.yaml:\n%s", b)
	}
	if status := gitOut(t, r.Dir(), "status", "--porcelain"); strings.TrimSpace(status) != "" {
		t.Errorf("the delete left changes behind:\n%s", status)
	}
}
