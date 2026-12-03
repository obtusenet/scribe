// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"regexp"

	"github.com/obtusenet/scribe/internal/page"
)

// The restricted pages (scribe-addons(5), RESTRICTED PAGES).
//
// The site is written once.  A public page is at /<slug>.html and its
// files at /assets/<slug>/.  A restricted page is at /<dir>/<slug>.html
// and its files at /<dir>/assets/<slug>/, where <dir> is the restricted
// directory of the add-on that serves them.  Every list has every
// published page, the restricted ones with the rest (without their
// text): the add-on, asked by the web server, decides page by page who
// may open one, from the access file the build writes beside them
// (accessFile).

// view is how the site's pages are addressed.
type view struct {
	// public holds the slugs of the published public pages.
	public map[string]bool
	// members holds, for each published restricted page, its access as
	// its front matter names it.
	members map[string][]string
	// dir is the restricted directory, "" when no add-on serves it.
	dir string
}

// newView answers the view of the published pages, the restricted ones
// in dir.  With no dir there are none: the build has refused a page
// with access.
func newView(dir string, live []page.Page) *view {
	v := &view{public: map[string]bool{}, members: map[string][]string{}, dir: dir}
	for _, p := range live {
		if p.Frontmatter.Access == nil {
			v.public[p.Slug] = true
		} else {
			v.members[p.Slug] = p.Frontmatter.Access
		}
	}
	return v
}

// isMembers reports whether the slug is a published restricted page.
func (v *view) isMembers(slug string) bool {
	_, ok := v.members[slug]
	return ok
}

// url is the address of a published page, and false for a slug that is
// no published page.
func (v *view) url(slug string) (string, bool) {
	switch {
	case v.public[slug]:
		return "/" + slug + ".html", true
	case v.isMembers(slug):
		return "/" + v.dir + "/" + slug + ".html", true
	}
	return "", false
}

// assets is the address of a page's files: a members page's are in the
// members' directory, so they are never public (but for its picture:
// picture.go).
func (v *view) assets(slug string) string {
	if v.isMembers(slug) {
		return "/" + v.dir + "/assets/" + slug + "/"
	}
	return "/assets/" + slug + "/"
}

// tagURL is the address of a tag's page.
func (v *view) tagURL(tag string) string {
	return "/tags/" + tag + ".html"
}

// pageLink matches a link to a page of the site, as an author writes it.
var pageLink = regexp.MustCompile(`^/([a-z0-9][a-z0-9-]{0,63})\.html(#.*)?$`)

// link resolves a link in a page's text: a link to a published page
// goes to its address (url), and anything else is left as it is.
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
