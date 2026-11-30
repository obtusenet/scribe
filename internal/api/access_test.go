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

const levelsSite = "title: T\nbase_url: https://x.test\ntheme: basic\naccess:\n  - name: basic\n    label: Basic members\n  - name: vip\n    includes: [basic]\nsubscribe: join\n"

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

func TestSiteLevels(t *testing.T) {
	ts, repo := newTestServer(t)
	writeSiteYAML(t, repo.Dir(), levelsSite)
	code, out := doMap(t, ts, "GET", "/api/site", nil, "")
	if code != 200 {
		t.Fatalf("GET /api/site: %d %v", code, out)
	}
	levels, _ := out["levels"].([]any)
	if len(levels) != 2 || out["subscribe"] != "join" {
		t.Fatalf("site = %v", out)
	}
	basic, _ := levels[0].(map[string]any)
	vip, _ := levels[1].(map[string]any)
	if basic["name"] != "basic" || basic["label"] != "Basic members" || basic["dir"] != "basic" {
		t.Errorf("basic = %v", basic)
	}
	if vip["label"] != "vip" || vip["dir"] != "vip" || len(vip["includes"].([]any)) != 1 {
		t.Errorf("vip = %v", vip)
	}

	// No levels: an empty list, and the default subscribe slug.
	writeSiteYAML(t, repo.Dir(), "title: T\nbase_url: https://x.test\n")
	_, out = doMap(t, ts, "GET", "/api/site", nil, "")
	if l, ok := out["levels"].([]any); !ok || len(l) != 0 || out["subscribe"] != "subscribe" {
		t.Errorf("no levels: %v", out)
	}

	// A site.yaml that does not load says why.
	writeSiteYAML(t, repo.Dir(), "title: T\n")
	if code, out := doMap(t, ts, "GET", "/api/site", nil, ""); code != 500 || !strings.Contains(str(out["error"]), "base_url") {
		t.Errorf("broken site.yaml: %d %v", code, out)
	}
}

func TestListCarriesAccess(t *testing.T) {
	ts, repo := newTestServer(t)
	writeSiteYAML(t, repo.Dir(), levelsSite)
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

// A publish refuses a level the site does not have, and a members page
// as the subscribe page, before anything is published: the build would
// fail after it.
func TestPublishChecksAccess(t *testing.T) {
	ts, repo := newTestServer(t)
	writeSiteYAML(t, repo.Dir(), levelsSite)
	savePage(t, ts, "Gold", "gold", []string{"gold"})
	savePage(t, ts, "Join", "join", []string{"basic"})
	savePage(t, ts, "Members", "members", []string{"basic"})
	savePage(t, ts, "Open", "open", nil)

	for slug, want := range map[string]string{
		"gold": `"gold", which is not a level`,
		"join": "subscribe page",
	} {
		code, out := doMap(t, ts, "POST", "/api/pages/"+slug+"/publish", nil, "")
		if code != http.StatusBadRequest || !strings.Contains(str(out["error"]), want) {
			t.Errorf("publish %s: %d %v, want 400 saying %q", slug, code, out, want)
		}
		if _, err := os.Stat(filepath.Join(repo.Dir(), "pages", slug+".md")); !os.IsNotExist(err) {
			t.Errorf("%s was published", slug)
		}
	}
	for _, slug := range []string{"members", "open"} {
		if code, out := doMap(t, ts, "POST", "/api/pages/"+slug+"/publish", nil, ""); code != 200 {
			t.Errorf("publish %s: %d %v", slug, code, out)
		}
	}

	// A public page publishes even when site.yaml does not load: it needs
	// nothing of it.  A members page says why it cannot.
	writeSiteYAML(t, repo.Dir(), "title: T\n")
	savePage(t, ts, "Second", "second", nil)
	if code, out := doMap(t, ts, "POST", "/api/pages/second/publish", nil, ""); code != 200 {
		t.Errorf("publish a public page with a broken site.yaml: %d %v", code, out)
	}
	savePage(t, ts, "Third", "third", []string{"basic"})
	if code, out := doMap(t, ts, "POST", "/api/pages/third/publish", nil, ""); code != 500 || !strings.Contains(str(out["error"]), "base_url") {
		t.Errorf("publish a members page with a broken site.yaml: %d %v", code, out)
	}
}
