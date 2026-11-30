// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Flags mark a page for the theme.  A template asks for them; they make
// no tag page, tag link or feed category.
func TestFlagsAreForTemplatesOnly(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), dir)
	// A flag in flags:, and one written "#name" in tags (quoted, since a
	// bare # starts a YAML comment).
	page := "---\ntitle: Pinned\npublished: true\ndate: 2026-02-01T00:00:00Z\nupdated: 2026-02-01T00:00:00Z\n" +
		"tags:\n  - harbour\n  - \"#Featured\"\nflags:\n  - pinned\n---\n\nBody.\n"
	if err := os.WriteFile(filepath.Join(dir, "pages", "pinned.md"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(dir, "themes", "test", "templates")
	appendTo(t, filepath.Join(tpl, "page.html"),
		`FLAGS:{{range .Page.Flags}}[{{.}}]{{end}} HAS:{{.Page.HasFlag "#FEATURED"}} NOT:{{.Page.HasFlag "other"}}`)
	appendTo(t, filepath.Join(tpl, "index.html"),
		`WITH:{{range withflag .Pages "featured"}}{{.Slug}};{{end}} WITHOUT:{{range withoutflag .Pages "Featured"}}{{.Slug}};{{end}}`)
	appendTo(t, filepath.Join(tpl, "feed.xml.tmpl"),
		`<!-- FEEDWITHOUT:{{range withoutflag .Items "pinned"}}{{.Slug}};{{end}} -->`)

	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatalf("Run: %v", err)
	}

	pinned := read(t, out, "pinned.html")
	for _, want := range []string{"FLAGS:[pinned][featured]", "HAS:true", "NOT:false", "/tags/harbour.html"} {
		if !strings.Contains(pinned, want) {
			t.Errorf("pinned.html lacks %q:\n%s", want, pinned)
		}
	}
	if strings.Contains(pinned, "/tags/featured") || strings.Contains(pinned, "/tags/pinned") {
		t.Errorf("a flag is linked as a tag:\n%s", pinned)
	}
	index := read(t, out, "index.html")
	if !strings.Contains(index, "WITH:pinned; ") {
		t.Errorf("withflag: %s", index)
	}
	if w := index[strings.Index(index, "WITHOUT:"):]; strings.Contains(w, "pinned;") || !strings.Contains(w, "hello;") {
		t.Errorf("withoutflag: %s", w)
	}
	for _, f := range []string{"featured", "pinned", "-featured"} {
		if _, err := os.Stat(filepath.Join(out, "tags", f+".html")); !os.IsNotExist(err) {
			t.Errorf("a flag made the tag page tags/%s.html", f)
		}
	}
	feed := read(t, out, "feed.xml")
	if strings.Contains(feed, "<category>featured") || strings.Contains(feed, "<category>pinned") {
		t.Errorf("a flag is a feed category:\n%s", feed)
	}
	if !strings.Contains(feed, "FEEDWITHOUT:") || strings.Contains(feed[strings.Index(feed, "FEEDWITHOUT:"):], "pinned;") {
		t.Errorf("withoutflag in the feed:\n%s", feed)
	}
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, []byte("\n"+text+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
}
