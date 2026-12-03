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

// addonSite is levelSite without site.yaml membership or its pages
// (an empty body is not written), with addons/ given in extra.
func addonSite(t *testing.T, extra map[string]string) string {
	t.Helper()
	files := map[string]string{
		"site.yaml":          addonsSiteYAML,
		"pages/signin.md":    "",
		"pages/signout.md":   "",
		"pages/account.md":   "",
		"pages/subscribe.md": "",
	}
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
// block the site has not, a key not declared, an add-on and site.yaml
// membership both, a contract too new.
func TestBuildAddonRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		want  string
	}{
		"access, no add-on": {map[string]string{}, "no add-on serves the restricted pages"},
		"an unknown block": {map[string]string{
			"addons/populi/addon.yaml": "contract: 1\nrestricted: {dir: club}\n",
			"pages/x.md":               "---\ntitle: X\ncomments: {open: true}\n---\n\nX.\n",
		}, "pages/x.md: comments: the site has no add-on comments"},
		"an undeclared key": {map[string]string{
			"addons/populi/addon.yaml": "contract: 1\nrestricted: {dir: club}\n",
			"pages/x.md":               "---\ntitle: X\npopuli: {plan: gold}\n---\n\nX.\n",
		}, "populi.plan: populi declares no such key"},
		"both": {map[string]string{
			"addons/populi/addon.yaml": "contract: 1\nrestricted: {dir: club}\n",
			"site.yaml":                levelsSiteYAML,
		}, "site.yaml membership is on: one of the two"},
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
