// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"regexp"

	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/page"
)

// The levels of a site (scribe-content(5), access).
//
// A public page is written once, at the root of the site.  A page for
// members is written into the directory of every level it reaches (its
// own levels, and every level that includes one of them), and never at
// the root.  Each copy is rendered as seen from its level: the links
// and images in it, and the lists the templates get, point into that
// level's directory.  Who may open a directory is the web server's
// business; the builder only puts each page where it belongs.

// view is where a tree is being written from: the public site, or one
// level's directory.
type view struct {
	// level is the level being written, nil for the public site.
	level *config.Level
	// public holds the slugs of the published public pages.
	public map[string]bool
	// reach holds, for each published members page, the levels it is
	// copied to, in site.yaml's order.
	reach map[string][]config.Level
}

// newViews answers the public site's view, then one per level, over the
// published pages.
func newViews(site config.Site, live []page.Page) []*view {
	public := map[string]bool{}
	reach := map[string][]config.Level{}
	for _, p := range live {
		if p.Frontmatter.Access == nil {
			public[p.Slug] = true
		} else {
			reach[p.Slug] = site.Reach(p.Frontmatter.Access)
		}
	}
	views := []*view{{public: public, reach: reach}}
	for i := range site.Access {
		views = append(views, &view{level: &site.Access[i], public: public, reach: reach})
	}
	return views
}

// root is the address of the tree: "" for the public site, "/<dir>" for
// a level.
func (v *view) root() string {
	if v.level == nil {
		return ""
	}
	return "/" + v.level.Dir
}

// writes reports whether this tree holds a copy of the page: a public
// page in the public tree, a members page in each level it reaches.
func (v *view) writes(slug string) bool {
	if v.level == nil {
		return v.public[slug]
	}
	return v.reaches(slug, v.level.Name)
}

// sees reports whether the page is listed in this tree: the public
// pages everywhere, and a level's own members pages in it.
func (v *view) sees(slug string) bool {
	return v.public[slug] || v.writes(slug)
}

func (v *view) reaches(slug, level string) bool {
	for _, l := range v.reach[slug] {
		if l.Name == level {
			return true
		}
	}
	return false
}

// url is the address of a published page as seen from this tree, and
// false for a slug that is no published page.  A public page is at the
// root.  A members page is in this level when it reaches it, and
// otherwise in the first of its levels: a reader who lacks that level is
// sent on by the web server, to the login page or the subscribe page.
func (v *view) url(slug string) (string, bool) {
	if v.public[slug] {
		return "/" + slug + ".html", true
	}
	levels, ok := v.reach[slug]
	if !ok || len(levels) == 0 {
		return "", false
	}
	if v.level != nil && v.reaches(slug, v.level.Name) {
		return v.root() + "/" + slug + ".html", true
	}
	return "/" + levels[0].Dir + "/" + slug + ".html", true
}

// assets is the address of a page's files as seen from this tree: a
// public page's at the root, a members page's in this level, so that its
// files are never on the public site.
func (v *view) assets(slug string) string {
	if v.public[slug] {
		return "/assets/" + slug + "/"
	}
	return v.root() + "/assets/" + slug + "/"
}

// tagURL is the address of a tag's page in this tree.
func (v *view) tagURL(tag string) string {
	return v.root() + "/tags/" + tag + ".html"
}

// pageLink matches a link to a page of the site, as an author writes it.
var pageLink = regexp.MustCompile(`^/([a-z0-9][a-z0-9-]{0,63})\.html(#.*)?$`)

// link resolves a link in a page's text as seen from this tree: a link
// to a published page goes to its address here (url), and anything else
// is left as it is.
func (v *view) link(dest string) string {
	m := pageLink.FindStringSubmatch(dest)
	if m == nil {
		return dest
	}
	u, ok := v.url(m[1])
	if !ok {
		return dest
	}
	return u + m[2]
}
