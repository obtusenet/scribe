// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/page"
)

// The page ID: given by scribe once, never changed
// by the editor or the API afterwards.

func idOf(t *testing.T, h hookSite, file string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(h.dir, file))
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	p, err := page.Parse("x", raw)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return p.Frontmatter.ID
}

// handFile writes a page file as an administrator would, and commits it.
func handFile(t *testing.T, h hookSite, file, content string) {
	t.Helper()
	path := filepath.Join(h.dir, file)
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	h.git(t, "add", "--", file)
	h.git(t, "-c", "user.name=admin", "-c", "user.email=admin@x", "commit", "-q", "-m", "by hand")
}

func TestIDGivenAtCreateAndNeverChanged(t *testing.T) {
	h := newHookSite(t, map[string]string{
		"post-save": "#!/bin/sh\necho \"$SCRIBE_PAGE_ID\" >> ids.txt\n",
	})
	_, doc := doMap(t, h.ts, "POST", "/api/pages", map[string]any{"title": "P"}, "")
	id := str(fmOf(doc)["id"])
	if !page.ValidID(id) {
		t.Fatalf("create gave id %q", id)
	}
	etag := str(doc["etag"])

	// Save: no id, an empty one, another one: the stored one stays.
	for _, sent := range []any{nil, "", "11111111-1111-4111-8111-111111111111", "garbage"} {
		fm := map[string]any{"title": "P"}
		if sent != nil {
			fm["id"] = sent
		}
		code, saved := doMap(t, h.ts, "PUT", "/api/pages/p", map[string]any{"frontmatter": fm, "body": "b\n"}, etag)
		if code != 200 {
			t.Fatalf("save with id %v: %d %v", sent, code, saved)
		}
		if got := str(fmOf(saved)["id"]); got != id {
			t.Errorf("save with id %v: id became %q, want %q", sent, got, id)
		}
		etag = str(saved["etag"])
	}
	if got := idOf(t, h, "drafts/p.md"); got != id {
		t.Errorf("the file has %q", got)
	}
	if !strings.Contains(h.file("ids.txt"), id) {
		t.Errorf("post-save was not given SCRIBE_PAGE_ID: %q", h.file("ids.txt"))
	}

	// Publish, unpublish, publish: the same id, in the live file.
	doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, "")
	if got := idOf(t, h, "pages/p.md"); got != id {
		t.Errorf("published with %q", got)
	}
	doMap(t, h.ts, "POST", "/api/pages/p/unpublish", nil, "")
	if got := idOf(t, h, "drafts/p.md"); got != id {
		t.Errorf("unpublished with %q", got)
	}
	_, pub := doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, "")
	if got := idOf(t, h, "pages/p.md"); got != id {
		t.Errorf("republished with %q", got)
	}

	// An edit of the live page, then a rename: the working copy and the
	// live file move, with the id.
	_, saved := doMap(t, h.ts, "PUT", "/api/pages/p", map[string]any{
		"frontmatter": map[string]any{"title": "P"}, "body": "edit\n", "slug": "q",
	}, str(pub["etag"]))
	if str(saved["slug"]) != "q" {
		t.Fatalf("rename: %v", saved)
	}
	for _, f := range []string{"drafts/q.md", "pages/q.md"} {
		if got := idOf(t, h, f); got != id {
			t.Errorf("%s after the rename has %q", f, got)
		}
	}

	// The list carries it.
	_, list := doRaw(t, h.ts, "GET", "/api/pages", "")
	if !strings.Contains(list, `"id":"`+id+`"`) {
		t.Errorf("the list has no id: %s", list)
	}
}

// A page written by hand, or from before IDs, gets one when it is
// published: in the live file, and none left behind in a working copy.
func TestIDGivenAtPublish(t *testing.T) {
	h := newHookSite(t, nil)
	handFile(t, h, "drafts/old.md", "---\ntitle: Old\n---\n\ntext\n")
	code, resp := doMap(t, h.ts, "POST", "/api/pages/old/publish", nil, "")
	if code != 200 {
		t.Fatalf("publish: %d %v", code, resp)
	}
	id := idOf(t, h, "pages/old.md")
	if !page.ValidID(id) {
		t.Fatalf("published without an id: %q", id)
	}
	if _, err := os.Stat(filepath.Join(h.dir, "drafts/old.md")); !os.IsNotExist(err) {
		t.Errorf("a working copy was left: %v", err)
	}
	// The id is in the publish commit, not left uncommitted.
	if st := h.git(t, "status", "--porcelain", "--", "pages", "drafts"); st != "" {
		t.Errorf("uncommitted: %s", st)
	}

	// A live page from before IDs, published again with no changes.
	handFile(t, h, "pages/live.md", "---\ntitle: Live\npublished: true\n---\n\ntext\n")
	doMap(t, h.ts, "POST", "/api/pages/live/publish", nil, "")
	if !page.ValidID(idOf(t, h, "pages/live.md")) {
		t.Errorf("a live page published again was not given an id")
	}

	// A working copy with no id, of a live page that has one: the live
	// file's is kept.
	liveID := idOf(t, h, "pages/live.md")
	handFile(t, h, "drafts/live.md", "---\ntitle: Live\n---\n\nnew text\n")
	doMap(t, h.ts, "POST", "/api/pages/live/publish", nil, "")
	if got := idOf(t, h, "pages/live.md"); got != liveID {
		t.Errorf("the live id %q was replaced by %q", liveID, got)
	}
}

// A page copied by hand carries another page's id: it is not published.
func TestPublishDuplicateIDRefused(t *testing.T) {
	h := newHookSite(t, nil)
	_, doc := doMap(t, h.ts, "POST", "/api/pages", map[string]any{"title": "A"}, "")
	id := str(fmOf(doc)["id"])
	handFile(t, h, "drafts/copy.md", "---\ntitle: Copy\nid: "+id+"\n---\n\ntext\n")
	code, resp := doMap(t, h.ts, "POST", "/api/pages/copy/publish", nil, "")
	if code != 409 || !strings.Contains(str(resp["error"]), "page a") {
		t.Fatalf("publish of a copy: %d %v", code, resp)
	}
	if _, err := os.Stat(filepath.Join(h.dir, "pages/copy.md")); !os.IsNotExist(err) {
		t.Errorf("the copy went live")
	}
	// Asking again changes nothing.
	if code, resp := doMap(t, h.ts, "POST", "/api/pages/copy/publish", nil, ""); code != 409 {
		t.Errorf("second try: %d %v", code, resp)
	}
}

// Restore keeps the page's id whatever the version had; a page with
// none takes the version's.
func TestRestoreKeepsID(t *testing.T) {
	h := newHookSite(t, nil)
	// A version from before IDs, then the page as scribe has it now.
	handFile(t, h, "drafts/r.md", "---\ntitle: R\n---\n\nold text\n")
	oldHash := h.git(t, "rev-parse", "HEAD")
	const other = "22222222-2222-4222-8222-222222222222"
	handFile(t, h, "drafts/r.md", "---\ntitle: R\nid: "+other+"\n---\n\nother id\n")
	otherHash := h.git(t, "rev-parse", "HEAD")
	const id = "33333333-3333-4333-8333-333333333333"
	handFile(t, h, "drafts/r.md", "---\ntitle: R\nid: "+id+"\n---\n\nnow\n")

	for hash, text := range map[string]string{oldHash: "old text", otherHash: "other id"} {
		code, resp := doMap(t, h.ts, "POST", "/api/pages/r/restore", map[string]any{"hash": hash}, "")
		if code != 200 {
			t.Fatalf("restore %s: %d %v", hash, code, resp)
		}
		if got := idOf(t, h, "drafts/r.md"); got != id {
			t.Errorf("restore %s: id %q, want %q", hash[:7], got, id)
		}
		if !strings.Contains(h.file("drafts/r.md"), text) {
			t.Errorf("the version was not restored: %s", h.file("drafts/r.md"))
		}
	}
	if st := h.git(t, "status", "--porcelain", "--", "pages", "drafts"); st != "" {
		t.Errorf("uncommitted after restore: %s", st)
	}

	// A page with no id takes the restored version's.
	handFile(t, h, "drafts/r.md", "---\ntitle: R\n---\n\nid lost by hand\n")
	doMap(t, h.ts, "POST", "/api/pages/r/restore", map[string]any{"hash": otherHash}, "")
	if got := idOf(t, h, "drafts/r.md"); got != other {
		t.Errorf("a page with no id restored with %q, want the version's %q", got, other)
	}
}
