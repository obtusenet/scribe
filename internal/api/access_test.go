// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A save keeps the page's levels as the editor sends them, like its
// type: whether the site has them is checked on publish.
func TestSaveKeepsAccess(t *testing.T) {
	ts, repo := newTestServer(t)
	_, doc := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Members"}, "")
	code, saved := doMap(t, ts, "PUT", "/api/pages/members", map[string]any{
		"frontmatter": map[string]any{"title": "Members", "access": []string{"basic", "vip"}},
		"body":        "For members.\n",
	}, str(doc["etag"]))
	if code != 200 {
		t.Fatalf("save: %d %v", code, saved)
	}
	raw, err := os.ReadFile(filepath.Join(repo.Dir(), "drafts", "members.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "access:\n    - basic\n    - vip\n") {
		t.Errorf("the file:\n%s", raw)
	}
	_, got := doMap(t, ts, "GET", "/api/pages/members", nil, "")
	access, _ := fmOf(got)["access"].([]any)
	if len(access) != 2 || access[0] != "basic" || access[1] != "vip" {
		t.Errorf("GET access = %v", fmOf(got)["access"])
	}
}

// An empty list would be dropped by the render and make the page
// public, so it is refused, as a name twice or one that cannot be a
// level are; the file is left as it was.
func TestSaveRefusesBadAccess(t *testing.T) {
	ts, repo := newTestServer(t)
	_, doc := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Members"}, "")
	etag := str(doc["etag"])
	before, _ := os.ReadFile(filepath.Join(repo.Dir(), "drafts", "members.md"))
	for name, access := range map[string][]string{
		"empty":    {},
		"twice":    {"basic", "basic"},
		"bad name": {"Basic Members"},
	} {
		code, out := doMap(t, ts, "PUT", "/api/pages/members", map[string]any{
			"frontmatter": map[string]any{"title": "Members", "access": access},
			"body":        "x\n",
		}, etag)
		if code != http.StatusBadRequest || !strings.Contains(str(out["error"]), "access") {
			t.Errorf("%s: %d %v, want 400 naming access", name, code, out)
		}
	}
	after, _ := os.ReadFile(filepath.Join(repo.Dir(), "drafts", "members.md"))
	if string(after) != string(before) {
		t.Errorf("a refused save changed the file:\n%s", after)
	}
}

// levelsAddon is the members' add-on: it serves the restricted pages,
// and has words for every page of its but the license.
const levelsAddon = "contract: 1\nrestricted: {dir: members}\npages:\n  - {role: subscribe, slug: join}\n  - {role: license, slug: terms}\n"

// withLevels gives the site the members' add-on, with words for its
// subscribe page.
func withLevels(t *testing.T, dir string) {
	t.Helper()
	writeAddon(t, dir, "populi", levelsAddon)
	p := filepath.Join(dir, "addons", "populi", "pages", "join.md")
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte("---\ntitle: Join\n---\n\nJoin.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSiteYAML(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// savePage creates a page and saves it with these levels.
func savePage(t *testing.T, ts *httptest.Server, title, slug string, access []string) {
	t.Helper()
	_, doc := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": title}, "")
	fm := map[string]any{"title": title}
	if access != nil {
		fm["access"] = access
	}
	if code, out := doMap(t, ts, "PUT", "/api/pages/"+slug, map[string]any{"frontmatter": fm, "body": "x\n"}, str(doc["etag"])); code != 200 {
		t.Fatalf("save %s: %d %v", slug, code, out)
	}
}

// /api/site says only what the editor needs of site.yaml; the levels
// are the add-on's.  A site.yaml as it was before add-ons says where
// membership went.
func TestSiteInfo(t *testing.T) {
	ts, repo := newTestServer(t)
	writeSiteYAML(t, repo.Dir(), "title: T\nbase_url: https://x.test\n")
	code, out := doMap(t, ts, "GET", "/api/site", nil, "")
	if _, has := out["levels"]; code != 200 || has || out["video"] == nil {
		t.Errorf("GET /api/site: %d %v", code, out)
	}
	writeSiteYAML(t, repo.Dir(), "title: T\nbase_url: https://x.test\naccess: [{name: basic}]\nmembership: {enabled: true}\n")
	if code, out := doMap(t, ts, "GET", "/api/site", nil, ""); code != 500 || !strings.Contains(str(out["error"]), "addons/populi") {
		t.Errorf("site.yaml membership: %d %v", code, out)
	}
	writeSiteYAML(t, repo.Dir(), "title: T\n")
	if code, out := doMap(t, ts, "GET", "/api/site", nil, ""); code != 500 || !strings.Contains(str(out["error"]), "base_url") {
		t.Errorf("broken site.yaml: %d %v", code, out)
	}
}

func TestListCarriesAccess(t *testing.T) {
	ts, repo := newTestServer(t)
	withLevels(t, repo.Dir())
	savePage(t, ts, "Members", "members", []string{"vip"})
	savePage(t, ts, "Open", "open", nil)
	code, raw := do(t, ts, "GET", "/api/pages", nil, "")
	if code != 200 {
		t.Fatalf("list: %d", code)
	}
	var items []map[string]any
	if err := json.Unmarshal(raw, &items); err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		access, has := it["access"]
		switch it["slug"] {
		case "members":
			if a, _ := access.([]any); len(a) != 1 || a[0] != "vip" {
				t.Errorf("members access = %v", access)
			}
		case "open":
			if has {
				t.Errorf("a public page has access %v", access)
			}
		}
	}
}

// A publish refuses a restricted page on a site with no add-on to serve
// it, and one of the add-on's pages restricted, before anything is
// published: the build would fail after it.  The names are the add-on's:
// its pre-publish hook says whether it knows them.
func TestPublishChecksAccess(t *testing.T) {
	ts, repo := newTestServer(t)
	savePage(t, ts, "Members", "members", []string{"basic"})
	if code, out := doMap(t, ts, "POST", "/api/pages/members/publish", nil, ""); code != http.StatusBadRequest ||
		!strings.Contains(str(out["error"]), "none of the site's add-ons serves the restricted pages") {
		t.Errorf("publish with no add-on: %d %v", code, out)
	}
	withLevels(t, repo.Dir())
	savePage(t, ts, "Join", "join", []string{"basic"})
	savePage(t, ts, "Gold", "gold", []string{"gold"})
	savePage(t, ts, "Open", "open", nil)
	if code, out := doMap(t, ts, "POST", "/api/pages/join/publish", nil, ""); code != http.StatusBadRequest ||
		!strings.Contains(str(out["error"]), "the subscribe page of populi") {
		t.Errorf("publish join: %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(repo.Dir(), "pages", "join.md")); !os.IsNotExist(err) {
		t.Errorf("join was published")
	}
	for _, slug := range []string{"members", "gold", "open"} {
		if code, out := doMap(t, ts, "POST", "/api/pages/"+slug+"/publish", nil, ""); code != 200 {
			t.Errorf("publish %s: %d %v", slug, code, out)
		}
	}
}

// A page of the add-on's it has no words for (the license) cannot be
// unpublished or deleted: every later build would stop.  One it has
// words for may go: the build writes the add-on's words instead.
func TestAddonPagesStayOnTheSite(t *testing.T) {
	ts, repo := newTestServer(t)
	withLevels(t, repo.Dir())
	for _, slug := range []string{"join", "terms"} {
		savePage(t, ts, slug, slug, nil)
		if code, out := doMap(t, ts, "POST", "/api/pages/"+slug+"/publish", nil, ""); code != 200 {
			t.Fatalf("publish %s: %d %v", slug, code, out)
		}
	}
	if code, out := doMap(t, ts, "POST", "/api/pages/terms/unpublish", nil, ""); code != http.StatusConflict ||
		!strings.Contains(str(out["error"]), "the license page of populi, which has no words of its own") {
		t.Errorf("unpublish terms: %d %v", code, out)
	}
	if code, out := doMap(t, ts, "DELETE", "/api/pages/terms", nil, ""); code != http.StatusConflict ||
		!strings.Contains(str(out["error"]), "before this one is deleted") {
		t.Errorf("delete terms: %d %v", code, out)
	}
	if _, err := os.Stat(filepath.Join(repo.Dir(), "pages", "terms.md")); err != nil {
		t.Errorf("terms is not live: %v", err)
	}
	if code, out := doMap(t, ts, "POST", "/api/pages/join/unpublish", nil, ""); code != 200 {
		t.Errorf("unpublish join: %d %v", code, out)
	}
	if code, out := doMap(t, ts, "DELETE", "/api/pages/join", nil, ""); code != 200 && code != 204 {
		t.Errorf("delete join: %d %v", code, out)
	}
}
