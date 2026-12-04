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

// The sample site with the members' add-on as populi init
// writes it (testdata/populi is a copy of populi's skeleton, kept in
// step with it by hand), with two levels and a license: the survey (in the nav, with
// an image and tags) is for basic members, and vip includes basic.
func levelsSampleSite(t *testing.T, name, src string) string {
	t.Helper()
	dir := sampleSite(t, name, src)
	addon := filepath.Join(dir, "addons", "populi")
	copyTree(t, filepath.Join("testdata", "populi"), addon)
	edit := func(file, old, new string) {
		t.Helper()
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(b), old) {
			t.Fatalf("%s lacks %q", file, old)
		}
		if err := os.WriteFile(file, []byte(strings.Replace(string(b), old, new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit(filepath.Join(addon, "membership.yaml"), "  - name: basic\n    label: Basic\n",
		"  - name: basic\n    label: Basic members\n  - name: vip\n    label: VIP\n    includes: [basic]\n")
	edit(filepath.Join(addon, "addon.yaml"), "  - {role: subscribe, slug: subscribe}\n",
		"  - {role: subscribe, slug: subscribe}\n  - {role: license, slug: license}\n")
	// The license is the site's page (populi-setup(7)).
	b, err := os.ReadFile(filepath.Join("testdata", "populi-license.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pages", "license.md"), b, 0o644); err != nil {
		t.Fatal(err)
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
			if strings.HasPrefix(m[1], "/account/") || strings.HasPrefix(m[1], "/membership/") {
				continue // the members' signet and service, not the site
			}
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

// Every theme that ships writes a members page once, in the members'
// directory, with its files there; the public lists name it, with its
// picture public, but never its text; the sitemap leaves it out.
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
			if _, err := os.Stat(filepath.Join(out, "harbour-survey.html")); !os.IsNotExist(err) {
				t.Errorf("harbour-survey.html is on the public site")
			}
			for _, f := range []string{"members/harbour-survey.html", "members/assets/harbour-survey/1a2b3c4d-quay.png",
				"members/.access.json", "assets/harbour-survey/1a2b3c4d-quay.png"} {
				if _, err := os.Stat(filepath.Join(out, f)); err != nil {
					t.Errorf("%s: %v", f, err)
				}
			}
			if strings.Contains(read(t, out, "sitemap.xml"), "harbour-survey") {
				t.Errorf("the sitemap names the members page")
			}
			for _, f := range []string{"index.html", "feed.xml"} {
				if !strings.Contains(read(t, out, f), "/members/harbour-survey.html") {
					t.Errorf("%s does not list the members page", f)
				}
			}
			page := read(t, out, "members/harbour-survey.html")
			for _, want := range []string{
				`src="/members/assets/harbour-survey/1a2b3c4d-quay.png"`,
				`href="/"`,
			} {
				if !strings.Contains(page, want) {
					t.Errorf("members/harbour-survey.html lacks %s", want)
				}
			}
			// Marked in the list, its levels named on it.
			if idx := read(t, out, "index.html"); !strings.Contains(idx, `<span class="members-mark">Members</span>`) {
				t.Errorf("index.html does not mark the members page")
			}
			if !strings.Contains(page, `<p class="members-note">For members: Basic members</p>`) {
				t.Errorf("members/harbour-survey.html does not name its level")
			}
			if strings.Contains(read(t, out, "about.html"), "members-note") {
				t.Errorf("a public page has the members note")
			}
			for _, gone := range []string{"basic", "vip"} {
				if _, err := os.Stat(filepath.Join(out, gone)); !os.IsNotExist(err) {
					t.Errorf("the site has a level's directory %s/", gone)
				}
			}
			// The add-on's pages, written by the theme's
			// addons/populi.html whether their words are the site's or
			// the add-on's, carry the script, told where things are, and
			// the box it fills, with the links that work without it;
			// every page links the account.
			boxes := map[string]string{
				"signin.html":    `<div class="membership" id="membership"><p class="membership-actions"><a href="/account/login?referrer=%2fsignin.html">Sign in</a> <a href="/account/register">Create an account</a></p></div>`,
				"signout.html":   `<div class="membership" id="membership"><p class="membership-actions"><a href="/account/logout">Sign out</a></p></div>`,
				"account.html":   `<div class="membership" id="membership"><p class="membership-actions"><a href="/account/login?referrer=%2fsignin.html">Sign in</a> <a href="/account/account">Change your password</a> <a href="/signout.html">Sign out</a></p></div>`,
				"subscribe.html": `<div class="membership" id="membership"><p class="membership-actions"><a href="/account/login?referrer=%2fsignin.html">Sign in</a> <a href="/signin.html">Become a member</a></p></div>`,
				"license.html":   `<div class="membership" id="membership" hidden></div>`,
			}
			for f, box := range boxes {
				body := read(t, out, f)
				for _, want := range []string{
					`<script src="/membership/members.js" defer data-service="/membership" data-signet="/account" data-signin="/signin.html" data-signout="/signout.html" data-manage="/account.html" data-subscribe="/subscribe.html" data-license="/license.html" data-register="/account/register"></script>`,
					box,
					`class="membership-noscript"`,
					`membership-page`,
					`href="/account.html"`,
				} {
					if !strings.Contains(body, want) {
						t.Errorf("%s lacks %s", f, want)
					}
				}
			}
			// Other pages have no box.
			for _, f := range []string{"index.html", "about.html", "members/harbour-survey.html"} {
				if strings.Contains(read(t, out, f), `id="membership"`) {
					t.Errorf("%s has the membership box", f)
				}
			}
			if !strings.Contains(page, `href="/account.html"`) {
				t.Errorf("members/harbour-survey.html does not link the account page")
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
			// No members' add-on: nothing of it on the site.
			if idx := read(t, out, "index.html"); strings.Contains(idx, "members.js") || strings.Contains(idx, `id="membership"`) ||
				strings.Contains(idx, "Account") {
				t.Errorf("a site without membership carries its script or box")
			}
			if broken := brokenLinks(t, out); len(broken) > 0 {
				t.Errorf("links to nothing:\n%s", strings.Join(broken, "\n"))
			}
		})
	}
}

// With register: false, no theme offers to create an account: not in
// the sign-in page's links, and not to the script.
func TestExampleThemesNoRegister(t *testing.T) {
	for name, src := range themeDirs {
		t.Run(name, func(t *testing.T) {
			dir := levelsSampleSite(t, name, src)
			p := filepath.Join(dir, "addons", "populi", "membership.yaml")
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(strings.Replace(string(b), "register: true", "register: false", 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(t.TempDir(), "site")
			if err := Run(dir, out); err != nil {
				t.Fatal(err)
			}
			body := read(t, out, "signin.html")
			for _, want := range []string{
				`data-register=""`,
				`<p class="membership-actions"><a href="/account/login?referrer=%2fsignin.html">Sign in</a></p>`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("signin.html lacks %s", want)
				}
			}
			if strings.Contains(body, "/account/register") {
				t.Errorf("signin.html offers to create an account")
			}
		})
	}
}
