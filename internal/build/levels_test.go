// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

const levelsSiteYAML = `title: Members
base_url: https://example.test
theme: lv
access:
  - name: basic
    label: Basic members
  - name: advanced
    dir: adv
    includes: [basic]
  - name: vip
    label: VIP
    includes: [advanced]
`

// The level theme uses what 26.4 gives a template: url, tagurl, .Level,
// .Subscribe, and prints the page's id so the copies can be compared.
var levelsTheme = map[string]string{
	"theme.yaml": "name: Levels\ntypes:\n  - name: page\n    label: Page\n",
	"templates/index.html": `<title>{{with .Level}}{{.Label}}{{else}}Public{{end}}</title>
{{range .Pages}}<a href="{{url .}}">{{.Slug}}</a>
{{end}}{{range .Tags}}<a class="tag" href="{{tagurl .}}">{{.}}</a>
{{end}}<a class="sub" href="{{.Subscribe}}">join</a>
`,
	"templates/page.html": `<title>{{.Page.Title}}</title><level>{{with .Level}}{{.Name}}{{end}}</level><id>{{.Page.ID}}</id>
{{.Page.Content}}`,
	"templates/tags.html": `<h1>{{.Tag}}</h1>{{range .Pages}}<a href="{{url .}}">{{.Slug}}</a>
{{end}}`,
	"templates/feed.xml.tmpl":    `{{range .Items}}<item>{{.Slug}}</item>{{end}}`,
	"templates/sitemap.xml.tmpl": `{{range .Pages}}<url>{{.Slug}}</url>{{end}}`,
}

func levelPage(title, access, body string) string {
	fm := "---\ntitle: " + title + "\npublished: true\ndate: 2026-01-02T00:00:00Z\nupdated: 2026-01-02T00:00:00Z\n"
	if access != "" {
		fm += "access: " + access + "\n"
	}
	return fm + "tags: [news]\n---\n\n" + body
}

// levelSite writes a content repository with three levels and these
// pages: pub is public, b1 is for basic, a1 for advanced, v1 for vip.
func levelSite(t *testing.T, extra map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"site.yaml": levelsSiteYAML,
		"pages/pub.md": levelPage("Public", "",
			"To [b1](/b1.html), [its part](/b1.html#part), [a ghost](/ghost.html), and [away](https://example.org/b1.html).\n"),
		"pages/b1.md": levelPage("Basic one", "[basic]",
			"![cat](/assets/b1/ab12-cat.png)\n\n[the pdf](/assets/b1/ab12-notes.pdf), [a1](/a1.html), [pub](/pub.html), [v1](/v1.html)\n"),
		"pages/a1.md":               levelPage("Advanced one", "[advanced]", "A1.\n"),
		"pages/v1.md":               levelPage("VIP one", "[vip]", "V1.\n"),
		"assets/b1/ab12-cat.png":    "png",
		"assets/b1/ab12-notes.pdf":  "pdf",
		"assets/b1/ab12-unused.png": "a draft's upload",
	}
	for name, body := range levelsTheme {
		files["themes/lv/"+name] = body
	}
	for name, body := range extra {
		files[name] = body
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if body == "" {
			continue
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// listTree answers every file under dir, as slash paths, sorted.
func listTree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return out
}

func TestBuildLevelsTree(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatalf("Run: %v", err)
	}
	got := strings.Join(listTree(t, out), "\n")
	want := strings.Join([]string{
		"adv/a1.html",
		"adv/assets/b1/ab12-cat.png",
		"adv/assets/b1/ab12-notes.pdf",
		"adv/b1.html",
		"adv/index.html",
		"adv/tags/news.html",
		"basic/assets/b1/ab12-cat.png",
		"basic/assets/b1/ab12-notes.pdf",
		"basic/b1.html",
		"basic/index.html",
		"basic/tags/news.html",
		"feed.xml",
		"index.html",
		"pub.html",
		"sitemap.xml",
		"subscribe.html",
		"tags/news.html",
		"vip/a1.html",
		"vip/assets/b1/ab12-cat.png",
		"vip/assets/b1/ab12-notes.pdf",
		"vip/b1.html",
		"vip/index.html",
		"vip/tags/news.html",
		"vip/v1.html",
	}, "\n")
	if got != want {
		t.Errorf("the site:\n%s\n\nwant:\n%s", got, want)
	}
}

// The public site lists the public pages only: its index, tag pages,
// feed and sitemap never name a members page.
func TestBuildLevelsPublicListsNoMembersPage(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"index.html", "tags/news.html", "feed.xml", "sitemap.xml"} {
		body := read(t, out, f)
		for _, slug := range []string{">b1<", ">a1<", ">v1<"} {
			if strings.Contains(body, slug) {
				t.Errorf("%s lists %s:\n%s", f, slug, body)
			}
		}
		if !strings.Contains(body, "pub") {
			t.Errorf("%s does not list pub:\n%s", f, body)
		}
	}
}

// A level's index and tag pages list the public pages and its own, each
// at its address from the level, and its tags in its own directory.
func TestBuildLevelsIndex(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	basic := read(t, out, "basic/index.html")
	for _, want := range []string{
		"<title>Basic members</title>",
		`<a href="/pub.html">pub</a>`,
		`<a href="/basic/b1.html">b1</a>`,
		`<a class="tag" href="/basic/tags/news.html">news</a>`,
		`<a class="sub" href="/subscribe.html">join</a>`,
	} {
		if !strings.Contains(basic, want) {
			t.Errorf("basic/index.html lacks %s:\n%s", want, basic)
		}
	}
	if strings.Contains(basic, ">a1<") || strings.Contains(basic, ">v1<") {
		t.Errorf("basic/index.html lists a higher level's page:\n%s", basic)
	}
	vip := read(t, out, "vip/index.html")
	for _, want := range []string{`href="/vip/b1.html"`, `href="/vip/a1.html"`, `href="/vip/v1.html"`, `href="/pub.html"`} {
		if !strings.Contains(vip, want) {
			t.Errorf("vip/index.html lacks %s:\n%s", want, vip)
		}
	}
	if tags := read(t, out, "adv/tags/news.html"); !strings.Contains(tags, `href="/adv/a1.html"`) || !strings.Contains(tags, `href="/pub.html"`) {
		t.Errorf("adv/tags/news.html:\n%s", tags)
	}
	if pub := read(t, out, "index.html"); !strings.Contains(pub, "<title>Public</title>") || !strings.Contains(pub, `href="/tags/news.html"`) {
		t.Errorf("index.html:\n%s", pub)
	}
}

// Links in the text go to the page's address as seen from the copy;
// the page's own files are in the copy's level.  The Markdown is not
// touched.
func TestBuildLevelsLinksAndFiles(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	cases := map[string][]string{
		"pub.html": {
			`<a href="/basic/b1.html">b1</a>`,
			`<a href="/basic/b1.html#part">its part</a>`,
			`<a href="/ghost.html">a ghost</a>`,
			`<a href="https://example.org/b1.html">away</a>`,
		},
		"basic/b1.html": {
			`<img src="/basic/assets/b1/ab12-cat.png" alt="cat">`,
			`<a href="/basic/assets/b1/ab12-notes.pdf">the pdf</a>`,
			// basic lacks a1: it goes to a1's first level, and the web
			// server sends a basic member to the subscribe page.
			`<a href="/adv/a1.html">a1</a>`,
			`<a href="/pub.html">pub</a>`,
			`<a href="/vip/v1.html">v1</a>`,
		},
		"adv/b1.html": {
			`<img src="/adv/assets/b1/ab12-cat.png" alt="cat">`,
			`<a href="/adv/a1.html">a1</a>`,
		},
		"vip/b1.html": {
			`<img src="/vip/assets/b1/ab12-cat.png" alt="cat">`,
			`<a href="/vip/assets/b1/ab12-notes.pdf">the pdf</a>`,
			`<a href="/vip/a1.html">a1</a>`,
			`<a href="/vip/v1.html">v1</a>`,
		},
	}
	for file, wants := range cases {
		body := read(t, out, file)
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %s:\n%s", file, want, body)
			}
		}
	}
	md, _ := os.ReadFile(filepath.Join(dir, "pages", "b1.md"))
	if !strings.Contains(string(md), "(/a1.html)") || !strings.Contains(string(md), "(/assets/b1/ab12-cat.png)") {
		t.Errorf("the Markdown changed:\n%s", md)
	}
}

// Every copy of a page carries its id, so an add-on keyed on it (the
// comments) shows the same thing in every level.
func TestBuildLevelsCopiesShareTheID(t *testing.T) {
	const id = "0b8f5f8e-3c1a-4d2e-9f00-1a2b3c4d5e6f"
	b1 := strings.Replace(levelPage("Basic one", "[basic]", "B1.\n"), "tags:", "id: "+id+"\ntags:", 1)
	dir := levelSite(t, map[string]string{"pages/b1.md": b1})
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"basic/b1.html", "adv/b1.html", "vip/b1.html"} {
		if !strings.Contains(read(t, out, f), "<id>"+id+"</id>") {
			t.Errorf("%s lacks the id", f)
		}
	}
}

// The default subscribe page is written when the site has none of its
// own; a published page of that slug is used instead; a site with no
// levels has none.
func TestBuildSubscribePage(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if s := read(t, out, "subscribe.html"); !strings.Contains(s, "<title>Members only</title>") || !strings.Contains(s, "members of another level") {
		t.Errorf("subscribe.html:\n%s", s)
	}

	dir = levelSite(t, map[string]string{"pages/subscribe.md": levelPage("Join us", "", "Join us.\n")})
	out = filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if s := read(t, out, "subscribe.html"); !strings.Contains(s, "Join us.") {
		t.Errorf("the site's own subscribe page was replaced:\n%s", s)
	}

	dir = levelSite(t, map[string]string{"site.yaml": levelsSiteYAML + "subscribe: join\n"})
	out = filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "join.html")); err != nil {
		t.Errorf("subscribe: join wrote no join.html: %v", err)
	}
	if s := read(t, out, "basic/index.html"); !strings.Contains(s, `href="/join.html"`) {
		t.Errorf(".Subscribe does not follow the setting:\n%s", s)
	}

	plain := t.TempDir()
	copyTree(t, filepath.Join("testdata", "site"), plain)
	if err := Run(plain, filepath.Join(plain, "out")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(plain, "out", "subscribe.html")); !os.IsNotExist(err) {
		t.Errorf("a site with no levels got a subscribe page: %v", err)
	}
}

func TestBuildLevelsRefuses(t *testing.T) {
	cases := map[string]struct {
		extra map[string]string
		want  string
	}{
		"unknown level": {
			map[string]string{"pages/g.md": levelPage("Gold", "[gold]", "G.\n")},
			`"gold", which is not a level`},
		"members subscribe page": {
			map[string]string{"pages/subscribe.md": levelPage("Join", "[basic]", "J.\n")},
			"must be public"},
		"levels on a site without": {
			map[string]string{"site.yaml": "title: T\nbase_url: https://x.test\ntheme: lv\n"},
			"declares no levels"},
	}
	for name, c := range cases {
		dir := levelSite(t, c.extra)
		err := Run(dir, filepath.Join(dir, "out"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want an error saying %q", name, err, c.want)
		}
	}
}

// A page whose levels change leaves no copy behind: the site is built
// whole and swapped in.
func TestBuildLevelsChangeLeavesNoCopy(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pages", "b1.md"), []byte(levelPage("Basic one", "[vip]", "B1.\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{"basic/b1.html", "adv/b1.html", "basic/assets/b1/ab12-cat.png"} {
		if _, err := os.Stat(filepath.Join(out, gone)); !os.IsNotExist(err) {
			t.Errorf("%s is still there", gone)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "vip", "b1.html")); err != nil {
		t.Errorf("vip/b1.html: %v", err)
	}

	// Made public, it is at the root and in no level.
	if err := os.WriteFile(filepath.Join(dir, "pages", "b1.md"), []byte(levelPage("Basic one", "", "![cat](/assets/b1/ab12-cat.png)\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "b1.html")); err != nil {
		t.Errorf("b1.html: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "assets", "b1", "ab12-cat.png")); err != nil {
		t.Errorf("assets/b1/ab12-cat.png: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "vip", "b1.html")); !os.IsNotExist(err) {
		t.Errorf("vip/b1.html is still there")
	}
}
