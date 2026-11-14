// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Tags drive the build: one index page per tag, listing the pages that
// carry it, and the tags are available to every template.

func TestTagPagesAreGenerated(t *testing.T) {
	out := filepath.Join(t.TempDir(), "site")
	if err := Run(filepath.Join("testdata", "site"), out); err != nil {
		t.Fatalf("Run: %v", err)
	}

	tagPage := filepath.Join(out, "tags", "getting-started.html")
	raw, err := os.ReadFile(tagPage)
	if err != nil {
		t.Fatalf("tag page missing: %v", err)
	}
	html := string(raw)
	if !strings.Contains(html, "getting-started") {
		t.Errorf("tag page does not name the tag:\n%s", html)
	}
	if !strings.Contains(html, `href="/hello.html"`) {
		t.Errorf("tag page does not link the tagged page:\n%s", html)
	}
	// A page without the tag must not be listed.
	if strings.Contains(html, `href="/untagged.html"`) {
		t.Errorf("untagged page leaked into the tag page:\n%s", html)
	}
}

func TestTagsAreAvailableToTemplates(t *testing.T) {
	out := filepath.Join(t.TempDir(), "site")
	if err := Run(filepath.Join("testdata", "site"), out); err != nil {
		t.Fatalf("Run: %v", err)
	}
	// The index template lists every tag.
	index := read(t, out, "index.html")
	if !strings.Contains(index, "/tags/getting-started.html") {
		t.Errorf("index does not list the tags:\n%s", index)
	}
	// The page template shows the page's own tags.
	hello := read(t, out, "hello.html")
	if !strings.Contains(hello, "/tags/getting-started.html") {
		t.Errorf("page does not show its tags:\n%s", hello)
	}
}

func TestTagsAppearInFeed(t *testing.T) {
	out := filepath.Join(t.TempDir(), "site")
	if err := Run(filepath.Join("testdata", "site"), out); err != nil {
		t.Fatalf("Run: %v", err)
	}
	feed := read(t, out, "feed.xml")
	if !strings.Contains(feed, "<category>getting-started</category>") {
		t.Errorf("feed has no tag categories:\n%s", feed)
	}
}

func TestUnpublishedPagesDoNotCreateTagPages(t *testing.T) {
	// The draft page carries a tag; it must not produce a tag page.
	out := filepath.Join(t.TempDir(), "site")
	if err := Run(filepath.Join("testdata", "site"), out); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "tags", "draft-only.html")); !os.IsNotExist(err) {
		t.Error("an unpublished page produced a tag page")
	}
}
