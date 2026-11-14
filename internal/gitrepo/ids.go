// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package gitrepo

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/obtusenet/scribe/internal/page"
)

// The page IDs.  Scribe gives a page its ID once:
// at creation, at its first publish, or by GiveIDs for the pages that
// were there before.  Nothing here ever changes an ID a page has.

// pageFiles reads the working copy and the live file of a page, either
// of which may be missing (nil).
func (r *Repo) pageFiles(slug string) (draft, live *page.Page, err error) {
	for _, f := range []struct {
		path string
		into **page.Page
	}{{r.draftPath(slug), &draft}, {r.pagePath(slug), &live}} {
		raw, rerr := os.ReadFile(f.path)
		if os.IsNotExist(rerr) {
			continue
		}
		if rerr != nil {
			return nil, nil, rerr
		}
		p, perr := page.Parse(slug, raw)
		if perr != nil {
			return nil, nil, fmt.Errorf("%s: %w", r.rel(f.path), perr)
		}
		*f.into = p
	}
	return draft, live, nil
}

func (r *Repo) rel(path string) string {
	if rel, err := filepath.Rel(r.dir, path); err == nil {
		return filepath.ToSlash(rel)
	}
	return path
}

// IDs maps each page ID to the slugs whose working copy or live file
// carries it.  A file that cannot be read is left out: it is reported
// wherever it is opened.
func (r *Repo) IDs() (map[string][]string, error) {
	slugs, err := r.listAll()
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, slug := range slugs {
		seen := map[string]bool{}
		for _, path := range []string{r.draftPath(slug), r.pagePath(slug)} {
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			p, err := page.Parse(slug, raw)
			if err != nil || p.Frontmatter.ID == "" || seen[p.Frontmatter.ID] {
				continue
			}
			seen[p.Frontmatter.ID] = true
			out[p.Frontmatter.ID] = append(out[p.Frontmatter.ID], slug)
		}
	}
	return out, nil
}

// Assigned is a page that GiveIDs gave an ID.
type Assigned struct {
	Slug string
	ID   string
}

// GiveIDs gives an ID to every page that lacks one, in one commit
// ("page-ids: N pages").  A page with a working copy and a live file
// gets the same ID in both: the one either already has, or a new one.
// A file that cannot be parsed stops it before anything is written.
// With dryRun nothing is written, and the IDs reported are the ones it
// would give.
func (r *Repo) GiveIDs(user string, dryRun bool) ([]Assigned, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	slugs, err := r.listAll()
	if err != nil {
		return nil, err
	}
	sort.Strings(slugs)
	type plan struct {
		slug        string
		id          string
		draft, live *page.Page
	}
	var plans []plan
	used := map[string]bool{}
	for _, slug := range slugs {
		draft, live, err := r.pageFiles(slug)
		if err != nil {
			return nil, err
		}
		id := ""
		need := false
		for _, p := range []*page.Page{draft, live} {
			if p == nil {
				continue
			}
			if p.Frontmatter.ID == "" {
				need = true
			} else if id == "" {
				id = p.Frontmatter.ID
			}
			used[p.Frontmatter.ID] = true
		}
		if need {
			plans = append(plans, plan{slug: slug, id: id, draft: draft, live: live})
		}
	}
	var out []Assigned
	for i := range plans {
		for plans[i].id == "" || (used[plans[i].id] && !planHas(plans[i].draft, plans[i].live, plans[i].id)) {
			plans[i].id = page.NewID()
		}
		used[plans[i].id] = true
		out = append(out, Assigned{Slug: plans[i].slug, ID: plans[i].id})
	}
	if dryRun || len(plans) == 0 {
		return out, nil
	}
	var paths []string
	for _, pl := range plans {
		for _, f := range []struct {
			p    *page.Page
			path string
			rel  string
		}{
			{pl.draft, r.draftPath(pl.slug), "drafts/" + pl.slug + ".md"},
			{pl.live, r.pagePath(pl.slug), "pages/" + pl.slug + ".md"},
		} {
			if f.p == nil || f.p.Frontmatter.ID == pl.id {
				continue
			}
			f.p.Frontmatter.ID = pl.id
			data, err := page.Render(f.p.Frontmatter, f.p.Body)
			if err != nil {
				return nil, err
			}
			if err := writeFileAtomic(f.path, data); err != nil {
				return nil, err
			}
			paths = append(paths, f.rel)
		}
	}
	if err := r.commitPaths(user, fmt.Sprintf("page-ids: %d pages", len(plans)), paths...); err != nil {
		return nil, err
	}
	return out, nil
}

// planHas says whether one of a page's own files already carries id, so
// that the ID it shares between them is not taken for another page's.
func planHas(draft, live *page.Page, id string) bool {
	return (draft != nil && draft.Frontmatter.ID == id) || (live != nil && live.Frontmatter.ID == id)
}
