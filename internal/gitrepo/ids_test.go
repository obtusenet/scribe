// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package gitrepo

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/page"
)

// put writes files as they would be from before IDs, and commits them.
func put(t *testing.T, r *Repo, files map[string]string) {
	t.Helper()
	var paths []string
	for rel, content := range files {
		path := filepath.Join(r.dir, rel)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, rel)
	}
	if err := r.commitPaths("admin", "by hand", paths...); err != nil {
		t.Fatal(err)
	}
}

func fileID(t *testing.T, r *Repo, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(r.dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	p, err := page.Parse("x", raw)
	if err != nil {
		t.Fatal(err)
	}
	return p.Frontmatter.ID
}

func commits(t *testing.T, r *Repo) int {
	out, err := r.git("rev-list", "--count", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestGiveIDs(t *testing.T) {
	r := newRepo(t)
	const keep = "44444444-4444-4444-8444-444444444444"
	const liveOnly = "55555555-5555-4555-8555-555555555555"
	same := "---\ntitle: Same\npublished: true\n---\n\nsame\n"
	put(t, r, map[string]string{
		"drafts/draft.md": "---\ntitle: Draft\n---\n\ndraft\n",
		"pages/same.md":   same,
		"drafts/same.md":  same,
		"pages/mod.md":    "---\ntitle: Mod\npublished: true\n---\n\nlive\n",
		"drafts/mod.md":   "---\ntitle: Mod\n---\n\nedited\n",
		"drafts/has.md":   "---\ntitle: Has\nid: " + keep + "\n---\n\nhas\n",
		"pages/half.md":   "---\ntitle: Half\npublished: true\nid: " + liveOnly + "\n---\n\nlive\n",
		"drafts/half.md":  "---\ntitle: Half\n---\n\nedited\n",
	})
	before := commits(t, r)

	// A dry run says what it would do and does nothing.
	dry, err := r.GiveIDs("admin", true)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(dry); got != 4 {
		t.Errorf("dry run: %d pages, want 4: %+v", got, dry)
	}
	if commits(t, r) != before || fileID(t, r, "drafts/draft.md") != "" {
		t.Fatal("the dry run wrote")
	}

	got, err := r.GiveIDs("admin", false)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, a := range got {
		ids[a.Slug] = a.ID
	}
	if len(ids) != 4 || ids["has"] != "" {
		t.Errorf("assigned %+v", got)
	}
	if commits(t, r) != before+1 {
		t.Errorf("%d commits, want one", commits(t, r)-before)
	}
	if msg, _ := r.git("log", "-1", "--format=%s"); strings.TrimSpace(msg) != "page-ids: 4 pages" {
		t.Errorf("commit message %q", msg)
	}
	for slug, want := range map[string]string{"draft": ids["draft"], "same": ids["same"], "mod": ids["mod"], "half": liveOnly, "has": keep} {
		for _, rel := range []string{"drafts/" + slug + ".md", "pages/" + slug + ".md"} {
			if _, err := os.Stat(filepath.Join(r.dir, rel)); err != nil {
				continue
			}
			if id := fileID(t, r, rel); id != want || !page.ValidID(id) {
				t.Errorf("%s: id %q, want %q", rel, id, want)
			}
		}
	}
	// A page whose files were the same still is: it is published, not
	// modified.
	if st := r.State("same"); st != StatePublished {
		t.Errorf("same is %s", st)
	}
	if st, _ := r.git("status", "--porcelain", "--", "pages", "drafts"); strings.TrimSpace(st) != "" {
		t.Errorf("uncommitted: %s", st)
	}

	// A second run has nothing to do.
	again, err := r.GiveIDs("admin", false)
	if err != nil || len(again) != 0 || commits(t, r) != before+1 {
		t.Errorf("second run: %v %+v, %d commits", err, again, commits(t, r)-before)
	}
}

func TestGiveIDsStopsOnABrokenPage(t *testing.T) {
	r := newRepo(t)
	put(t, r, map[string]string{
		"drafts/a.md": "---\ntitle: A\n---\n\na\n",
		"drafts/b.md": "---\ntitle: B\nid: nope\n---\n\nb\n",
	})
	if _, err := r.GiveIDs("admin", false); err == nil || !strings.Contains(err.Error(), "drafts/b.md") {
		t.Fatalf("err = %v, want one naming drafts/b.md", err)
	}
	if fileID(t, r, "drafts/a.md") != "" {
		t.Errorf("a page was written before the error")
	}
}
