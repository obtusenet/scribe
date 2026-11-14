// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"net/http/httptest"

	"github.com/obtusenet/scribe/internal/gitrepo"
	"github.com/obtusenet/scribe/internal/hooks"
)

// hookSite is a test server whose content repository has the given
// hooks (name → script; a name ending in "!" is written not
// executable), a site.yaml, and a Rebuild that counts.
type hookSite struct {
	ts       *httptest.Server
	repo     *gitrepo.Repo
	dir      string
	rebuilds *int
}

func newHookSite(t *testing.T, scripts map[string]string) hookSite {
	t.Helper()
	dir := t.TempDir()
	repo, err := gitrepo.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "site.yaml"), []byte("title: T\nbase_url: https://site.test/\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "hooks"), 0o755)
	for name, script := range scripts {
		mode := os.FileMode(0o755)
		if strings.HasSuffix(name, "!") {
			name, mode = strings.TrimSuffix(name, "!"), 0o644
		}
		if err := os.WriteFile(filepath.Join(dir, "hooks", name), []byte(script), mode); err != nil {
			t.Fatal(err)
		}
	}
	s := New(repo, log.New(io.Discard, "", 0))
	s.Hooks = hooks.New(dir, filepath.Join(dir, "out"), log.New(io.Discard, "", 0))
	n := 0
	s.Rebuild = func(slug, user string) error { n++; return nil }
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return hookSite{ts: ts, repo: repo, dir: dir, rebuilds: &n}
}

func (h hookSite) file(name string) string {
	b, _ := os.ReadFile(filepath.Join(h.dir, name))
	return string(b)
}

func (h hookSite) git(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", h.dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// The page "p", written and saved: a draft.
func (h hookSite) draft(t *testing.T) {
	t.Helper()
	_, doc := doMap(t, h.ts, "POST", "/api/pages", map[string]string{"title": "P"}, "")
	code, _ := doMap(t, h.ts, "PUT", "/api/pages/p",
		map[string]any{"frontmatter": map[string]any{"title": "P"}, "body": "the draft text\n", "commit": true}, str(doc["etag"]))
	if code != 200 {
		t.Fatalf("save: %d", code)
	}
}

// A pre-publish hook that says no stops the publish, says why, and
// nothing happens: no live page, no tag, no build, no post-* hook.
func TestPrePublishRefuses(t *testing.T) {
	h := newHookSite(t, map[string]string{
		"pre-publish":  "#!/bin/sh\necho \"$SCRIBE_PAGE has no description\"\nexit 1\n",
		"post-publish": "#!/bin/sh\necho ran > post.txt\n",
		"post-build":   "#!/bin/sh\necho ran > build.txt\n",
	})
	h.draft(t)
	code, doc := doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, "")
	if code != 422 {
		t.Fatalf("publish: %d %v, want 422", code, doc)
	}
	if doc["error"] != "pre-publish: drafts/p.md has no description" {
		t.Errorf("error = %q", doc["error"])
	}
	if st := h.repo.State("p"); st != gitrepo.StateDraft {
		t.Errorf("state = %q, want draft", st)
	}
	if tags := h.git(t, "tag", "--list"); tags != "" {
		t.Errorf("tags = %q", tags)
	}
	if *h.rebuilds != 0 || h.file("post.txt") != "" || h.file("build.txt") != "" {
		t.Errorf("went on after a refusal: %d builds, post %q, build %q", *h.rebuilds, h.file("post.txt"), h.file("build.txt"))
	}
}

// D1: a pre-* hook the admin put there but that cannot run refuses.
func TestAPrePublishHookThatCannotRunRefuses(t *testing.T) {
	h := newHookSite(t, map[string]string{"pre-publish!": "#!/bin/sh\nexit 0\n"})
	h.draft(t)
	code, doc := doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, "")
	if code != 422 || doc["error"] != "pre-publish failed: not executable" {
		t.Errorf("publish: %d %v", code, doc)
	}
	if st := h.repo.State("p"); st != gitrepo.StateDraft {
		t.Errorf("state = %q", st)
	}
}

// A pre-publish hook that says yes is told what it needs: the file that
// will go live, the state before, the title, the address, the role.
func TestPrePublishIsToldThePage(t *testing.T) {
	h := newHookSite(t, map[string]string{
		"pre-publish":  "#!/bin/sh\n{ echo \"$SCRIBE_EVENT|$SCRIBE_PAGE|$SCRIBE_WAS|$SCRIBE_TITLE|$SCRIBE_URL|$SCRIBE_USER|$SCRIBE_ROLE\"; cat \"$SCRIBE_PAGE\"; } >> pre.txt\n",
		"post-publish": "#!/bin/sh\necho \"$SCRIBE_EVENT|$SCRIBE_PAGE|$SCRIBE_WAS|${SCRIBE_DESCRIPTION-unset}\" >> post.txt\n",
	})
	h.draft(t)
	if code, doc := doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, ""); code != 200 {
		t.Fatalf("publish: %d %v", code, doc)
	}
	pre := h.file("pre.txt")
	if !strings.HasPrefix(pre, "pre-publish|drafts/p.md|draft|P|https://site.test/p.html|alice|publisher\n") {
		t.Errorf("pre-publish was told %q", pre)
	}
	if !strings.Contains(pre, "the draft text") {
		t.Errorf("SCRIBE_PAGE is not the working copy: %q", pre)
	}
	// No description: the variable is not set at all.
	if post := h.file("post.txt"); post != "post-publish|pages/p.md|draft|unset\n" {
		t.Errorf("post-publish was told %q", post)
	}
	// A republish is from "published".
	doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, "")
	if post := h.file("post.txt"); !strings.HasSuffix(post, "post-publish|pages/p.md|published|unset\n") {
		t.Errorf("a republish was told %q", post)
	}
}

// D2: pre-unpublish is there like post-unpublish, and may refuse too.
func TestPreUnpublishRefuses(t *testing.T) {
	h := newHookSite(t, map[string]string{
		"pre-unpublish": "#!/bin/sh\necho 'linked from the front page' >&2\nexit 1\n",
	})
	h.draft(t)
	if code, _ := doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, ""); code != 200 {
		t.Fatalf("publish: %d", code)
	}
	code, doc := doMap(t, h.ts, "POST", "/api/pages/p/unpublish", nil, "")
	if code != 422 || doc["error"] != "pre-unpublish: linked from the front page" {
		t.Errorf("unpublish: %d %v", code, doc)
	}
	if st := h.repo.State("p"); st != gitrepo.StatePublished {
		t.Errorf("state = %q, want published", st)
	}
}

// D7: a post-* hook that fails cannot undo the publish, but the user is
// told.
func TestAFailedPostHookIsAWarning(t *testing.T) {
	h := newHookSite(t, map[string]string{
		"post-publish":      "#!/bin/sh\nexit 4\n",
		"post-save":         "#!/bin/sh\nexit 5\n",
		"post-asset-upload": "#!/bin/sh\nexit 6\n",
	})
	_, doc := doMap(t, h.ts, "POST", "/api/pages", map[string]string{"title": "P"}, "")
	code, doc := doMap(t, h.ts, "PUT", "/api/pages/p",
		map[string]any{"frontmatter": map[string]any{"title": "P"}, "body": "x\n"}, str(doc["etag"]))
	if code != 200 || doc["warning"] != "post-save failed: exit status 5" {
		t.Errorf("save: %d %v", code, doc)
	}
	code, doc = doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, "")
	if code != 200 || doc["published"] != true || doc["warning"] != "post-publish failed: exit status 4" {
		t.Errorf("publish: %d %v", code, doc)
	}
	if resp := string(uploadPng(t, h.ts, "p", "pic.png")); !strings.Contains(resp, `"warning":"post-asset-upload failed: exit status 6"`) {
		t.Errorf("upload: %s", resp)
	}
}

// D8: a pre-publish hook may write beside a page's images (their
// sizes); what it wrote is committed, so the tree is clean.
func TestWhatAPrePublishHookWritesIsCommitted(t *testing.T) {
	h := newHookSite(t, map[string]string{
		"pre-publish": "#!/bin/sh\nfor f in assets/$SCRIBE_SLUG/*.png; do cp \"$f\" \"${f%.png}-600w.png\"; done\n",
	})
	h.draft(t)
	uploadPng(t, h.ts, "p", "pic.png")
	if code, doc := doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, ""); code != 200 {
		t.Fatalf("publish: %d %v", code, doc)
	}
	if st := h.git(t, "status", "--porcelain", "--", "assets"); st != "" {
		t.Errorf("assets left dirty: %q", st)
	}
	files := h.git(t, "ls-files", "assets/p")
	if !strings.Contains(files, "-pic-600w.png") {
		t.Errorf("the size was not committed: %q", files)
	}
	if log := h.git(t, "log", "--format=%s"); !strings.Contains(log, "p: assets changed by pre-publish") {
		t.Errorf("history: %q", log)
	}
}

// post-asset-upload is told which file, and what it changes is
// committed.
func TestPostAssetUploadIsToldTheFile(t *testing.T) {
	h := newHookSite(t, map[string]string{
		"post-asset-upload": "#!/bin/sh\necho \"$SCRIBE_ASSET\" > upload.txt\nprintf stripped > \"$SCRIBE_ASSET\"\n",
	})
	h.draft(t)
	uploadPng(t, h.ts, "p", "pic.png")
	asset := strings.TrimSpace(h.file("upload.txt"))
	if !strings.HasPrefix(asset, "assets/p/") || !strings.HasSuffix(asset, "-pic.png") {
		t.Fatalf("SCRIBE_ASSET = %q", asset)
	}
	if got := h.git(t, "show", "HEAD:"+asset); got != "stripped" {
		t.Errorf("the hook's change was not committed: %q", got)
	}
	if st := h.git(t, "status", "--porcelain"); strings.Contains(st, "assets") {
		t.Errorf("assets left dirty: %q", st)
	}
}
