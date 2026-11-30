// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"bytes"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files from build output")

func TestBuild(t *testing.T) {
	out := filepath.Join(t.TempDir(), "site")
	if err := Run(filepath.Join("testdata", "site"), out); err != nil {
		t.Fatalf("Run: %v", err)
	}

	goldenFile(t, out, "index.html")
	goldenFile(t, out, "hello.html")
	goldenFile(t, out, "raw.html")

	// Unpublished page must not appear anywhere.
	if _, err := os.Stat(filepath.Join(out, "draft.html")); !os.IsNotExist(err) {
		t.Errorf("draft.html must not be generated")
	}
	feed := read(t, out, "feed.xml")
	sitemap := read(t, out, "sitemap.xml")
	for _, blob := range []string{feed, sitemap, read(t, out, "index.html")} {
		if strings.Contains(blob, "draft") {
			t.Errorf("draft leaked into output: %s", blob)
		}
	}

	// Raw HTML must never pass through: goldmark sanitizes by omission.
	if strings.Contains(read(t, out, "raw.html"), "<script>alert") {
		t.Errorf("raw HTML passed through unescaped")
	}
	if !strings.Contains(read(t, out, "raw.html"), "<!-- raw HTML omitted -->") {
		t.Errorf("raw HTML not sanitized as expected")
	}

	// Markdown subset features must render.
	hello := read(t, out, "hello.html")
	for _, want := range []string{
		"<strong>bold</strong>", "<em>italic</em>", "<del>strike</del>",
		"<code>code</code>", "<table>", "<ul>\n<li>one", "<blockquote>",
		"<hr>", "<h2 id=", "alt=\"img\"",
	} {
		if !strings.Contains(hello, want) {
			t.Errorf("hello.html missing render of %q", want)
		}
	}
	if !strings.Contains(hello, `type="checkbox"`) || !strings.Contains(hello, "checked") {
		t.Errorf("task list not rendered:\n%s", hello)
	}
	// fence containing --- must survive intact
	if !strings.Contains(hello, "---\nfence with delimiter line") {
		t.Errorf("code fence content damaged")
	}

	// Feed specifics.
	if !strings.Contains(feed, "<content:encoded><![CDATA[") ||
		!strings.Contains(feed, "<pubDate>Mon, 19 Oct 2026") {
		t.Errorf("feed missing cdata/pubDate:\n%s", feed)
	}
	if strings.Count(feed, "<item>") != 3 {
		t.Errorf("feed should contain 3 published items:\n%s", feed)
	}

	// Sitemap specifics.
	if !strings.Contains(sitemap, "https://example.test/hello.html") ||
		!strings.Contains(sitemap, "https://example.test/") {
		t.Errorf("sitemap URLs wrong:\n%s", sitemap)
	}

	// Assets copied for published pages.
	if _, err := os.Stat(filepath.Join(out, "assets", "hello", "dummy.png")); err != nil {
		t.Errorf("assets not copied: %v", err)
	}

	// Output must be a plain dir tree (atomic swap completed, no temps left).
	for _, leftover := range []string{".tmp", ".old"} {
		if _, err := os.Stat(out + leftover); !os.IsNotExist(err) {
			t.Errorf("swap leftover %s exists", out+leftover)
		}
	}
}

func TestBuildFailsOnUnknownTemplate(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), dir)
	p := filepath.Join(dir, "pages", "one.md")
	raw := "---\ntitle: One\npublished: true\ndate: 2026-01-01T00:00:00Z\nupdated: 2026-01-01T00:00:00Z\ntemplate: nope\n---\n\nBody.\n"
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Run(dir, filepath.Join(dir, "out"))
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("expected unknown-template error, got %v", err)
	}
}

func TestBuildFailsOnUnknownNavSlug(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), dir)
	p := filepath.Join(dir, "site.yaml")
	if err := os.WriteFile(p, []byte("title: T\nbase_url: https://x.test\ntheme: test\nnav: [ghost]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err := Run(dir, filepath.Join(dir, "out"))
	if err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("expected unknown-nav error, got %v", err)
	}
}

// A key of site.yaml scribe does not know is logged on every build, and
// the site is built all the same.
func TestBuildWarnsOfUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), dir)
	p := filepath.Join(dir, "site.yaml")
	if err := os.WriteFile(p, []byte("title: T\nbase_url: https://x.test\ntheme: test\ncolour: blue\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var warned []string
	defer func(w func(string, ...any)) { Warn = w }(Warn)
	Warn = func(format string, args ...any) { warned = append(warned, fmt.Sprintf(format, args...)) }
	if err := Run(dir, filepath.Join(dir, "out")); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], `unknown key "colour"`) {
		t.Errorf("warned %q", warned)
	}
}

func goldenFile(t *testing.T, out, name string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(out, name))
	if err != nil {
		t.Fatal(err)
	}
	gp := filepath.Join("testdata", "golden", name)
	if *update {
		if err := os.MkdirAll(filepath.Dir(gp), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(gp, got, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("updated golden %s", name)
		return
	}
	want, err := os.ReadFile(gp)
	if err != nil {
		t.Fatalf("missing golden %s (run: go test ./internal/build/ -update)", gp)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("golden mismatch %s;\ngot:\n%s", name, got)
	}
}

func read(t *testing.T, out, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(out, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := fs.WalkDir(os.DirFS(src), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(dst, p)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(filepath.Join(src, p))
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(fmt.Errorf("copyTree: %w", err))
	}
}

// The page ID is in the template data: .Page.ID, and .ID on the pages
// in the lists.
func TestBuildExposesID(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), dir)
	const id = "66666666-6666-4666-8666-666666666666"
	raw := "---\ntitle: One\npublished: true\ndate: 2026-01-01T00:00:00Z\nupdated: 2026-01-01T00:00:00Z\nid: " + id + "\n---\n\nBody.\n"
	if err := os.WriteFile(filepath.Join(dir, "pages", "one.md"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, tmpl := range map[string]string{
		"page.html":  `<p id="page">{{.Page.ID}}</p>`,
		"index.html": `<p id="list">{{range .Pages}}{{if .ID}}{{.Slug}}={{.ID}};{{end}}{{end}}</p>`,
	} {
		if err := os.WriteFile(filepath.Join(dir, "themes", "test", "templates", name), []byte(tmpl), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	got := read(t, out, "one.html")
	if !strings.Contains(got, `<p id="page">`+id+`</p>`) || !strings.Contains(read(t, out, "index.html"), "one="+id+";") {
		t.Errorf("one.html: %s", got)
	}
	if !strings.Contains(read(t, out, "hello.html"), `<p id="page"></p>`) {
		t.Errorf("a page without an ID: %s", read(t, out, "hello.html"))
	}
}

// Two live pages with one ID fail the build, naming both files.
func TestBuildFailsOnDuplicateID(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), dir)
	const id = "77777777-7777-4777-8777-777777777777"
	for _, slug := range []string{"one", "two"} {
		raw := "---\ntitle: " + slug + "\npublished: true\nid: " + id + "\n---\n\nBody.\n"
		if err := os.WriteFile(filepath.Join(dir, "pages", slug+".md"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	err := Run(dir, filepath.Join(dir, "out"))
	if err == nil || !strings.Contains(err.Error(), "pages/one.md") || !strings.Contains(err.Error(), "pages/two.md") {
		t.Errorf("expected a duplicate id error naming both files, got %v", err)
	}
	if _, serr := os.Stat(filepath.Join(dir, "out")); !os.IsNotExist(serr) {
		t.Errorf("a site was written")
	}
}

// The theme is the site's: its templates build the pages, its static
// files are copied, and the site's own static/ wins over them.
func TestBuildUsesTheTheme(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), dir)
	th := filepath.Join(dir, "themes", "test")
	for name, body := range map[string]string{
		"static/style.css":    "theme css",
		"static/robots.txt":   "theme robots",
		"templates/wide.html": `<p id="wide">{{.Page.Title}}</p>`,
	} {
		os.MkdirAll(filepath.Dir(filepath.Join(th, name)), 0o755)
		if err := os.WriteFile(filepath.Join(th, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(th, "theme.yaml"), []byte("name: Test\ntypes:\n  - name: page\n    label: Page\n  - name: wide\n    label: Wide\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "static"), 0o755)
	os.WriteFile(filepath.Join(dir, "static", "robots.txt"), []byte("site robots"), 0o644)
	os.WriteFile(filepath.Join(dir, "pages", "w.md"), []byte("---\ntitle: W\npublished: true\ntemplate: wide\n---\n\nBody.\n"), 0o644)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if got := read(t, out, "w.html"); got != `<p id="wide">W</p>` {
		t.Errorf("w.html = %q", got)
	}
	if got := read(t, out, "style.css"); got != "theme css" {
		t.Errorf("style.css = %q", got)
	}
	if got := read(t, out, "robots.txt"); got != "site robots" {
		t.Errorf("robots.txt = %q, want the site's", got)
	}
}

// A page type the theme does not declare fails the build, even when a
// template of that name is there: a template that is not declared is
// one of the theme's shared pieces.
func TestBuildFailsOnAnUndeclaredType(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), dir)
	os.WriteFile(filepath.Join(dir, "themes", "test", "templates", "part.html"), []byte(`{{define "x"}}x{{end}}`), 0o644)
	os.WriteFile(filepath.Join(dir, "pages", "p.md"), []byte("---\ntitle: P\npublished: true\ntemplate: part\n---\n"), 0o644)
	err := Run(dir, filepath.Join(dir, "out"))
	if err == nil || !strings.Contains(err.Error(), `page "p": theme test has no page type "part"`) {
		t.Errorf("err = %v", err)
	}
}

// A site without a theme, or still in the old layout, does not build.
func TestBuildNeedsATheme(t *testing.T) {
	dir := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), dir)
	os.WriteFile(filepath.Join(dir, "site.yaml"), []byte("title: T\nbase_url: https://x.test\n"), 0o644)
	if err := Run(dir, filepath.Join(dir, "out")); err == nil || !strings.Contains(err.Error(), "no theme") {
		t.Errorf("no theme: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "site.yaml"), []byte("title: T\nbase_url: https://x.test\ntheme: test\n"), 0o644)
	os.Mkdir(filepath.Join(dir, "templates"), 0o755)
	if err := Run(dir, filepath.Join(dir, "out")); err == nil || !strings.Contains(err.Error(), "no longer read") {
		t.Errorf("old layout: %v", err)
	}
}
