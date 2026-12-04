// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/theme"
)

// The page types of the shipped themes that carry scholia's comments
// (scribe-themes(5)); the others do not.
var commentTypes = map[string]map[string]bool{
	"basic": {"page": true},
	"blog":  {"page": true, "wide": true},
	"news":  {"page": true, "brief": true, "feature": true},
	"docs":  {"page": true, "reference": true},
}

// A stand-in for scholia, the comments add-on: its two templates, each
// writing a mark the test looks for.
func withScholia(t *testing.T, dir string) {
	t.Helper()
	a := filepath.Join(dir, "addons", "scholia")
	for f, body := range map[string]string{
		"addon.yaml":             "contract: 1\nfrontmatter: [comments]\n",
		"templates/head.html":    `<meta name="scholia-head">`,
		"templates/section.html": `<section class="scholia" data-id="{{.Page.ID}}"></section>`,
	} {
		p := filepath.Join(a, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestThemesComments(t *testing.T) {
	for name, src := range themeDirs {
		t.Run(name, func(t *testing.T) {
			dir := sampleSite(t, name, src)
			th, err := theme.Load(dir, name)
			if err != nil {
				t.Fatal(err)
			}
			// Without scholia, nothing of it.
			plain := filepath.Join(t.TempDir(), "site")
			if err := Run(dir, plain); err != nil {
				t.Fatal(err)
			}
			for _, ty := range th.Types {
				if strings.Contains(read(t, plain, "type-"+ty.Name+".html"), "scholia") {
					t.Errorf("%s: scholia on a site without it", ty.Name)
				}
			}
			withScholia(t, dir)
			out := filepath.Join(t.TempDir(), "site")
			if err := Run(dir, out); err != nil {
				t.Fatal(err)
			}
			for _, ty := range th.Types {
				page := read(t, out, "type-"+ty.Name+".html")
				if !strings.Contains(page, `<meta name="scholia-head">`) {
					t.Errorf("%s: no scholia/head", ty.Name)
				}
				has := strings.Count(page, `<section class="scholia"`)
				switch want := commentTypes[name][ty.Name]; {
				case want && has != 1:
					t.Errorf("%s: scholia/section %d times, want once", ty.Name, has)
				case !want && has != 0:
					t.Errorf("%s: scholia/section on a type that takes no comments", ty.Name)
				}
				if has == 1 && strings.Index(page, `<section class="scholia"`) > strings.Index(page, "</main>") {
					t.Errorf("%s: the comments are outside main", ty.Name)
				}
			}
			for ty := range commentTypes[name] {
				if !hasType(th, ty) {
					t.Errorf("commentTypes names %s, which the theme does not have", ty)
				}
			}
		})
	}
}

func hasType(th *theme.Theme, name string) bool {
	for _, ty := range th.Types {
		if ty.Name == name {
			return true
		}
	}
	return false
}
