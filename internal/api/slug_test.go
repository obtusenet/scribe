// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The slug is the page's filename. The client may override it, which
// renames the page (and its assets) in one commit.

func TestSaveWithNewSlugRenames(t *testing.T) {
	ts, repo := newTestServer(t)

	code, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Original"}, "")
	if code != 201 {
		t.Fatalf("create: %d", code)
	}
	oldSlug := created["slug"].(string)
	etag := created["etag"].(string)

	code, saved := doMap(t, ts, "PUT", "/api/pages/"+oldSlug, map[string]any{
		"frontmatter": map[string]any{"title": "Original"},
		"body":        "Body text.\n",
		"slug":        "renamed",
	}, etag)
	if code != 200 {
		t.Fatalf("save: %d (%v)", code, saved)
	}
	if saved["slug"] != "renamed" {
		t.Errorf("slug = %v, want renamed", saved["slug"])
	}
	// A save writes the working copy; nothing is on the site until the
	// page is published.
	if _, err := os.Stat(filepath.Join(repo.Dir(), "drafts", "renamed.md")); err != nil {
		t.Errorf("new working copy missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo.Dir(), "drafts", oldSlug+".md")); !os.IsNotExist(err) {
		t.Error("old working copy still present")
	}
	// The content moved with the page.
	raw, err := os.ReadFile(filepath.Join(repo.Dir(), "drafts", "renamed.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "Body text.") {
		t.Errorf("content lost: %q", raw)
	}
}

func TestSaveWithNewSlugUpdatesAssetPaths(t *testing.T) {
	ts, repo := newTestServer(t)

	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "With Asset"}, "")
	oldSlug := created["slug"].(string)
	etag := created["etag"].(string)

	// Upload an asset, then rename the page.
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", "a.png")
	if err != nil {
		t.Fatal(err)
	}
	part.Write([]byte("fake-png-bytes"))
	mw.Close()
	req, err := http.NewRequest("POST", ts.URL+"/api/assets?slug="+oldSlug, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Forwarded-User", "alice")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("upload: %d", resp.StatusCode)
	}

	code, _ := doMap(t, ts, "PUT", "/api/pages/"+oldSlug, map[string]any{
		"frontmatter": map[string]any{"title": "With Asset"},
		"body":        "x\n",
		"slug":        "moved",
	}, etag)
	if code != 200 {
		t.Fatalf("save: %d", code)
	}
	if _, err := os.Stat(filepath.Join(repo.Dir(), "assets", "moved")); err != nil {
		t.Errorf("assets did not follow the rename: %v", err)
	}
}

func TestSaveWithTakenSlugIsConflict(t *testing.T) {
	ts, _ := newTestServer(t)

	_, one := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "One"}, "")
	_, two := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Two"}, "")
	oneSlug := one["slug"].(string)
	twoSlug := two["slug"].(string)

	code, _ := doMap(t, ts, "PUT", "/api/pages/"+oneSlug, map[string]any{
		"frontmatter": map[string]any{"title": "One"},
		"body":        "x\n",
		"slug":        twoSlug,
	}, one["etag"].(string))
	if code != 409 {
		t.Fatalf("expected 409 for a taken slug, got %d", code)
	}
}

func TestSaveWithInvalidSlugIsBadRequest(t *testing.T) {
	ts, _ := newTestServer(t)
	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Page"}, "")
	code, _ := doMap(t, ts, "PUT", "/api/pages/"+created["slug"].(string), map[string]any{
		"frontmatter": map[string]any{"title": "Page"},
		"body":        "x\n",
		"slug":        "Not A Slug",
	}, created["etag"].(string))
	if code != 400 {
		t.Fatalf("expected 400 for an invalid slug, got %d", code)
	}
}

func TestCreateUsesExplicitSlug(t *testing.T) {
	ts, _ := newTestServer(t)
	code, created := doMap(t, ts, "POST", "/api/pages", map[string]any{
		"title": "Some Title",
		"slug":  "my-own-slug",
	}, "")
	if code != 201 {
		t.Fatalf("create: %d", code)
	}
	if created["slug"] != "my-own-slug" {
		t.Errorf("slug = %v, want my-own-slug", created["slug"])
	}
}

func TestCreateNormalizesExplicitSlug(t *testing.T) {
	ts, _ := newTestServer(t)
	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{
		"title": "Some Title",
		"slug":  "My Own Slug",
	}, "")
	if created["slug"] != "my-own-slug" {
		t.Errorf("slug = %v, want my-own-slug", created["slug"])
	}
}

func TestCreateDerivesSlugFromTitle(t *testing.T) {
	ts, _ := newTestServer(t)
	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "My Great Page"}, "")
	if created["slug"] != "my-great-page" {
		t.Errorf("slug = %v, want my-great-page", created["slug"])
	}
}

// ------------------------------------------------------------------- tags

func TestRenameRewritesAssetReferences(t *testing.T) {
	ts, repo := newTestServer(t)
	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Pictures"}, "")
	oldSlug := created["slug"].(string)

	code, _ := doMap(t, ts, "PUT", "/api/pages/"+oldSlug, map[string]any{
		"frontmatter": map[string]any{"title": "Pictures"},
		"body":        "![pic](/assets/" + oldSlug + "/abc123-pic.png)\n",
		"slug":        "gallery",
	}, created["etag"].(string))
	if code != 200 {
		t.Fatalf("save: %d", code)
	}
	raw, err := os.ReadFile(filepath.Join(repo.Dir(), "drafts", "gallery.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "/assets/gallery/abc123-pic.png") {
		t.Errorf("asset reference not rewritten:\n%s", raw)
	}
	if strings.Contains(string(raw), "/assets/"+oldSlug+"/") {
		t.Errorf("stale asset reference remains:\n%s", raw)
	}
}

func TestTagsRoundTrip(t *testing.T) {
	ts, _ := newTestServer(t)
	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Tagged"}, "")

	code, saved := doMap(t, ts, "PUT", "/api/pages/"+created["slug"].(string), map[string]any{
		"frontmatter": map[string]any{
			"title": "Tagged",
			"tags":  []string{"Web Dev", "go"},
		},
		"body": "x\n",
	}, created["etag"].(string))
	if code != 200 {
		t.Fatalf("save: %d", code)
	}
	fm := saved["frontmatter"].(map[string]any)
	tags, ok := fm["tags"].([]any)
	if !ok || len(tags) != 2 {
		t.Fatalf("tags = %v", fm["tags"])
	}
	if tags[0] != "web-dev" || tags[1] != "go" {
		t.Errorf("tags = %v, want [web-dev go]", tags)
	}

	// And they are readable back.
	_, got := doMap(t, ts, "GET", "/api/pages/"+created["slug"].(string), nil, "")
	gotFM := got["frontmatter"].(map[string]any)
	if gotFM["tags"] == nil {
		t.Error("tags missing from the stored document")
	}
}

func TestTagsCannotChangePublished(t *testing.T) {
	ts, _ := newTestServer(t)
	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "P"}, "")
	_, saved := doMap(t, ts, "PUT", "/api/pages/"+created["slug"].(string), map[string]any{
		"frontmatter": map[string]any{
			"title":     "P",
			"published": true,
			"tags":      []string{"x"},
		},
		"body": "x\n",
	}, created["etag"].(string))
	fm := saved["frontmatter"].(map[string]any)
	if fm["published"] == true {
		t.Error("published must not be settable through a save")
	}
}
