// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"

	"github.com/obtusenet/scribe/internal/addons"
	"github.com/obtusenet/scribe/internal/page"
)

// What the templates get of the site's add-ons (scribe-addons(5),
// TEMPLATES and PAGES).

// AddonView is .Addon, on a page an add-on supplies: the add-on, the
// page's role, and the add-on's data.
type AddonView struct {
	Name string
	Role string
	Data map[string]any
}

// addonPage is a page an add-on supplies that the site has not
// published: written with the add-on's words.
type addonPage struct {
	addon *addons.Addon
	role  string
	page  page.Page
}

// addonData is .Addons: each add-on's data, by name, an entry for every
// add-on of the site, so {{if .Addons.populi}} asks whether the site
// has it.
func addonData(set *addons.Set) map[string]map[string]any {
	out := map[string]map[string]any{}
	if set == nil {
		return out
	}
	for _, a := range set.List {
		d := a.Data
		if d == nil {
			d = map[string]any{}
		}
		out[a.Name] = d
	}
	return out
}

// loadAddonTemplates adds the add-ons' templates to the theme's:
// addons/<name>/templates/<x>.html as "<name>/<x>", each replaced by the
// theme's templates/addons/<name>/<x>.html when it has one, and the
// theme's templates/addons/<name>.html, which writes the add-on's pages,
// as "addons/<name>".  Only the add-ons the site has.
func loadAddonTemplates(t *template.Template, set *addons.Set, contentDir, themeTemplates string) error {
	if set == nil {
		return nil
	}
	parse := func(name, file string) error {
		b, err := os.ReadFile(file)
		if err != nil {
			return fmt.Errorf("build: %w", err)
		}
		if _, err := t.New(name).Parse(string(b)); err != nil {
			return fmt.Errorf("build: template %s (%s): %w", name, file, err)
		}
		return nil
	}
	for _, a := range set.List {
		for _, dir := range []string{
			filepath.Join(contentDir, addons.Dir, a.Name, "templates"),
			filepath.Join(themeTemplates, "addons", a.Name),
		} {
			files, err := filepath.Glob(filepath.Join(dir, "*.html"))
			if err != nil {
				return err
			}
			for _, f := range files {
				if err := parse(a.Name+"/"+strings.TrimSuffix(filepath.Base(f), ".html"), f); err != nil {
					return err
				}
			}
		}
		pageTpl := filepath.Join(themeTemplates, "addons", a.Name+".html")
		if _, err := os.Stat(pageTpl); err == nil {
			if err := parse("addons/"+a.Name, pageTpl); err != nil {
				return err
			}
		} else if len(a.Pages) > 0 {
			return fmt.Errorf("build: the theme has no templates/addons/%s.html, which writes the pages addons/%s supplies (scribe-addons(5), PAGES)", a.Name, a.Name)
		}
	}
	return nil
}

// addonFunc is the addon function of the templates: {{addon
// "populi/members-mark" .}} writes the add-on's template, or nothing on
// a site without it.  A function, not {{template}}: html/template
// refuses a {{template}} of a template that is not there even in a
// branch that is never taken, and a theme has to build with and without
// each add-on.
func addonFunc(t *template.Template) func(string, any) (template.HTML, error) {
	return func(name string, data any) (template.HTML, error) {
		if !strings.Contains(name, "/") || strings.HasPrefix(name, "addons/") {
			return "", fmt.Errorf("addon %q: an add-on's template, <add-on>/<template>", name)
		}
		tt := t.Lookup(name)
		if tt == nil {
			return "", nil
		}
		var buf bytes.Buffer
		if err := tt.Execute(&buf, data); err != nil {
			return "", err
		}
		return template.HTML(buf.String()), nil
	}
}

// noAddon stands for addonFunc while the templates are parsed.
func noAddon(string, any) (template.HTML, error) { return "", nil }

// addonPages answers, for each page the site's add-ons supply, whether
// the site has published it (the site's words; it must be public) or
// not (the add-on's words, from its pages/<slug>.md).
func addonPages(set *addons.Set, contentDir string, bySlug map[string]page.Page) ([]addonPage, error) {
	var out []addonPage
	if set == nil {
		return nil, nil
	}
	for i := range set.List {
		a := &set.List[i]
		for _, ap := range a.Pages {
			p, ok := bySlug[ap.Slug]
			if ok && p.Frontmatter.Published {
				if p.Frontmatter.Access != nil {
					return nil, fmt.Errorf("build: pages/%s.md is the %s page of addons/%s, which visitors who are not signed in are sent to: remove its access", p.Slug, ap.Role, a.Name)
				}
				continue
			}
			f := filepath.Join(contentDir, addons.Dir, a.Name, "pages", ap.Slug+".md")
			raw, err := os.ReadFile(f)
			if errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("build: the site has no published page %s, and addons/%s has no pages/%s.md for it", ap.Slug, a.Name, ap.Slug)
			}
			if err != nil {
				return nil, fmt.Errorf("build: %w", err)
			}
			wp, err := page.Parse(ap.Slug, raw)
			if err != nil {
				return nil, fmt.Errorf("build: addons/%s/pages/%s.md: %w", a.Name, ap.Slug, err)
			}
			if wp.Frontmatter.Access != nil {
				return nil, fmt.Errorf("build: addons/%s/pages/%s.md: an add-on's page is public: remove its access", a.Name, ap.Slug)
			}
			out = append(out, addonPage{addon: a, role: ap.Role, page: *wp})
		}
	}
	return out, nil
}

// addonPageOf answers the add-on that supplies the page of a slug, and
// its role; nil when none does.
func (b *builder) addonPageOf(slug string) (*AddonView, string) {
	if b.addons == nil {
		return nil, ""
	}
	for _, a := range b.addons.List {
		for _, ap := range a.Pages {
			if ap.Slug == slug {
				return &AddonView{Name: a.Name, Role: ap.Role, Data: addonData(b.addons)[a.Name]}, "addons/" + a.Name
			}
		}
	}
	return nil, ""
}

// addonURLFunc is the addonurl function of the templates: {{addonurl
// "populi" "manage"}} is the address of the page an add-on supplies for
// that role, "" when the site has no such add-on or it no such page, so
// a theme links to it only on a site that has it.  An add-on's pages are
// public: /<slug>.html.
func addonURLFunc(set *addons.Set) func(string, string) string {
	return func(name, role string) string {
		a := set.Get(name)
		if a == nil {
			return ""
		}
		for _, p := range a.Pages {
			if p.Role == role {
				return "/" + p.Slug + ".html"
			}
		}
		return ""
	}
}

// noAddonURL stands for addonURLFunc while the templates are parsed.
func noAddonURL(string, string) string { return "" }
