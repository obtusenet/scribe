// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const populiAddon = "contract: 1\nfrontmatter: [plan]\nrestricted: {dir: club}\npages:\n  - {role: signin, slug: signin}\n"

func writeAddon(t *testing.T, dir, name, body string) {
	t.Helper()
	d := filepath.Join(dir, "addons", name)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d, "addon.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A save keeps the page's add-on blocks when the request has none, and
// takes them when it has; a block the site cannot take is refused.
func TestSaveKeepsAddonBlocks(t *testing.T) {
	ts, repo := newTestServer(t)
	writeAddon(t, repo.Dir(), "populi", populiAddon)
	_, doc := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "P"}, "")
	etag := str(doc["etag"])
	save := func(fm map[string]any) (int, map[string]any) {
		code, out := doMap(t, ts, "PUT", "/api/pages/p", map[string]any{"frontmatter": fm, "body": "x\n"}, etag)
		if code == 200 {
			etag = str(out["etag"])
		}
		return code, out
	}
	if code, out := save(map[string]any{"title": "P", "addons": map[string]any{"populi": map[string]any{"plan": "gold"}}}); code != 200 {
		t.Fatalf("save with a block: %d %v", code, out)
	}
	if code, out := save(map[string]any{"title": "P again"}); code != 200 {
		t.Fatalf("save without: %d %v", code, out)
	}
	raw, _ := repo.ReadWorking("p")
	if !strings.Contains(string(raw), "title: P again") || !strings.Contains(string(raw), "populi:\n    plan: gold\n") {
		t.Errorf("the block was not kept:\n%s", raw)
	}
	for want, fm := range map[string]map[string]any{
		"the site has no add-on comments": {"title": "P", "addons": map[string]any{"comments": map[string]any{"open": true}}},
		"populi declares no such key":     {"title": "P", "addons": map[string]any{"populi": map[string]any{"price": 3}}},
	} {
		if code, out := save(fm); code != 400 || !strings.Contains(str(out["error"]), want) {
			t.Errorf("%d %v, want 400 %q", code, out, want)
		}
	}
}

// With an add-on serving the restricted pages, a page's names are the
// add-on's: published whatever they are, to its directory, and hooks
// are told where.  Its own pages must stay public.
func TestPublishWithRestrictedAddon(t *testing.T) {
	h := newHookSite(t, map[string]string{"post-publish": "#!/bin/sh\necho \"$SCRIBE_RESTRICTED|$SCRIBE_URL\" >> env.txt\n"})
	writeAddon(t, h.dir, "populi", populiAddon)
	savePage(t, h.ts, "G", "g", []string{"gold"})
	if code, doc := doMap(t, h.ts, "POST", "/api/pages/g/publish", nil, ""); code != 200 {
		t.Fatalf("publish: %d %v", code, doc)
	}
	if got := h.file("env.txt"); got != "club|https://site.test/club/g.html\n" {
		t.Errorf("the hook was told %q", got)
	}
	savePage(t, h.ts, "Signin", "signin", []string{"gold"})
	if code, doc := doMap(t, h.ts, "POST", "/api/pages/signin/publish", nil, ""); code != 400 || !strings.Contains(str(doc["error"]), "the signin page of populi") {
		t.Errorf("an add-on's page, restricted: %d %v", code, doc)
	}
	// And beside site.yaml membership: refused.
	os.WriteFile(filepath.Join(h.dir, "site.yaml"), []byte("title: T\nbase_url: https://site.test/\naccess: [{name: gold}]\nmembership: {enabled: true}\n"), 0o644)
	if code, doc := doMap(t, h.ts, "POST", "/api/pages/g/publish", nil, ""); code != 500 || !strings.Contains(str(doc["error"]), "one of the two") {
		t.Errorf("both: %d %v", code, doc)
	}
}

// The editor is told the restricted add-on and every field.
func TestAddonsFields(t *testing.T) {
	ts, repo := newTestServer(t)
	if code, out := doMap(t, ts, "GET", "/api/addons", nil, ""); code != 200 || out["restricted"] != "" || len(out["fields"].([]any)) != 0 {
		t.Errorf("no add-ons: %d %v", code, out)
	}
	writeAddon(t, repo.Dir(), "populi", "contract: 1\nfrontmatter: [plan]\nrestricted: {dir: club}\nfields:\n"+
		"  - {key: access, choices: /membership/api/levels, info: /membership/api/describe}\n"+
		"  - {key: populi.plan, label: Plan, kind: checks, choices: /membership/api/plans}\n")
	code, out := doMap(t, ts, "GET", "/api/addons", nil, "")
	fields, _ := out["fields"].([]any)
	if code != 200 || out["restricted"] != "populi" || len(fields) != 2 {
		t.Fatalf("%d %v", code, out)
	}
	f := fields[1].(map[string]any)
	if f["addon"] != "populi" || f["key"] != "populi.plan" || f["kind"] != "checks" || f["label"] != "Plan" || f["choices"] != "/membership/api/plans" {
		t.Errorf("field %v", f)
	}
	writeAddon(t, repo.Dir(), "populi", "contract: 7\n")
	if code, out := doMap(t, ts, "GET", "/api/addons", nil, ""); code != 500 || !strings.Contains(str(out["error"]), "a newer scribe") {
		t.Errorf("a bad add-on: %d %v", code, out)
	}
}
