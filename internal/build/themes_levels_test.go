// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The sample site with levels: the survey (in the nav, with an image
// and tags) is for basic members, and vip includes basic.
func levelsSampleSite(t *testing.T, name, src string) string {
	t.Helper()
	dir := sampleSite(t, name, src)
	site, err := os.ReadFile(filepath.Join(dir, "site.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	site = append(site, []byte("access:\n  - name: basic\n    label: Basic members\n  - name: vip\n    label: VIP\n    includes: [basic]\nmembership:\n  enabled: true\n  license: license\n")...)
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), site, 0o644); err != nil {
		t.Fatal(err)
	}
	// The pages membership names: the examples' (scribe-membership(7)).
	examples := filepath.Join("..", "..", "examples", "membership", "pages")
	files, err := os.ReadDir(examples)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(examples, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "pages", f.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(dir, "pages", "harbour-survey.md")
	survey, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.Replace(string(survey), "tags:\n", "access: [basic]\ntags:\n", 1)
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

var localRef = regexp.MustCompile(`(?:href|src)="(/[^"#?]*)`)

// brokenLinks answers the links and images of the site's HTML that point
// at a file the site does not have.
func brokenLinks(t *testing.T, out string) []string {
	t.Helper()
	var broken []string
	_ = filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".html" {
			return err
		}
		b, _ := os.ReadFile(p)
		for _, m := range localRef.FindAllStringSubmatch(string(b), -1) {
			target := filepath.Join(out, filepath.FromSlash(m[1]))
			if strings.HasSuffix(m[1], "/") {
				target = filepath.Join(target, "index.html")
			}
			if _, err := os.Stat(target); err != nil {
				rel, _ := filepath.Rel(out, p)
				broken = append(broken, rel+" → "+m[1])
			}
		}
		return nil
	})
	return broken
}

// Every theme that ships writes a members page as seen from its level:
// the level's name in the masthead, the home link to the level's front
// page, the page's image and tags in the level's directory; and nothing
// on the public site names the page.
func TestExampleThemesWithLevels(t *testing.T) {
	for name, src := range themeDirs {
		t.Run(name, func(t *testing.T) {
			dir := levelsSampleSite(t, name, src)
			out := filepath.Join(t.TempDir(), "site")
			if *themesOut != "" {
				out = filepath.Join(*themesOut, name+"-levels")
				os.RemoveAll(out)
			}
			if err := Run(dir, out); err != nil {
				t.Fatal(err)
			}
			for _, f := range []string{"harbour-survey.html", "assets/harbour-survey/1a2b3c4d-quay.png"} {
				if _, err := os.Stat(filepath.Join(out, f)); !os.IsNotExist(err) {
					t.Errorf("%s is on the public site", f)
				}
			}
			for _, f := range []string{"index.html", "about.html", "feed.xml", "sitemap.xml"} {
				if strings.Contains(read(t, out, f), "harbour-survey") {
					t.Errorf("the public %s names the members page", f)
				}
			}
			page := read(t, out, "basic/harbour-survey.html")
			for _, want := range []string{
				`<span class="level">Basic members</span>`,
				`href="/basic/"`,
				`src="/basic/assets/harbour-survey/1a2b3c4d-quay.png"`,
			} {
				if !strings.Contains(page, want) {
					t.Errorf("basic/harbour-survey.html lacks %s", want)
				}
			}
			if strings.Contains(page, `href="/tags/`) {
				t.Errorf("basic/harbour-survey.html links to the public tags")
			}
			if !strings.Contains(read(t, out, "vip/harbour-survey.html"), `<span class="level">VIP</span>`) {
				t.Errorf("vip/harbour-survey.html lacks its level's name")
			}
			// The level's front page lists the survey where the level has it.
			if idx := read(t, out, "basic/index.html"); !strings.Contains(idx, `href="/basic/harbour-survey.html"`) {
				t.Errorf("basic/index.html does not link the survey in the level")
			}
			// A search box searches its own tree's index.
			if strings.Contains(page, "data-site-search ") {
				if !strings.Contains(page, `data-site-search-index="/basic/search-index.json"`) {
					t.Errorf("basic/harbour-survey.html's search box does not load the level's index")
				}
				if !strings.Contains(read(t, out, "index.html"), `data-site-search-index="/search-index.json"`) {
					t.Errorf("the public search box does not load the public index")
				}
			}
			// The membership pages carry the script, told where things
			// are, and the box it fills; every page links the account.
			for _, f := range []string{"signin.html", "signout.html", "account.html", "subscribe.html", "license.html"} {
				body := read(t, out, f)
				for _, want := range []string{
					`<script src="/site-members.js" defer data-service="/membership" data-signet="/account" data-signin="/signin.html" data-signout="/signout.html" data-manage="/account.html" data-subscribe="/subscribe.html" data-license="/license.html"></script>`,
					`<div class="membership" id="membership" hidden></div>`,
					`href="/account.html"`,
				} {
					if !strings.Contains(body, want) {
						t.Errorf("%s lacks %s", f, want)
					}
				}
			}
			if !strings.Contains(page, `href="/account.html"`) {
				t.Errorf("basic/harbour-survey.html does not link the account page")
			}
			if broken := brokenLinks(t, out); len(broken) > 0 {
				t.Errorf("links to nothing:\n%s", strings.Join(broken, "\n"))
			}
		})
	}
}

// Without levels, every link of every theme points at a file the site
// has, as before.
func TestExampleThemesLinks(t *testing.T) {
	for name, src := range themeDirs {
		t.Run(name, func(t *testing.T) {
			dir := sampleSite(t, name, src)
			out := filepath.Join(t.TempDir(), "site")
			if err := Run(dir, out); err != nil {
				t.Fatal(err)
			}
			// No membership: nothing of it on the site.
			if idx := read(t, out, "index.html"); strings.Contains(idx, "site-members.js") || strings.Contains(idx, `id="membership"`) {
				t.Errorf("a site without membership carries its script or box")
			}
			if broken := brokenLinks(t, out); len(broken) > 0 {
				t.Errorf("links to nothing:\n%s", strings.Join(broken, "\n"))
			}
		})
	}
}
