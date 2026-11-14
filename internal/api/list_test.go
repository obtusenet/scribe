// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"testing"
)

// The page list carries what the editor filters by: the author and the
// tags, left out when a page has none.
func TestListHasAuthorAndTags(t *testing.T) {
	ts, _ := newTestServer(t)
	_, a := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "A"}, "")
	doMap(t, ts, "PUT", "/api/pages/a", map[string]any{
		"frontmatter": map[string]any{"title": "A", "author": " Tess ", "tags": []string{"go", "web"}},
		"body":        "a\n",
	}, str(a["etag"]))
	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "B"}, "")

	_, body := doRaw(t, ts, "GET", "/api/pages", "")
	var list []map[string]any
	if err := json.Unmarshal([]byte(body), &list); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	bySlug := map[string]map[string]any{}
	for _, p := range list {
		bySlug[str(p["slug"])] = p
	}
	if got := bySlug["a"]["author"]; got != "Tess" {
		t.Errorf("author = %v", got)
	}
	if tags, _ := bySlug["a"]["tags"].([]any); len(tags) != 2 || tags[0] != "go" || tags[1] != "web" {
		t.Errorf("tags = %v", bySlug["a"]["tags"])
	}
	for _, k := range []string{"author", "tags"} {
		if _, ok := bySlug["b"][k]; ok {
			t.Errorf("a page with no %s has one in the list: %v", k, bySlug["b"])
		}
	}
}
