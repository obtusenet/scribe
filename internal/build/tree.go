// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"fmt"
	"html/template"
	"net/url"
	"os"
	"path/filepath"
	"sort"

	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/page"
	"github.com/obtusenet/scribe/internal/theme"
)

// builder holds what every tree of one build shares.
type builder struct {
	site       config.Site
	th         *theme.Theme
	contentDir string
	tmp        string
	live       []page.Page // the published pages, newest first
	bySlug     map[string]page.Page
	cp         copier // puts files into tmp
	// builtin are the membership pages the site has no published page
	// for, written with scribe's words in the public tree.
	builtin []config.MemberPage
}

// indexData is what index.html and sitemap.xml.tmpl receive.
type indexData struct {
	Site      config.Site
	Pages     []PageView
	Nav       []PageView
	Tags      []string
	Level     *config.Level
	Levels    []config.Level
	Subscribe string
	// Membership is the addresses of the membership pages and of the
	// member service; nil when membership is off.
	Membership *MembershipView
}

// pageData is what a page type's template receives.
type pageData struct {
	Site      config.Site
	Page      PageView
	Nav       []PageView
	Tags      []string
	Level     *config.Level
	Levels    []config.Level
	Subscribe string
	// Membership is the addresses of the membership pages and of the
	// member service; nil when membership is off.
	Membership *MembershipView
}

// tagData is what tags.html receives.
type tagData struct {
	Site      config.Site
	Tag       string
	Pages     []PageView
	Tags      []string
	Nav       []PageView
	Level     *config.Level
	Levels    []config.Level
	Subscribe string
	// Membership is the addresses of the membership pages and of the
	// member service; nil when membership is off.
	Membership *MembershipView
}

// tree is what one tree of the site was written with; the public one's
// pages make the feed and the sitemap.
type tree struct {
	data indexData
}

// MembershipView is what templates get of the membership section: the
// address of each page it names (as /slug.html), of the member service
// and of the members' signet, for the theme's script, and the members'
// signet's own pages, for links that work without it.  License is
// empty when there is none.
type MembershipView struct {
	Service   string
	Signet    string
	Signin    string
	Signout   string
	Manage    string
	Subscribe string
	License   string
	// Page is the membership page being written: signin, signout,
	// manage, subscribe or license; "" on every other page.
	Page string
	// Login is the members' signet's sign-in, coming back to the
	// sign-in page.
	Login string
	// Register is the members' signet's account creation, "" when
	// membership: register is false.
	Register string
	// Logout is the members' signet's sign-out.
	Logout string
	// Account is the members' signet's own account page: password,
	// second factor.
	Account string
}

// membershipView is the membership section as templates get it, nil
// when membership is off.
func (b *builder) membershipView() *MembershipView {
	if !b.site.MembershipOn() {
		return nil
	}
	m := b.site.Membership
	u := func(slug string) string {
		if slug == "" {
			return ""
		}
		return "/" + slug + ".html"
	}
	mv := &MembershipView{
		Service: m.Service, Signet: m.Signet,
		Signin: u(m.Signin), Signout: u(m.Signout), Manage: u(m.Manage), Subscribe: u(m.Subscribe), License: u(m.License),
		Login:   m.Signet + "/login?referrer=" + url.QueryEscape(u(m.Signin)),
		Logout:  m.Signet + "/logout",
		Account: m.Signet + "/account",
	}
	if m.RegisterOn() {
		mv.Register = m.Signet + "/register"
	}
	return mv
}

// membershipOn is the membership view for the page of role: the same
// view, with Page set; nil when membership is off.
func membershipOn(mv *MembershipView, role string) *MembershipView {
	if mv == nil || role == "" {
		return mv
	}
	c := *mv
	c.Page = role
	return &c
}

// pageTemplate answers the template that writes a page: membership.html
// for a membership page of a theme that has one, else the page's type.
func (b *builder) pageTemplate(tpl *template.Template, slug, typ, role string) (string, error) {
	if role != "" && tpl.Lookup("membership") != nil {
		return "membership", nil
	}
	if typ == "" {
		typ = "page"
	}
	if !b.th.HasType(typ) {
		return "", fmt.Errorf("build: page %q: theme %s has no page type %q", slug, b.th.Dir, typ)
	}
	return typ, nil
}

// subscribeURL is the address of the subscribe page, empty when
// membership is off.
func (b *builder) subscribeURL() string {
	if slug := b.site.SubscribeSlug(); slug != "" {
		return "/" + slug + ".html"
	}
	return ""
}

// toView renders a page as seen from a tree.
func (b *builder) toView(p page.Page, v *view) PageView {
	u, _ := v.url(p.Slug)
	return PageView{
		Frontmatter: p.Frontmatter,
		Slug:        p.Slug,
		URL:         u,
		Content:     template.HTML(renderIn(p.Body, b.contentDir, p.Slug, b.site.Images.Sizes, b.site.Videos(), v)),
	}
}

// templatesFor answers the theme's HTML templates with the functions
// whose answer depends on the tree.  base is never executed itself, so
// it can be cloned for each tree.
func templatesFor(base *template.Template, v *view) (*template.Template, error) {
	t, err := base.Clone()
	if err != nil {
		return nil, fmt.Errorf("build: templates: %w", err)
	}
	return t.Funcs(template.FuncMap{"tagurl": v.tagURL}), nil
}

// tree writes one tree of the site: the public site at the root, or a
// level's directory.  It lists the pages the tree sees (the public ones,
// and a level's own), and writes the ones it holds, with their files.
func (b *builder) tree(v *view, base *template.Template) (tree, error) {
	tpl, err := templatesFor(base, v)
	if err != nil {
		return tree{}, err
	}
	dir := filepath.Join(b.tmp, filepath.FromSlash(v.root()))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return tree{}, err
	}

	var pages []PageView
	for _, p := range b.live {
		if v.sees(p.Slug) {
			pages = append(pages, b.toView(p, v))
		}
	}
	var nav []PageView
	for _, slug := range b.site.Nav {
		p := b.bySlug[slug]
		if p.Frontmatter.Published && v.sees(slug) {
			nav = append(nav, b.toView(p, v))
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

	data := indexData{b.site, pages, nav, tags, v.level, b.site.Access, b.subscribeURL(), b.membershipView()}
	for _, pv := range pages {
		if !v.writes(pv.Slug) {
			continue
		}
		// A membership page is public, so only the public tree has one.
		role := ""
		if v.level == nil {
			role = b.site.MemberPageRole(pv.Slug)
		}
		name, err := b.pageTemplate(tpl, pv.Slug, pv.Frontmatter.Template, role)
		if err != nil {
			return tree{}, err
		}
		pd := pageData{b.site, pv, nav, tags, v.level, b.site.Access, data.Subscribe, membershipOn(data.Membership, role)}
		if err := execTo(tpl, name, filepath.Join(dir, pv.Slug+".html"), pd); err != nil {
			return tree{}, err
		}
		if err := b.cp.assetDir(b.contentDir, dir, pv.Slug, pv.Content); err != nil {
			return tree{}, err
		}
	}

	// The membership pages the site has no page for, with scribe's
	// words: an HTML file only, in no list, the feed or the sitemap.
	if v.level == nil {
		for _, mp := range b.builtin {
			w, _ := b.site.BuiltinPage(mp.Role)
			pv := PageView{
				Frontmatter: page.Frontmatter{Title: w.Title, Description: w.Description, Published: true},
				Slug:        mp.Slug,
				URL:         "/" + mp.Slug + ".html",
				Content:     template.HTML(renderMD(w.Body)),
				Builtin:     true,
			}
			name, err := b.pageTemplate(tpl, mp.Slug, "", mp.Role)
			if err != nil {
				return tree{}, err
			}
			pd := pageData{b.site, pv, nav, tags, nil, b.site.Access, data.Subscribe, membershipOn(data.Membership, mp.Role)}
			if err := execTo(tpl, name, filepath.Join(dir, mp.Slug+".html"), pd); err != nil {
				return tree{}, err
			}
		}
	}

	// Tag pages are optional: without a "tags" template they are skipped.
	if len(tags) > 0 && tpl.Lookup("tags") != nil {
		if err := os.MkdirAll(filepath.Join(dir, "tags"), 0o755); err != nil {
			return tree{}, err
		}
		for _, tag := range tags {
			td := tagData{b.site, tag, byTag[tag], tags, nav, v.level, b.site.Access, data.Subscribe, data.Membership}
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
