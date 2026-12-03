// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const addonsSiteYAML = "title: Add-ons\nbase_url: https://example.test\ntheme: lv\n"

// addonSite is levelSite without the members' add-on or its pages (an
// empty body is not written), with addons/ given in extra.
func addonSite(t *testing.T, extra map[string]string) string {
	t.Helper()
	files := map[string]string{
		"site.yaml":          addonsSiteYAML,
		"pages/signin.md":    "",
		"pages/signout.md":   "",
		"pages/account.md":   "",
		"pages/subscribe.md": "",
	}
	for k := range levelsAddon {
		files[k] = ""
	}
	files["themes/lv/templates/addons/populi.html"] = ""
	for k, v := range extra {
		files[k] = v
	}
	return levelSite(t, files)
}

// An add-on that serves the restricted pages: they go to its
// directory, their names as they are in .access.json; a name scribe
// does not know is the add-on's business.
func TestBuildAddonRestricted(t *testing.T) {
	dir := addonSite(t, map[string]string{
		"addons/populi/addon.yaml": "contract: 1\nrestricted:\n  dir: club\n",
		"pages/g1.md":              levelPage("Gold one", "[gold]", "G1.\n"),
	})
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"club/b1.html", "club/g1.html", "club/.access.json", "club/assets/b1/ab12-notes.pdf", "pub.html"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	for _, f := range []string{"b1.html", "g1.html", "members"} {
		if _, err := os.Stat(filepath.Join(out, f)); !os.IsNotExist(err) {
			t.Errorf("%s is on the public site: %v", f, err)
		}
	}
	var access map[string][]string
	if err := json.Unmarshal([]byte(read(t, out, "club/.access.json")), &access); err != nil {
		t.Fatal(err)
	}
	if strings.Join(access["g1"], ",") != "gold" || strings.Join(access["a1"], ",") != "advanced" || access["pub"] != nil {
		t.Errorf(".access.json %v", access)
	}
	if idx := read(t, out, "index.html"); !strings.Contains(idx, `href="/club/g1.html"`) || strings.Contains(idx, "<c>G1.") {
		t.Errorf("index.html lists a restricted page with its text, or not at all:\n%s", idx)
	}
}

// Failing closed: a page with access and nothing to serve it, an add-on
// block the site has not, a key not declared, site.yaml membership as
// it was before add-ons, a contract too new.
func TestBuildAddonRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"access, no add-on": {map[string]string{}, "none of the site's add-ons serves the restricted pages"},
		"an unknown block": {map[string]string{
			"addons/populi/addon.yaml": "contract: 1\nrestricted: {dir: club}\n",
			"pages/x.md":               "---\ntitle: X\ncomments: {open: true}\n---\n\nX.\n",
		}, "pages/x.md: comments: the site has no add-on comments"},
		"an undeclared key": {map[string]string{
			"addons/populi/addon.yaml": "contract: 1\nrestricted: {dir: club}\n",
			"pages/x.md":               "---\ntitle: X\npopuli: {plan: gold}\n---\n\nX.\n",
		}, "populi.plan: populi declares no such key"},
		"site.yaml membership, gone": {map[string]string{
			"site.yaml": levelsSiteYAML + "membership: {enabled: true}\n",
		}, "membership: since scribe 0.31.0 a site's members are the add-on addons/populi"},
		"a newer contract": {map[string]string{
			"addons/populi/addon.yaml": "contract: 9\n",
		}, "a newer scribe is needed"},
	} {
		dir := addonSite(t, c.files)
		err := Run(dir, filepath.Join(dir, "out"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// A declared key is kept, and the build goes on.
func TestBuildAddonBlock(t *testing.T) {
	dir := addonSite(t, map[string]string{
		"addons/populi/addon.yaml": "contract: 1\nfrontmatter: [plan]\nrestricted: {dir: club}\n",
		"pages/x.md":               "---\ntitle: X\npublished: true\npopuli: {plan: gold}\n---\n\nX.\n",
	})
	if err := Run(dir, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
}

// The templates get .Addons and the add-on's templates through addon;
// a theme replaces one; on a site without the add-on the same theme
// builds, and addon writes nothing.
func TestBuildAddonTemplates(t *testing.T) {
	theme := map[string]string{
		"themes/lv/templates/index.html": `{{if .Addons.populi}}<has>{{.Addons.populi.motto}}</has>{{else}}<none></none>{{end}}` +
			`{{range .Pages}}<p>{{.Slug}}{{if .Restricted}}<r>{{addon "populi/mark" .}}</r>{{end}}</p>{{end}}`,
		"themes/lv/templates/page.html": `<t>{{.Page.Title}}</t>{{with .Page.Addons.populi}}<plan>{{.plan}}</plan>{{end}}`,
	}
	files := map[string]string{
		"addons/populi/addon.yaml":          "contract: 1\nfrontmatter: [plan]\nrestricted: {dir: club}\ndata: data.yaml\n",
		"addons/populi/data.yaml":           "motto: Join us\n",
		"addons/populi/templates/mark.html": `<mark>{{range .Access}}{{.}}{{end}}</mark>`,
		"pages/x.md":                        "---\ntitle: X\npublished: true\npopuli: {plan: gold}\n---\n\nX.\n",
	}
	for k, v := range theme {
		files[k] = v
	}
	dir := addonSite(t, files)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	idx := read(t, out, "index.html")
	if !strings.Contains(idx, "<has>Join us</has>") || !strings.Contains(idx, "<p>b1<r><mark>basic</mark></r></p>") {
		t.Errorf("index.html:\n%s", idx)
	}
	if p := read(t, out, "x.html"); !strings.Contains(p, "<plan>gold</plan>") {
		t.Errorf("x.html:\n%s", p)
	}

	// The theme's own mark.
	files["themes/lv/templates/addons/populi/mark.html"] = `<own>{{.Slug}}</own>`
	dir = addonSite(t, files)
	if err := Run(dir, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	if idx := read(t, filepath.Join(dir, "out"), "index.html"); !strings.Contains(idx, "<r><own>b1</own></r>") {
		t.Errorf("the theme's mark:\n%s", idx)
	}

	// No add-on: the same theme builds, without it.
	files = map[string]string{"site.yaml": addonsSiteYAML}
	for k, v := range theme {
		files[k] = v
	}
	dir = addonSite(t, files)
	// No add-on serves the levelSite's restricted pages: take them out.
	for _, s := range []string{"b1", "a1", "v1"} {
		os.Remove(filepath.Join(dir, "pages", s+".md"))
	}
	if err := Run(dir, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	if idx := read(t, filepath.Join(dir, "out"), "index.html"); !strings.Contains(idx, "<none></none>") {
		t.Errorf("without the add-on:\n%s", idx)
	}
}

// An add-on's pages: built with the theme's addons/<name>.html, in the
// add-on's words, or the site's when it has published the slug.
func TestBuildAddonPages(t *testing.T) {
	files := map[string]string{
		"addons/populi/addon.yaml":               "contract: 1\nrestricted: {dir: club}\npages:\n  - {role: signin, slug: signin}\n  - {role: account, slug: account}\n",
		"addons/populi/pages/signin.md":          "---\ntitle: Sign in\n---\n\nThe add-on's words.\n",
		"addons/populi/pages/account.md":         "---\ntitle: Account\n---\n\nIts account.\n",
		"pages/account.md":                       "---\ntitle: Your account\npublished: true\n---\n\nThe site's words.\n",
		"themes/lv/templates/addons/populi.html": `<a>{{.Addon.Name}}/{{.Addon.Role}}</a><t>{{.Page.Title}}</t>{{.Page.Content}}`,
	}
	dir := addonSite(t, files)
	out := filepath.Join(dir, "out")
	if err := Run(dir, out); err != nil {
		t.Fatal(err)
	}
	if p := read(t, out, "signin.html"); !strings.Contains(p, "<a>populi/signin</a><t>Sign in</t>") || !strings.Contains(p, "<p>The add-on's words.</p>") {
		t.Errorf("signin.html:\n%s", p)
	}
	if p := read(t, out, "account.html"); !strings.Contains(p, "<a>populi/account</a><t>Your account</t>") || !strings.Contains(p, "The site") {
		t.Errorf("account.html:\n%s", p)
	}

	for name, c := range map[string]struct {
		change map[string]string
		want   string
	}{
		"no theme template": {map[string]string{"themes/lv/templates/addons/populi.html": ""}, "the theme has no templates/addons/populi.html"},
		"no words":          {map[string]string{"addons/populi/pages/signin.md": ""}, "addons/populi has no pages/signin.md"},
		"restricted":        {map[string]string{"pages/account.md": "---\ntitle: A\npublished: true\naccess: [gold]\n---\n\nA.\n"}, "remove its access"},
	} {
		f := map[string]string{}
		for k, v := range files {
			f[k] = v
		}
		for k, v := range c.change {
			f[k] = v
		}
		dir := addonSite(t, f)
		if err := Run(dir, filepath.Join(dir, "out")); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}
