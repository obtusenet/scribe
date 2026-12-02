// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"fmt"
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

const levelsSite = "title: T\nbase_url: https://x.test\ntheme: basic\naccess:\n  - name: basic\n    label: Basic members\n  - name: vip\n    includes: [basic]\nmembership:\n  enabled: true\n  subscribe: join\n  license: terms\n"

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
	m, _ := out["membership"].(map[string]any)
	pages, _ := m["pages"].([]any)
	var roles []string
	for _, p := range pages {
		pm, _ := p.(map[string]any)
		roles = append(roles, fmt.Sprint(str(pm["role"]), "=", str(pm["slug"]), " ", pm["builtin"]))
	}
	if m["dir"] != "members" {
		t.Errorf("membership dir = %v", m["dir"])
	}
	if mail, _ := m["mail"].(map[string]any); mail == nil || len(mail["types"].([]any)) != 0 {
		t.Errorf("membership mail = %v, want no types", m["mail"])
	}
	// Nothing published: every page but the license is scribe's own.
	if m["enabled"] != true || strings.Join(roles, ", ") != "signin=signin true, signout=signout true, manage=account true, subscribe=join true, license=terms false" {
		t.Errorf("membership = %v", m)
	}
	basic, _ := levels[0].(map[string]any)
	vip, _ := levels[1].(map[string]any)
	// A level has no directory since 0.28.0, and says none.
	if _, has := basic["dir"]; basic["name"] != "basic" || basic["label"] != "Basic members" || has {
		t.Errorf("basic = %v", basic)
	}
	if vip["label"] != "vip" || len(vip["includes"].([]any)) != 1 {
		t.Errorf("vip = %v", vip)
	}

	// No levels: an empty list, no subscribe page, membership off.
	writeSiteYAML(t, repo.Dir(), "title: T\nbase_url: https://x.test\n")
	_, out = doMap(t, ts, "GET", "/api/site", nil, "")
	m, _ = out["membership"].(map[string]any)
	if l, ok := out["levels"].([]any); !ok || len(l) != 0 || out["subscribe"] != "" || m["enabled"] != false {
		t.Errorf("no levels: %v", out)
	}
	if p, ok := m["pages"].([]any); !ok || len(p) != 0 {
		t.Errorf("no levels: membership pages %v", m["pages"])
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
// as one of the pages membership names, before anything is published:
// the build would fail after it.
func TestPublishChecksAccess(t *testing.T) {
	ts, repo := newTestServer(t)
	writeSiteYAML(t, repo.Dir(), levelsSite)
	savePage(t, ts, "Gold", "gold", []string{"gold"})
	savePage(t, ts, "Join", "join", []string{"basic"})
	savePage(t, ts, "Terms", "terms", []string{"vip"})
	savePage(t, ts, "Members", "members", []string{"basic"})
	savePage(t, ts, "Open", "open", nil)

	for slug, want := range map[string]string{
		"gold":  `"gold", which is not a level`,
		"join":  "the subscribe page (site.yaml membership)",
		"terms": "the license page (site.yaml membership)",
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

// The license page cannot be unpublished or deleted while membership is
// on: every later build would stop.  With membership off it is a page
// like any other.  The other pages membership names may go: the build
// writes scribe's own words instead, which /api/site says.
func TestMemberPagesStayOnTheSite(t *testing.T) {
	ts, repo := newTestServer(t)
	writeSiteYAML(t, repo.Dir(), levelsSite)
	builtin := func(role string) any {
		t.Helper()
		_, out := doMap(t, ts, "GET", "/api/site", nil, "")
		m, _ := out["membership"].(map[string]any)
		pages, _ := m["pages"].([]any)
		for _, p := range pages {
			if pm, _ := p.(map[string]any); pm["role"] == role {
				return pm["builtin"]
			}
		}
		t.Fatalf("no %s page in %v", role, out)
		return nil
	}
	for _, slug := range []string{"join", "terms"} {
		savePage(t, ts, slug, slug, nil)
		if code, out := doMap(t, ts, "POST", "/api/pages/"+slug+"/publish", nil, ""); code != 200 {
			t.Fatalf("publish %s: %d %v", slug, code, out)
		}
	}
	if b := builtin("subscribe"); b != false {
		t.Errorf("subscribe published: builtin %v", b)
	}

	if code, out := doMap(t, ts, "POST", "/api/pages/terms/unpublish", nil, ""); code != http.StatusConflict ||
		!strings.Contains(str(out["error"]), "license page (site.yaml membership)") {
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
	if b := builtin("subscribe"); b != true {
		t.Errorf("subscribe unpublished: builtin %v", b)
	}
	if code, out := doMap(t, ts, "DELETE", "/api/pages/join", nil, ""); code != 200 && code != 204 {
		t.Errorf("delete join: %d %v", code, out)
	}
	if b := builtin("license"); b != false {
		t.Errorf("the license: builtin %v", b)
	}

	writeSiteYAML(t, repo.Dir(), strings.Replace(levelsSite, "enabled: true", "enabled: false", 1))
	if code, out := doMap(t, ts, "POST", "/api/pages/terms/unpublish", nil, ""); code != 200 {
		t.Errorf("unpublish terms with membership off: %d %v", code, out)
	}
}
