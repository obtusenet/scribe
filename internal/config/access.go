// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"fmt"
	"strings"

	"github.com/obtusenet/scribe/internal/page"
)

// reservedDirs are the directories the builder writes at the root of the
// site for itself, which a level's directory may not take.
var reservedDirs = map[string]bool{"tags": true, "assets": true}

// Level is a membership level of the site (site.yaml access).  A page
// that names a level is copied into the level's directory, and into the
// directory of every level that includes it; the web server decides who
// may open each directory.
type Level struct {
	// Name is what a page's access names: lowercase letters, digits
	// and dashes.
	Name string `yaml:"name" json:"name"`
	// Label is what the editor shows.  The name when not given.
	Label string `yaml:"label,omitempty" json:"label"`
	// Dir is the level's directory in the site, one path segment.  The
	// name when not given.
	Dir string `yaml:"dir,omitempty" json:"dir"`
	// Includes names the levels whose pages this level gets as well:
	// vip includes advanced, so a page for advanced is also in vip.
	Includes []string `yaml:"includes,omitempty" json:"includes,omitempty"`
	// Paid says a member of this level pays for it: they are current
	// only while the payment provider says they have paid.  Read and
	// shown, but not yet acted on: until scribe takes payments, a paid
	// level is like any other.
	Paid bool `yaml:"paid,omitempty" json:"paid,omitempty"`
}

// checkAccess validates the levels and fills their defaults.  It is
// called by Load, so a site whose levels are wrong does not build and
// the editor shows why.
func (s *Site) checkAccess() error {
	byName := make(map[string]bool, len(s.Access))
	byDir := make(map[string]string, len(s.Access))
	for i := range s.Access {
		l := &s.Access[i]
		if l.Name == "" {
			return fmt.Errorf("access: level %d has no name", i+1)
		}
		if !page.ValidSlug(l.Name) {
			return fmt.Errorf("access: level name %q: lowercase letters, digits and dashes only", l.Name)
		}
		if byName[l.Name] {
			return fmt.Errorf("access: level %q is declared twice", l.Name)
		}
		byName[l.Name] = true
		if l.Label == "" {
			l.Label = l.Name
		}
		if l.Dir == "" {
			l.Dir = l.Name
		}
		if !page.ValidSlug(l.Dir) {
			return fmt.Errorf("access: level %q: dir %q must be one directory name: lowercase letters, digits and dashes", l.Name, l.Dir)
		}
		if reservedDirs[l.Dir] {
			return fmt.Errorf("access: level %q: dir %q is the builder's own", l.Name, l.Dir)
		}
		if other, ok := byDir[l.Dir]; ok {
			return fmt.Errorf("access: levels %q and %q have the same dir %q", other, l.Name, l.Dir)
		}
		byDir[l.Dir] = l.Name
	}
	for _, l := range s.Access {
		seen := make(map[string]bool, len(l.Includes))
		for _, inc := range l.Includes {
			switch {
			case inc == l.Name:
				return fmt.Errorf("access: level %q includes itself", l.Name)
			case !byName[inc]:
				return fmt.Errorf("access: level %q includes %q, which is not a level", l.Name, inc)
			case seen[inc]:
				return fmt.Errorf("access: level %q includes %q twice", l.Name, inc)
			}
			seen[inc] = true
		}
	}
	if cycle := s.includeCycle(); cycle != nil {
		return fmt.Errorf("access: levels include each other in a circle: %s", strings.Join(cycle, " → "))
	}
	return nil
}

// includeCycle answers a circle of includes, as the names along it
// with the first repeated at the end, or nil when there is none.
func (s *Site) includeCycle() []string {
	const (
		unvisited = iota
		visiting
		done
	)
	state := make(map[string]int, len(s.Access))
	var path []string
	var visit func(name string) []string
	visit = func(name string) []string {
		switch state[name] {
		case visiting:
			for i, n := range path {
				if n == name {
					return append(append([]string{}, path[i:]...), name)
				}
			}
		case done:
			return nil
		}
		state[name] = visiting
		path = append(path, name)
		if l, ok := s.Level(name); ok {
			for _, inc := range l.Includes {
				if c := visit(inc); c != nil {
					return c
				}
			}
		}
		path = path[:len(path)-1]
		state[name] = done
		return nil
	}
	for _, l := range s.Access {
		if c := visit(l.Name); c != nil {
			return c
		}
	}
	return nil
}

// Level answers the level of that name.
func (s Site) Level(name string) (Level, bool) {
	for _, l := range s.Access {
		if l.Name == name {
			return l, true
		}
	}
	return Level{}, false
}

// covers reports whether level l gets the pages of level name: it is
// that level, or includes it, directly or through another level.
func (s Site) covers(l Level, name string) bool {
	seen := map[string]bool{}
	stack := []string{l.Name}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if n == name {
			return true
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		if lv, ok := s.Level(n); ok {
			stack = append(stack, lv.Includes...)
		}
	}
	return false
}

// Reach answers the levels a page with this access is copied to, in
// the order site.yaml declares them: every level that is one of names,
// or includes one of them.  Empty for a public page (no names).
func (s Site) Reach(names []string) []Level {
	var out []Level
	for _, l := range s.Access {
		for _, n := range names {
			if s.covers(l, n) {
				out = append(out, l)
				break
			}
		}
	}
	return out
}

// CheckAccess validates a page's access against the site's levels.  nil
// is a public page; an empty list, a name that is no level, or a name
// given twice is an error, so a mistake never makes a page public or
// gives it to the wrong readers.
func (s Site) CheckAccess(names []string) error {
	if err := page.CheckAccess(names); err != nil {
		return err
	}
	for _, n := range names {
		if _, ok := s.Level(n); !ok {
			if len(s.Access) == 0 {
				return fmt.Errorf("access names %q, but site.yaml declares no levels", n)
			}
			return fmt.Errorf("access names %q, which is not a level of the site", n)
		}
	}
	return nil
}

// PageURLs answers every address a page with this access has on the
// site: the public one for a public page, else one in each level it
// reaches, in site.yaml's order, so the first is in the first of them.
//
// With membership off a page for members is not built, and has none.
func (s Site) PageURLs(slug string, access []string) []string {
	if access == nil {
		return []string{s.BaseURL + "/" + slug + ".html"}
	}
	if !s.MembershipOn() {
		return nil
	}
	var out []string
	for _, l := range s.Reach(access) {
		out = append(out, s.BaseURL+"/"+l.Dir+"/"+slug+".html")
	}
	return out
}

// LevelNames answers the names of levels, in their order.
func LevelNames(levels []Level) []string {
	out := make([]string, len(levels))
	for i, l := range levels {
		out[i] = l.Name
	}
	return out
}

// LevelsEnv answers the site's levels as name=dir pairs separated by
// spaces, for a hook (scribe-hooks(8), SCRIBE_LEVELS); empty when the
// site has none.
//
// Empty too when membership is off: no level's directory is built.
func (s Site) LevelsEnv() string {
	if !s.MembershipOn() {
		return ""
	}
	pairs := make([]string, len(s.Access))
	for i, l := range s.Access {
		pairs[i] = l.Name + "=" + l.Dir
	}
	return strings.Join(pairs, " ")
}
