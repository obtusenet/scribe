// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"fmt"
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
    includes: [basic]
  - name: vip
    label: VIP
    includes: [advanced]
membership:
  enabled: true
`

// The level theme uses what a template gets of members' pages: url,
// tagurl, .Members, levels, .Picture, .Subscribe, and prints the
// page's id and text.
var levelsTheme = map[string]string{
	"theme.yaml": "name: Levels\ntypes:\n  - name: page\n    label: Page\n",
	"templates/index.html": `<title>{{with .Level}}{{.Label}}{{else}}Public{{end}}</title>
{{range .Pages}}<a href="{{url .}}">{{.Slug}}</a>{{if .Members}}<lock>{{range levels .}}<lv>{{.}}</lv>{{end}}</lock>{{end}}{{with .Picture}}<pic src="{{.}}">{{end}}<c>{{.Content}}</c>
{{end}}{{range .Tags}}<a class="tag" href="{{tagurl .}}">{{.}}</a>
{{end}}<a class="sub" href="{{.Subscribe}}">join</a>
{{with .Membership}}<m service="{{.Service}}" signin="{{.Signin}}" signout="{{.Signout}}" manage="{{.Manage}}" license="{{.License}}"></m>{{else}}<m>off</m>{{end}}
`,
	"templates/page.html": `<title>{{.Page.Title}}</title><level>{{with .Level}}{{.Name}}{{end}}</level><id>{{.Page.ID}}</id><members>{{.Page.Members}}</members><pic>{{.Page.Picture}}</pic>
{{.Page.Content}}`,
	"templates/tags.html": `<h1>{{.Tag}}</h1>{{range .Pages}}<a href="{{url .}}">{{.Slug}}</a><c>{{.Content}}</c>
{{end}}`,
	"templates/feed.xml.tmpl":    `{{range .Items}}<item>{{.Slug}}{{if .Members}} [Members]{{end}}<c>{{.Content}}</c></item>{{end}}`,
	"templates/sitemap.xml.tmpl": `{{range .Pages}}<url>{{.Slug}}</url>{{end}}`,
}

func levelPage(title, access, body string) string {
	fm := "---\ntitle: " + title + "\npublished: true\ndate: 2026-01-02T00:00:00Z\nupdated: 2026-01-02T00:00:00Z\n"
	if access != "" {
		fm += "access: " + access + "\n"
	}
	return fm + "tags: [news]\n---\n\n" + body
}

// memberPage is a public page with no tags, for the pages membership
// names.
func memberPage(title string) string {
	return "---\ntitle: " + title + "\npublished: true\ndate: 2026-01-01T00:00:00Z\nupdated: 2026-01-01T00:00:00Z\n---\n\n" + title + ".\n"
}

// levelSite writes a content repository with three levels and these
// pages: pub is public, b1 is for basic, a1 for advanced, v1 for vip;
// and the pages membership names (signin, signout, account, subscribe).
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

// The lists name every page, the members' pages marked, with their
// levels' labels and picture, but never their text; the feed too.  The
// sitemap leaves them out.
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
		`<a href="/members/b1.html">b1</a><lock><lv>Basic members</lv></lock><pic src="/assets/b1/ab12-cat.png"><c></c>`,
		`<a href="/members/a1.html">a1</a><lock><lv>advanced</lv></lock><c></c>`,
		`<a href="/members/v1.html">v1</a><lock><lv>VIP</lv></lock><c></c>`,
		`<a class="tag" href="/tags/news.html">news</a>`,
		`<a class="sub" href="/subscribe.html">join</a>`,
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
			"<level></level>",
			"<members>true</members><pic>/assets/b1/ab12-cat.png</pic>",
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

// membership: dir names the members' directory.
// A mail type the theme has builds.
func TestBuildMailTypes(t *testing.T) {
	dir := levelSite(t, map[string]string{
		"site.yaml": strings.Replace(levelsSiteYAML, "enabled: true", "enabled: true\n  mail:\n    types: [page]", 1),
	})
	if err := Run(dir, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
}

func TestBuildMembersDir(t *testing.T) {
	dir := levelSite(t, map[string]string{
		"site.yaml": strings.Replace(levelsSiteYAML, "enabled: true", "enabled: true\n  dir: club", 1),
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

// The pages membership names are the site's own, and the templates get
// their addresses; site.yaml can name others.  A site with no levels and
// no membership has none, and .Membership is nil.
func TestBuildMemberPages(t *testing.T) {
	dir := levelSite(t, nil)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if s := read(t, out, "subscribe.html"); !strings.Contains(s, "Join us.") {
		t.Errorf("subscribe.html:\n%s", s)
	}
	m := `<m service="/membership" signin="/signin.html" signout="/signout.html" manage="/account.html" license=""></m>`
	if s := read(t, out, "index.html"); !strings.Contains(s, m) || !strings.Contains(s, `<a class="sub" href="/subscribe.html">`) {
		t.Errorf("index.html lacks the membership addresses:\n%s", s)
	}

	dir = levelSite(t, map[string]string{
		"site.yaml": strings.Replace(levelsSiteYAML, "  enabled: true\n",
			"  enabled: true\n  service: /members-api\n  subscribe: join\n  manage: me\n  license: terms\n", 1),
		"pages/join.md":  memberPage("Join"),
		"pages/me.md":    memberPage("Me"),
		"pages/terms.md": memberPage("Terms"),
	})
	out = filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	s := read(t, out, "index.html")
	for _, want := range []string{`href="/join.html"`, `service="/members-api"`, `manage="/me.html"`, `license="/terms.html"`} {
		if !strings.Contains(s, want) {
			t.Errorf("index.html lacks %s:\n%s", want, s)
		}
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

// Membership off: the pages for members are built nowhere, there is no
// members' directory, the pages membership names are not needed, and
// the templates are told there is no membership.
func TestBuildMembershipOff(t *testing.T) {
	var warned []string
	old := Warn
	Warn = func(f string, a ...any) { warned = append(warned, fmt.Sprintf(f, a...)) }
	defer func() { Warn = old }()

	// An empty body writes no file: two of the pages membership names
	// are not there.
	dir := levelSite(t, map[string]string{
		"site.yaml":          strings.Replace(levelsSiteYAML, "enabled: true", "enabled: false", 1),
		"pages/subscribe.md": "",
		"pages/signin.md":    "",
	})
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	for _, f := range listTree(t, out) {
		if strings.HasPrefix(f, "members/") || strings.Contains(f, "b1") || strings.Contains(f, "a1") || strings.Contains(f, "v1") {
			t.Errorf("membership is off, and the site has %s", f)
		}
	}
	idx := read(t, out, "index.html")
	if !strings.Contains(idx, "<m>off</m>") || !strings.Contains(idx, `<a class="sub" href="">`) || strings.Contains(idx, "<lock>") {
		t.Errorf("index.html:\n%s", idx)
	}
	// pub's link to b1 has nowhere to go: left as written.
	if pub := read(t, out, "pub.html"); !strings.Contains(pub, `<a href="/b1.html">b1</a>`) {
		t.Errorf("pub.html:\n%s", pub)
	}
	if !strings.Contains(strings.Join(warned, "\n"), "3 page(s) for members are not built") {
		t.Errorf("warnings: %q", warned)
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
			"subscribe page (site.yaml membership), so it must be public"},
		// The license has no words of scribe's: its page must be there.
		"unpublished license page": {
			map[string]string{
				"site.yaml":      strings.Replace(levelsSiteYAML, "enabled: true", "enabled: true\n  license: terms", 1),
				"pages/terms.md": strings.Replace(memberPage("Terms"), "published: true", "published: false", 1)},
			"license page (site.yaml membership), so it must be published"},
		"no license page": {
			map[string]string{"site.yaml": strings.Replace(levelsSiteYAML, "enabled: true", "enabled: true\n  license: terms", 1)},
			`license names "terms", which has no page`},
		"members signin page, unpublished or not": {
			map[string]string{"pages/signin.md": levelPage("In", "[basic]", "I.\n")},
			"signin page (site.yaml membership), so it must be public"},
		// A type's label instead of its name is caught, not left to mail
		// nothing.
		"a mail type the theme lacks": {
			map[string]string{"site.yaml": strings.Replace(levelsSiteYAML, "enabled: true", "enabled: true\n  mail:\n    types: [post]", 1)},
			`membership: mail: types: "post" is not a page type of the theme lv (page)`},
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

// The pages membership names that the site has no published page for
// are written with scribe's words; a page of the slug gives its own.
// Without membership.html, the page template writes them.
func TestBuildMembershipBuiltinPages(t *testing.T) {
	dir := levelSite(t, map[string]string{
		"site.yaml":        strings.Replace(levelsSiteYAML, "enabled: true", "enabled: true\n  register: false", 1),
		"pages/signin.md":  strings.Replace(memberPage("In"), "published: true", "published: false", 1),
		"pages/account.md": "",
	})
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	in := read(t, out, "signin.html")
	if !strings.Contains(in, "<title>Sign in</title>") || !strings.Contains(in, "Accounts are made by the site") {
		t.Errorf("signin.html, built in with register off:\n%s", in)
	}
	if acc := read(t, out, "account.html"); !strings.Contains(acc, "<title>Your account</title>") {
		t.Errorf("account.html, built in:\n%s", acc)
	}
	if so := read(t, out, "signout.html"); !strings.Contains(so, "<title>Sign out</title>") || !strings.Contains(so, "<p>Sign out.</p>") {
		t.Errorf("signout.html, the site's page:\n%s", so)
	}
	// In no list, the feed or the sitemap; the site's own pages are.
	for _, f := range []string{"index.html", "feed.xml", "sitemap.xml"} {
		body := read(t, out, f)
		if strings.Contains(body, ">signin<") || strings.Contains(body, ">account<") {
			t.Errorf("%s lists a built-in page:\n%s", f, body)
		}
		if !strings.Contains(body, ">signout<") {
			t.Errorf("%s leaves out the site's signout page:\n%s", f, body)
		}
	}
	// Only at the root.
	for _, f := range listTree(t, out) {
		if strings.Contains(f, "/signin.html") || strings.Contains(f, "/account.html") {
			t.Errorf("the site has %s", f)
		}
	}
}

// membership.html writes the membership pages, built in or the site's,
// with what the links need; every other page keeps its type.
func TestBuildMembershipTemplate(t *testing.T) {
	mt := `<title>{{.Page.Title}}</title>{{with .Membership}}<mp page="{{.Page}}" login="{{.Login}}" register="{{.Register}}" logout="{{.Logout}}" account="{{.Account}}" signin="{{.Signin}}">{{end}}<b>{{.Page.Builtin}}</b>
{{.Page.Content}}`
	dir := levelSite(t, map[string]string{
		"themes/lv/templates/membership.html": mt,
		"themes/lv/templates/page.html":       `<title>{{.Page.Title}}</title><kind>page</kind><mpage>{{with .Membership}}{{.Page}}{{end}}</mpage>`,
		"pages/account.md":                    "",
	})
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	acc := read(t, out, "account.html")
	want := `<mp page="manage" login="/account/login?referrer=%2Fsignin.html" register="/account/register" logout="/account/logout" account="/account/account" signin="/signin.html"><b>true</b>`
	if !strings.Contains(acc, want) || !strings.Contains(acc, "Your membership: your level") {
		t.Errorf("account.html, built in:\n%s\nwant %s", acc, want)
	}
	if in := read(t, out, "signin.html"); !strings.Contains(in, `<mp page="signin"`) || !strings.Contains(in, "<b>false</b>") ||
		!strings.Contains(in, "<title>Sign in</title>") {
		t.Errorf("signin.html, the site's page:\n%s", in)
	}
	if sub := read(t, out, "subscribe.html"); !strings.Contains(sub, `<mp page="subscribe"`) {
		t.Errorf("subscribe.html:\n%s", sub)
	}
	if pub := read(t, out, "pub.html"); !strings.Contains(pub, "<kind>page</kind><mpage></mpage>") {
		t.Errorf("pub.html:\n%s", pub)
	}
	if b1 := read(t, out, "members/b1.html"); !strings.Contains(b1, "<kind>page</kind><mpage></mpage>") {
		t.Errorf("members/b1.html:\n%s", b1)
	}
}
