// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A content repository with a live page, a draft, and an assets
// directory holding a file the page refers to and one it does not.
func draftRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mkdir := func(p string) {
		if err := os.MkdirAll(filepath.Join(dir, p), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p, body string) {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mkdir("pages")
	mkdir("drafts")
	mkdir("assets/live")
	mkdir("assets/draft")
	mkdir("themes/t/templates")

	write("site.yaml", "title: T\nbase_url: https://example.com\ntheme: t\n")
	write("themes/t/theme.yaml", "name: T\ntypes:\n  - name: page\n    label: Page\n")
	write("themes/t/templates/page.html",
		"<!DOCTYPE html><html><body><h1>{{.Page.Title}}</h1>{{.Page.Content}}</body></html>")
	write("themes/t/templates/index.html", "<html><body>{{range .Pages}}{{.Title}}{{end}}</body></html>")
	write("themes/t/templates/feed.xml.tmpl", "<rss>{{range .Items}}<item>{{.Title}}</item>{{end}}</rss>")
	write("themes/t/templates/sitemap.xml.tmpl", "<urlset>{{range .Pages}}<url>{{.Slug}}</url>{{end}}</urlset>")

	write("pages/live.md", "---\ntitle: Live\npublished: true\ndate: 2026-01-01T00:00:00Z\n---\n\n"+
		"Live body with ![pic](/assets/live/aaaa-pic.png).\n")
	write("drafts/secret.md", "---\ntitle: Secret\npublished: false\ndate: 2026-01-01T00:00:00Z\n---\n\n"+
		"Not for the site.\n")
	write("assets/live/aaaa-pic.png", "PNG")
	write("assets/live/zzzz-unused.png", "PNG")
	write("assets/draft/bbbb-draft.png", "PNG")
	return dir
}

func TestDraftsAreNeverBuilt(t *testing.T) {
	content := draftRepo(t)
	out := filepath.Join(t.TempDir(), "site")
	if err := Run(content, out); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "secret.html")); !os.IsNotExist(err) {
		t.Error("the draft was built")
	}
	if _, err := os.Stat(filepath.Join(out, "live.html")); err != nil {
		t.Errorf("the live page was not built: %v", err)
	}
	idx, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(idx), "Secret") {
		t.Errorf("the draft is in the index:\n%s", idx)
	}
}

func TestOnlyReferencedAssetsAreCopied(t *testing.T) {
	content := draftRepo(t)
	out := filepath.Join(t.TempDir(), "site")
	if err := Run(content, out); err != nil {
		t.Fatalf("Run: %v", err)
	}
	// The file the live page refers to is there.
	if _, err := os.Stat(filepath.Join(out, "assets/live/aaaa-pic.png")); err != nil {
		t.Errorf("the referenced asset is missing: %v", err)
	}
	// A file nothing refers to is not.
	if _, err := os.Stat(filepath.Join(out, "assets/live/zzzz-unused.png")); !os.IsNotExist(err) {
		t.Error("an asset nothing refers to was copied")
	}
	// Nor is one that belongs to a draft: a draft's uploads must not
	// reach the published site.
	if _, err := os.Stat(filepath.Join(out, "assets/draft/bbbb-draft.png")); !os.IsNotExist(err) {
		t.Error("a draft's asset was copied")
	}
}
