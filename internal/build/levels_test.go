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

const levelsSiteYAML = "title: Members\nbase_url: https://example.test\ntheme: lv\n"

// levelsAddon serves the restricted pages, in members/, and gives the
// levels' labels as its data, as the members' add-on does.
var levelsAddon = map[string]string{
	"addons/populi/addon.yaml":          "contract: 1\nrestricted: {dir: members}\npages:\n  - {role: manage, slug: account}\ndata: membership.yaml\n",
	"addons/populi/membership.yaml":     "levels:\n  - {name: basic, label: Basic members}\n  - {name: advanced}\n  - {name: vip, label: VIP}\n",
	"addons/populi/templates/note.html": `{{$levels := .Addons.populi.levels}}{{range .Page.Access}}{{$n := .}}{{range $levels}}{{if eq (printf "%v" .name) $n}}<lv>{{or .label .name}}</lv>{{end}}{{end}}{{end}}`,
}

// The level theme uses what a template gets of restricted pages: url,
// tagurl, .Restricted, .Page.Access, .Picture, the add-on's template
// and addonurl, and prints the page's id and text.
var levelsTheme = map[string]string{
	"theme.yaml": "name: Levels\ntypes:\n  - name: page\n    label: Page\n",
	"templates/index.html": `<title>Public</title>
{{range .Pages}}<a href="{{url .}}">{{.Slug}}</a>{{if .Restricted}}<lock>{{range .Access}}<n>{{.}}</n>{{end}}</lock>{{end}}{{with .Picture}}<pic src="{{.}}">{{end}}<c>{{.Content}}</c>
{{end}}{{range .Tags}}<a class="tag" href="{{tagurl .}}">{{.}}</a>
{{end}}<a class="acc" href="{{addonurl "populi" "manage"}}">account</a>
`,
	"templates/page.html": `<title>{{.Page.Title}}</title><id>{{.Page.ID}}</id><members>{{.Page.Restricted}}</members><pic>{{.Page.Picture}}</pic><note>{{if .Page.Restricted}}{{addon "populi/note" .}}{{end}}</note>
{{.Page.Content}}`,
	"templates/addons/populi.html": `<title>{{.Page.Title}}</title><role>{{.Addon.Role}}</role>{{.Page.Content}}`,
	"templates/tags.html": `<h1>{{.Tag}}</h1>{{range .Pages}}<a href="{{url .}}">{{.Slug}}</a><c>{{.Content}}</c>
{{end}}`,
	"templates/feed.xml.tmpl":    `{{range .Items}}<item>{{.Slug}}{{if .Restricted}} [Members]{{end}}<c>{{.Content}}</c></item>{{end}}`,
	"templates/sitemap.xml.tmpl": `{{range .Pages}}<url>{{.Slug}}</url>{{end}}`,
}

func levelPage(title, access, body string) string {
	fm := "---\ntitle: " + title + "\npublished: true\ndate: 2026-01-02T00:00:00Z\nupdated: 2026-01-02T00:00:00Z\n"
	if access != "" {
		fm += "access: " + access + "\n"
	}
	return fm + "tags: [news]\n---\n\n" + body
}

// memberPage is a public page with no tags, for the add-on's pages.
func memberPage(title string) string {
	return "---\ntitle: " + title + "\npublished: true\ndate: 2026-01-01T00:00:00Z\nupdated: 2026-01-01T00:00:00Z\n---\n\n" + title + ".\n"
}

// levelSite writes a content repository with the members' add-on (three
// levels) and these pages: pub is public, b1 is for basic, a1 for
// advanced, v1 for vip; and signin, signout, account (the add-on's
// manage page) and subscribe.  An empty body in extra writes no file.
func levelSite(t *testing.T, extra map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"site.yaml": levelsSiteYAML,
		"pages/pub.md": levelPage("Public", "",
			"To [b1](/b1.html), [its part](/b1.html#part), [a ghost](/ghost.html), and [away](https://example.org/b1.html).\n"),
		"pages/b1.md": levelPage("Basic one", "[basic]",
			"![cat](/assets/b1/ab12-cat.png)\n\n![dog](/assets/b1/ab12-dog.png)\n\n[the pdf](/assets/b1/ab12-notes.pdf), [a1](/a1.html), [pub](/pub.html), [v1](/v1.html)\n"),
		"pages/a1.md":                 levelPage("Advanced one", "[advanced]", "A1.\n"),
		"pages/v1.md":                 levelPage("VIP one", "[vip]", "V1.\n"),
		"pages/signin.md":             memberPage("Sign in"),
		"pages/signout.md":            memberPage("Sign out"),
		"pages/account.md":            memberPage("Your account"),
		"pages/subscribe.md":          memberPage("Join us"),
		"assets/b1/ab12-cat.png":      "png",
		"assets/b1/ab12-cat-200w.png": "png 200",
		"assets/b1/ab12-dog.png":      "png dog",
		"assets/b1/ab12-notes.pdf":    "pdf",
		"assets/b1/ab12-unused.png":   "a draft's upload",
	}
	for name, body := range levelsTheme {
		files["themes/lv/"+name] = body
	}
	for name, body := range levelsAddon {
		files[name] = body
	}
	for name, body := range extra {
		files[name] = body
	}
	for name, body := range files {
		if body == "" {
			continue
		}
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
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
		"account.html",
		// b1's picture, and its size, public for the lists.
		"assets/b1/ab12-cat-200w.png",
		"assets/b1/ab12-cat.png",
		"feed.xml",
		"index.html",
		"members/.access.json",
		"members/a1.html",
		"members/assets/b1/ab12-cat-200w.png",
		"members/assets/b1/ab12-cat.png",
		"members/assets/b1/ab12-dog.png",
		"members/assets/b1/ab12-notes.pdf",
		"members/b1.html",
		"members/v1.html",
		"pub.html",
		"signin.html",
		"signout.html",
		"sitemap.xml",
		"subscribe.html",
		"tags/news.html",
	}, "\n")
	if got != want {
		t.Errorf("the site:\n%s\n\nwant:\n%s", got, want)
	}
	// Each members page's levels, as its front matter names them.
	if a := read(t, out, "members/.access.json"); a != `{"a1":["advanced"],"b1":["basic"],"v1":["vip"]}`+"\n" {
		t.Errorf("members/.access.json = %s", a)
	}
}

// The lists name every page, the restricted pages marked, with their
// access and picture, but never their text; the feed too.  The sitemap
// leaves them out.
func TestBuildLevelsLists(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	idx := read(t, out, "index.html")
	for _, want := range []string{
		"<title>Public</title>",
		`<a href="/pub.html">pub</a><c>`,
		`<a href="/members/b1.html">b1</a><lock><n>basic</n></lock><pic src="/assets/b1/ab12-cat.png"><c></c>`,
		`<a href="/members/a1.html">a1</a><lock><n>advanced</n></lock><c></c>`,
		`<a href="/members/v1.html">v1</a><lock><n>vip</n></lock><c></c>`,
		`<a class="tag" href="/tags/news.html">news</a>`,
		`<a class="acc" href="/account.html">account</a>`,
	} {
		if !strings.Contains(idx, want) {
			t.Errorf("index.html lacks %s:\n%s", want, idx)
		}
	}
	// A public page's text is in the list, as before.
	if !strings.Contains(idx, `To <a href="/members/b1.html">b1</a>`) {
		t.Errorf("index.html: no public text:\n%s", idx)
	}
	for _, f := range []string{"index.html", "tags/news.html", "feed.xml"} {
		body := read(t, out, f)
		if strings.Contains(body, "A1.") || strings.Contains(body, "V1.") || strings.Contains(body, "the pdf") {
			t.Errorf("%s has a members page's text:\n%s", f, body)
		}
		if !strings.Contains(body, "b1") || !strings.Contains(body, "pub") {
			t.Errorf("%s does not list b1 and pub:\n%s", f, body)
		}
	}
	if feed := read(t, out, "feed.xml"); !strings.Contains(feed, "<item>b1 [Members]<c></c></item>") {
		t.Errorf("feed.xml:\n%s", feed)
	}
	sm := read(t, out, "sitemap.xml")
	if strings.Contains(sm, "b1") || strings.Contains(sm, "a1") || !strings.Contains(sm, "<url>pub</url>") {
		t.Errorf("sitemap.xml:\n%s", sm)
	}
}

// Links in the text go to the page's address; a members page's files
// are in the members' directory, and only its picture is public.  The
// Markdown is not touched.
func TestBuildLevelsLinksAndFiles(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	cases := map[string][]string{
		"pub.html": {
			`<a href="/members/b1.html">b1</a>`,
			`<a href="/members/b1.html#part">its part</a>`,
			`<a href="/ghost.html">a ghost</a>`,
			`<a href="https://example.org/b1.html">away</a>`,
			"<members>false</members>",
		},
		"members/b1.html": {
			`<img src="/members/assets/b1/ab12-cat.png" alt="cat" srcset="/members/assets/b1/ab12-cat-200w.png 200w"`,
			`<img src="/members/assets/b1/ab12-dog.png" alt="dog">`,
			`<a href="/members/assets/b1/ab12-notes.pdf">the pdf</a>`,
			`<a href="/members/a1.html">a1</a>`,
			`<a href="/pub.html">pub</a>`,
			`<a href="/members/v1.html">v1</a>`,
			"<members>true</members><pic>/assets/b1/ab12-cat.png</pic><note><lv>Basic members</lv></note>",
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
	for _, f := range []string{"assets/b1/ab12-dog.png", "assets/b1/ab12-notes.pdf", "b1.html"} {
		if _, err := os.Stat(filepath.Join(out, f)); !os.IsNotExist(err) {
			t.Errorf("%s is public", f)
		}
	}
}

// The add-on's restricted: dir names the directory.
func TestBuildMembersDir(t *testing.T) {
	dir := levelSite(t, map[string]string{
		"addons/populi/addon.yaml": strings.Replace(levelsAddon["addons/populi/addon.yaml"], "dir: members", "dir: club", 1),
	})
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"club/b1.html", "club/.access.json", "club/assets/b1/ab12-notes.pdf"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if idx := read(t, out, "index.html"); !strings.Contains(idx, `href="/club/b1.html"`) {
		t.Errorf("index.html:\n%s", idx)
	}
	if _, err := os.Stat(filepath.Join(out, "members")); !os.IsNotExist(err) {
		t.Errorf("members/ is there: %v", err)
	}
}

// addonurl is the address of an add-on's page by its role, "" without
// the add-on or the role; the add-on's own page is built with its
// template.
func TestBuildAddonURL(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if acc := read(t, out, "account.html"); !strings.Contains(acc, "<role>manage</role>") {
		t.Errorf("account.html:\n%s", acc)
	}
	dir = levelSite(t, map[string]string{
		"themes/lv/templates/index.html": `<a>{{addonurl "populi" "signin"}}</a><b>{{addonurl "nope" "manage"}}</b>`,
	})
	out = filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if idx := read(t, out, "index.html"); idx != "<a></a><b></b>" {
		t.Errorf("index.html: %s", idx)
	}
}

// A page whose levels change keeps its address; made public, it moves to
// the root and leaves nothing in the members' directory.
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
	if _, err := os.Stat(filepath.Join(out, "members", "b1.html")); err != nil {
		t.Errorf("members/b1.html: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "members", "assets", "b1", "ab12-cat.png")); !os.IsNotExist(err) {
		t.Errorf("a file the page no longer has is still there")
	}
	if a := read(t, out, "members/.access.json"); !strings.Contains(a, `"b1":["vip"]`) {
		t.Errorf(".access.json = %s", a)
	}

	// Made public, it is at the root, and not in the members' directory.
	if err := os.WriteFile(filepath.Join(dir, "pages", "b1.md"), []byte(levelPage("Basic one", "", "![cat](/assets/b1/ab12-cat.png)\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"b1.html", "assets/b1/ab12-cat.png"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "members", "b1.html")); !os.IsNotExist(err) {
		t.Errorf("members/b1.html is still there")
	}
	if a := read(t, out, "members/.access.json"); strings.Contains(a, "b1") {
		t.Errorf(".access.json = %s", a)
	}
}
