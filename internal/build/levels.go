// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"regexp"

	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/page"
)

// The pages for members (scribe-content(5), access).
//
// The site is written once.  A public page is at /<slug>.html and its
// files at /assets/<slug>/.  A page for members is at
// /<members>/<slug>.html and its files at /<members>/assets/<slug>/,
// whatever its levels, where <members> is site.yaml's membership: dir.
// Every list has every published page, the members' pages with the
// rest (without their text): the member service, asked by the web
// server, decides page by page who may open one, from the access file
// the build writes beside them (accessFile).

// view is how the site's pages are addressed.
type view struct {
	// public holds the slugs of the published public pages.
	public map[string]bool
	// members holds, for each published members page, its levels as its
	// front matter names them.
	members map[string][]string
	// dir is the members' directory, "" when membership is off.
	dir string
}

// newView answers the view of the published pages.
func newView(site config.Site, live []page.Page) *view {
	v := &view{public: map[string]bool{}, members: map[string][]string{}}
	if site.MembershipOn() {
		v.dir = site.Membership.Dir
	}
	for _, p := range live {
		if p.Frontmatter.Access == nil {
			v.public[p.Slug] = true
		} else if v.dir != "" {
			v.members[p.Slug] = p.Frontmatter.Access
		}
	}
	return v
}

// isMembers reports whether the slug is a published members page.
// newRestrictedView is the view of a site whose restricted pages an
// add-on serves (scribe-addons(5)): every page with access goes to its
// directory, the names as they are, for the add-on to read.
func newRestrictedView(dir string, live []page.Page) *view {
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
