// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/url"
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
	// builtin are the membership pages the site has no published page
	// for, written with scribe's words.
	builtin []config.MemberPage
	// addons are the site's add-ons; fromAddons the pages they supply
	// that the site has not published, written with their words.
	addons     *addons.Set
	fromAddons []addonPage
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
	// Addons is each add-on's data, by name (scribe-addons(5)).
	Addons map[string]map[string]any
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
	// Addons is each add-on's data, by name (scribe-addons(5)).
	Addons map[string]map[string]any
	// Addon is, on a page an add-on supplies, the add-on and the page's
	// role; nil on every other page.
	Addon *AddonView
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
	// Addons is each add-on's data, by name (scribe-addons(5)).
	Addons map[string]map[string]any
}

// tree is what the site was written with; its pages make the feed and
// the sitemap.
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

// toView renders a page.  inList is a page in a list, the feed or a tag
// page: a members page there has no Content, so its text is only ever
// on its own page, behind the web server.
func (b *builder) toView(p page.Page, v *view, inList bool) PageView {
	u, _ := v.url(p.Slug)
	pv := PageView{
		Frontmatter: p.Frontmatter,
		Slug:        p.Slug,
		URL:         u,
		Members:     p.Frontmatter.Access != nil,
		Restricted:  p.Frontmatter.Access != nil,
	}
	pv.Picture, pv.PictureSrcset, _ = picture(p.Body, b.contentDir, p.Slug)
	if !(inList && pv.Members) {
		pv.Content = template.HTML(renderIn(p.Body, b.contentDir, p.Slug, b.site.Images.Sizes, b.site.Videos(), v))
	}
	return pv
}

// onlyPublic answers the pages that are not for members.
func onlyPublic(pages []PageView) []PageView {
	out := make([]PageView, 0, len(pages))
	for _, p := range pages {
		if !p.Members {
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
	return t.Funcs(template.FuncMap{"tagurl": v.tagURL, "levels": b.levelLabels, "addon": addonFunc(t)}), nil
}

// levelLabels is the levels function of the templates: the labels of
// the levels a page is for, as its access names them; empty for a
// public page.
func (b *builder) levelLabels(p PageView) []string {
	out := make([]string, 0, len(p.Access))
	for _, n := range p.Access {
		if l, ok := b.site.Level(n); ok {
			out = append(out, l.Label)
		} else {
			out = append(out, n)
		}
	}
	return out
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
	data := indexData{b.site, pages, nav, tags, nil, b.site.Access, b.subscribeURL(), b.membershipView(), ad}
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
		role := ""
		if pv.Members {
			where = filepath.Join(dir, v.dir)
		} else {
			role = b.site.MemberPageRole(pv.Slug)
		}
		name, err := b.pageTemplate(tpl, pv.Slug, pv.Frontmatter.Template, role)
		if err != nil {
			return tree{}, err
		}
		// A page an add-on supplies, which the site has published: its
		// words, the add-on's template.
		av, addonTpl := b.addonPageOf(pv.Slug)
		if av != nil && !pv.Members {
			name = addonTpl
		} else {
			av = nil
		}
		pd := pageData{b.site, pv, nav, tags, nil, b.site.Access, data.Subscribe, membershipOn(data.Membership, role), ad, av}
		if err := execTo(tpl, name, filepath.Join(where, pv.Slug+".html"), pd); err != nil {
			return tree{}, err
		}
		if err := b.cp.assetDir(b.contentDir, where, pv.Slug, pv.Content); err != nil {
			return tree{}, err
		}
		// A members page's picture is public, for the lists.
		if pv.Members {
			if _, _, refs := picture(p.Body, b.contentDir, p.Slug); refs != "" {
				if err := b.cp.assetDir(b.contentDir, dir, pv.Slug, refs); err != nil {
					return tree{}, err
				}
			}
		}
	}

	// The membership pages the site has no page for, with scribe's
	// words: an HTML file only, in no list, the feed or the sitemap.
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
		pd := pageData{b.site, pv, nav, tags, nil, b.site.Access, data.Subscribe, membershipOn(data.Membership, mp.Role), ad, nil}
		if err := execTo(tpl, name, filepath.Join(dir, mp.Slug+".html"), pd); err != nil {
			return tree{}, err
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
			Builtin:     true,
		}
		av := &AddonView{Name: ap.addon.Name, Role: ap.role, Data: ad[ap.addon.Name]}
		pd := pageData{b.site, pv, nav, tags, nil, b.site.Access, data.Subscribe, data.Membership, ad, av}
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
			td := tagData{b.site, tag, byTag[tag], tags, nav, nil, b.site.Access, data.Subscribe, data.Membership, ad}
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
