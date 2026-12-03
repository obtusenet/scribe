// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"encoding/json"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"

	"github.com/obtusenet/scribe/internal/addons"
	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/page"
	"github.com/obtusenet/scribe/internal/theme"
)

// builder holds what the build shares.
type builder struct {
	site       config.Site
	th         *theme.Theme
	contentDir string
	tmp        string
	live       []page.Page // the published pages, newest first
	bySlug     map[string]page.Page
	cp         copier // puts files into tmp
	// addons are the site's add-ons; fromAddons the pages they supply
	// that the site has not published, written with their words.
	addons     *addons.Set
	fromAddons []addonPage
}

// indexData is what index.html and sitemap.xml.tmpl receive.
type indexData struct {
	Site  config.Site
	Pages []PageView
	Nav   []PageView
	Tags  []string
	// Addons is each add-on's data, by name (scribe-addons(5)).
	Addons map[string]map[string]any
}

// pageData is what a page type's template receives.
type pageData struct {
	Site config.Site
	Page PageView
	Nav  []PageView
	Tags []string
	// Addons is each add-on's data, by name (scribe-addons(5)).
	Addons map[string]map[string]any
	// Addon is, on a page an add-on supplies, the add-on and the page's
	// role; nil on every other page.
	Addon *AddonView
}

// tagData is what tags.html receives.
type tagData struct {
	Site  config.Site
	Tag   string
	Pages []PageView
	Tags  []string
	Nav   []PageView
	// Addons is each add-on's data, by name (scribe-addons(5)).
	Addons map[string]map[string]any
}

// tree is what the site was written with; its pages make the feed and
// the sitemap.
type tree struct {
	data indexData
}

// pageTemplate answers the template that writes a page: its type's.
func (b *builder) pageTemplate(slug, typ string) (string, error) {
	if typ == "" {
		typ = "page"
	}
	if !b.th.HasType(typ) {
		return "", fmt.Errorf("build: page %q: theme %s has no page type %q", slug, b.th.Dir, typ)
	}
	return typ, nil
}

// toView renders a page.  inList is a page in a list, the feed or a tag
// page: a members page there has no Content, so its text is only ever
// on its own page, behind the web server.
func (b *builder) toView(p page.Page, v *view, inList bool) PageView {
	u, _ := v.url(p.Slug)
	pv := PageView{
		Frontmatter: p.Frontmatter,
		Slug:        p.Slug,
		URL:         u,
		Restricted:  p.Frontmatter.Access != nil,
	}
	pv.Picture, pv.PictureSrcset, _ = picture(p.Body, b.contentDir, p.Slug)
	if !(inList && pv.Restricted) {
		pv.Content = template.HTML(renderIn(p.Body, b.contentDir, p.Slug, b.site.Images.Sizes, b.site.Videos(), v))
	}
	return pv
}

// onlyPublic answers the pages that are not for members.
func onlyPublic(pages []PageView) []PageView {
	out := make([]PageView, 0, len(pages))
	for _, p := range pages {
		if !p.Restricted {
			out = append(out, p)
		}
	}
	return out
}

// templatesFor answers the theme's HTML templates with the functions
// whose answer depends on the site.  base is never executed itself.
func (b *builder) templatesFor(base *template.Template, v *view) (*template.Template, error) {
	t, err := base.Clone()
	if err != nil {
		return nil, fmt.Errorf("build: templates: %w", err)
	}
	return t.Funcs(template.FuncMap{"tagurl": v.tagURL, "addon": addonFunc(t), "addonurl": addonURLFunc(b.addons)}), nil
}

// accessFile is the file, in the members' directory, that says each
// members page's levels: {"<slug>": ["basic", "vip"]}.  scribe-members
// reads it to decide who may open a page (scribe-members(8)); a name
// starting with a dot is never served.
const accessFile = ".access.json"

// tree writes the site: every published page, a members page and its
// files into the members' directory, the membership pages, the tag
// pages and the index.
func (b *builder) tree(v *view, base *template.Template) (tree, error) {
	tpl, err := b.templatesFor(base, v)
	if err != nil {
		return tree{}, err
	}
	dir := b.tmp

	var pages []PageView
	for _, p := range b.live {
		if _, ok := v.url(p.Slug); ok {
			pages = append(pages, b.toView(p, v, true))
		}
	}
	var nav []PageView
	for _, slug := range b.site.Nav {
		p := b.bySlug[slug]
		if _, ok := v.url(slug); ok && p.Frontmatter.Published {
			nav = append(nav, b.toView(p, v, true))
		}
	}
	// Tag index pages: one page per tag, listing the pages that carry it.
	byTag := map[string][]PageView{}
	for _, pv := range pages {
		for _, t := range pv.Tags {
			byTag[t] = append(byTag[t], pv)
		}
	}
	tags := make([]string, 0, len(byTag))
	for t := range byTag {
		tags = append(tags, t)
	}
	sort.Strings(tags)

	ad := addonData(b.addons)
	data := indexData{b.site, pages, nav, tags, ad}
	if v.dir != "" {
		if err := os.MkdirAll(filepath.Join(dir, v.dir), 0o755); err != nil {
			return tree{}, err
		}
		raw, err := json.Marshal(v.members)
		if err != nil {
			return tree{}, err
		}
		if err := os.WriteFile(filepath.Join(dir, v.dir, accessFile), append(raw, '\n'), 0o644); err != nil {
			return tree{}, err
		}
	}
	for _, p := range b.live {
		if _, ok := v.url(p.Slug); !ok {
			continue
		}
		pv := b.toView(p, v, false)
		where := dir
		if pv.Restricted {
			where = filepath.Join(dir, v.dir)
		}
		name, err := b.pageTemplate(pv.Slug, pv.Frontmatter.Template)
		if err != nil {
			return tree{}, err
		}
		// A page an add-on supplies, which the site has published: its
		// words, the add-on's template.
		av, addonTpl := b.addonPageOf(pv.Slug)
		if av != nil && !pv.Restricted {
			name = addonTpl
		} else {
			av = nil
		}
		pd := pageData{b.site, pv, nav, tags, ad, av}
		if err := execTo(tpl, name, filepath.Join(where, pv.Slug+".html"), pd); err != nil {
			return tree{}, err
		}
		if err := b.cp.assetDir(b.contentDir, where, pv.Slug, pv.Content); err != nil {
			return tree{}, err
		}
		// A members page's picture is public, for the lists.
		if pv.Restricted {
			if _, _, refs := picture(p.Body, b.contentDir, p.Slug); refs != "" {
				if err := b.cp.assetDir(b.contentDir, dir, pv.Slug, refs); err != nil {
					return tree{}, err
				}
			}
		}
	}

	// The pages an add-on supplies that the site has not published,
	// with the add-on's words: an HTML file only, in no list, the feed
	// or the sitemap.
	for _, ap := range b.fromAddons {
		fm := ap.page.Frontmatter
		fm.Published = true
		pv := PageView{
			Frontmatter: fm,
			Slug:        ap.page.Slug,
			URL:         "/" + ap.page.Slug + ".html",
			Content:     template.HTML(renderMD(ap.page.Body)),
		}
		av := &AddonView{Name: ap.addon.Name, Role: ap.role, Data: ad[ap.addon.Name]}
		pd := pageData{b.site, pv, nav, tags, ad, av}
		if err := execTo(tpl, "addons/"+ap.addon.Name, filepath.Join(dir, ap.page.Slug+".html"), pd); err != nil {
			return tree{}, err
		}
	}

	// Tag pages are optional: without a "tags" template they are skipped.
	if len(tags) > 0 && tpl.Lookup("tags") != nil {
		if err := os.MkdirAll(filepath.Join(dir, "tags"), 0o755); err != nil {
			return tree{}, err
		}
		for _, tag := range tags {
			td := tagData{b.site, tag, byTag[tag], tags, nav, ad}
			if err := execTo(tpl, "tags", filepath.Join(dir, "tags", tag+".html"), td); err != nil {
				return tree{}, err
			}
		}
	}

	if err := execTo(tpl, "index", filepath.Join(dir, "index.html"), data); err != nil {
		return tree{}, err
	}
	return tree{data}, nil
}
