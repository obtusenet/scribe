// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"net/http"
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
