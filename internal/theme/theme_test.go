// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const good = `name: Test
description: A theme for the tests.
types:
  - name: page
    label: Page
  - name: wide
    label: Wide
    description: Wider.
`

// site makes a content directory with a theme called t whose theme.yaml
// is spec, and the templates named.
func site(t *testing.T, spec string, files ...string) string {
	t.Helper()
	dir := t.TempDir()
	td := filepath.Join(dir, "themes", "t", "templates")
	if err := os.MkdirAll(td, 0o755); err != nil {
		t.Fatal(err)
	}
	if spec != "" {
		if err := os.WriteFile(filepath.Join(dir, "themes", "t", "theme.yaml"), []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(td, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

var all = []string{"page.html", "wide.html", "index.html", "feed.xml.tmpl", "sitemap.xml.tmpl"}

func TestLoad(t *testing.T) {
	dir := site(t, good, all...)
	th, err := Load(dir, "t")
	if err != nil {
		t.Fatal(err)
	}
	if th.Name != "Test" || th.Dir != "t" || len(th.Types) != 2 || !th.HasType("wide") || th.HasType("post") {
		t.Errorf("theme = %+v", th)
	}
	if th.Types[1].Description != "Wider." {
		t.Errorf("types = %+v", th.Types)
	}
	if th.Templates() != filepath.Join(dir, "themes", "t", "templates") {
		t.Errorf("Templates() = %s", th.Templates())
	}
}

func TestLoadRefuses(t *testing.T) {
	cases := []struct {
		name, spec string
		files      []string
		theme      string
		want       string
	}{
		{"no theme", good, all, "", "site.yaml has no theme"},
		{"bad name", good, all, "../x", "is not a theme name"},
		{"no directory", good, all, "gone", "no directory themes/gone"},
		{"no theme.yaml", "", all, "t", "themes/t/theme.yaml is missing"},
		{"unknown key", good + "colour: red\n", all, "t", "field colour not found"},
		{"no name", "types:\n  - name: page\n    label: P\n", all, "t", "name is required"},
		{"no page", "name: T\ntypes:\n  - name: wide\n    label: W\n", all, "t", "must include page"},
		{"no label", "name: T\ntypes:\n  - name: page\n", all, "t", `"page" has no label`},
		{"twice", "name: T\ntypes:\n  - name: page\n    label: P\n  - name: page\n    label: Q\n", all, "t", "declared twice"},
		{"reserved", "name: T\ntypes:\n  - name: page\n    label: P\n  - name: index\n    label: I\n", all, "t", `"index" is not a page type`},
		{"reserved membership", "name: T\ntypes:\n  - name: page\n    label: P\n  - name: membership\n    label: M\n", all, "t", `"membership" is not a page type`},
		{"bad type", "name: T\ntypes:\n  - name: Page\n    label: P\n", all, "t", "is not a type name"},
		{"type without file", good, []string{"page.html", "index.html", "feed.xml.tmpl", "sitemap.xml.tmpl"}, "t", "themes/t/templates/wide.html is missing"},
		{"no feed", good, []string{"page.html", "wide.html", "index.html", "sitemap.xml.tmpl"}, "t", "templates/feed.xml.tmpl is missing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := site(t, c.spec, c.files...)
			_, err := Load(dir, c.theme)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestLoadRefusesTheOldLayout(t *testing.T) {
	dir := site(t, good, all...)
	if err := os.Mkdir(filepath.Join(dir, "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Load(dir, "t")
	if err == nil || !strings.Contains(err.Error(), "move it to themes/t/templates") {
		t.Errorf("err = %v", err)
	}
}
