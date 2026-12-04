// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Package addons reads the add-ons of a site (scribe-addons(5)): the
// directories of addons/ in the content repository, each with its
// addon.yaml, which says what the add-on adds to the site.  Scribe runs
// no code of an add-on's: it reads these files.
package addons

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/obtusenet/scribe/internal/page"
)

// Contract is the version of scribe-addons(5) this scribe reads.
const Contract = 1

// Dir is the add-ons' directory in the content repository.
const Dir = "addons"

// Addon is one add-on of the site.
type Addon struct {
	// Name is its directory's name, and its block's key in front matter.
	Name string
	// FrontMatter are the keys of its block.
	FrontMatter []string
	// Restricted is set when the add-on serves the restricted pages.
	Restricted *Restricted
	// Pages are the pages it supplies, which scribe builds in the theme.
	Pages []Page
	// Fields are what it adds to the editor's page details.
	Fields []Field
	// Data is its data file's contents, for the templates (.Addons);
	// an empty map without one.
	Data map[string]any
}

// Restricted is where the restricted pages are written.
type Restricted struct {
	// Dir is the built site's directory for them.
	Dir string `yaml:"dir"`
}

// Page is a page an add-on supplies.
type Page struct {
	Role string `yaml:"role"`
	Slug string `yaml:"slug"`
}

// Field is what an add-on adds to the page details.
type Field struct {
	// Key is a field of scribe's (OwnFields) or "<add-on>.<key>".
	Key string `yaml:"key" json:"key"`
	// Addon is the add-on's name, which the editor shows when it does
	// not answer.
	Addon string `yaml:"-" json:"addon"`
	Label string `yaml:"label,omitempty" json:"label,omitempty"`
	// Kind, for a key of the add-on's block: text, checks, choice or
	// flag.
	Kind    string `yaml:"kind,omitempty" json:"kind,omitempty"`
	Choices string `yaml:"choices,omitempty" json:"choices,omitempty"`
	Info    string `yaml:"info,omitempty" json:"info,omitempty"`
}

// OwnFields are scribe's fields an add-on may add to: an i button on
// tags, and access's choices and i button.  (The page type has an i of
// its own; title and description have none.)
var OwnFields = map[string]bool{"tags": true, "access": true}

type file struct {
	Contract    int         `yaml:"contract"`
	FrontMatter []string    `yaml:"frontmatter,omitempty"`
	Restricted  *Restricted `yaml:"restricted,omitempty"`
	Pages       []Page      `yaml:"pages,omitempty"`
	Fields      []Field     `yaml:"fields,omitempty"`
	Data        string      `yaml:"data,omitempty"`
}

var (
	nameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	keyRe  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	kinds  = map[string]bool{"text": true, "checks": true, "choice": true, "flag": true}
	// The built site's own directories, which restricted pages may not
	// take.
	siteDirs = map[string]bool{"assets": true, "tags": true, "static": true}
)

// ErrNoRestricted refuses a page with access on a site none of whose
// add-ons serves the restricted pages: built anyway, it would be public,
// or nowhere.
var ErrNoRestricted = errors.New("it has access, and none of the site's add-ons serves the restricted pages (restricted: in addons/<name>/addon.yaml, scribe-addons(5)); the members' add-on is written by populi init")

// Set is the add-ons of a site.  The zero Set, and a nil one, is a site
// with none.
type Set struct {
	List []Addon
}

// Load reads the add-ons of the content repository at contentDir.  A
// site with no addons/ has none.  A mistake in any of them is an error:
// a build or a publish on a site whose add-ons cannot be read would put
// pages where they do not belong.
func Load(contentDir string) (*Set, error) {
	dir := filepath.Join(contentDir, Dir)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return &Set{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("addons: %w", err)
	}
	s := &Set{}
	slugs := map[string]string{}
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		a, err := loadOne(filepath.Join(dir, e.Name()), e.Name())
		if err != nil {
			return nil, fmt.Errorf("addons/%s/addon.yaml: %w", e.Name(), err)
		}
		for _, p := range a.Pages {
			if other, ok := slugs[p.Slug]; ok {
				return nil, fmt.Errorf("addons: %s and %s both supply the page %q", other, a.Name, p.Slug)
			}
			slugs[p.Slug] = a.Name
		}
		s.List = append(s.List, a)
	}
	sort.Slice(s.List, func(i, j int) bool { return s.List[i].Name < s.List[j].Name })
	var restricted []string
	for _, a := range s.List {
		if a.Restricted != nil {
			restricted = append(restricted, a.Name)
		}
	}
	if len(restricted) > 1 {
		return nil, fmt.Errorf("addons: %s all serve the restricted pages (restricted:); a site has one", strings.Join(restricted, ", "))
	}
	return s, nil
}

func loadOne(dir, name string) (Addon, error) {
	if !nameRe.MatchString(name) || page.OwnKey(name) {
		return Addon{}, fmt.Errorf("%q cannot be an add-on's name: lower case letters, digits and dashes, and not a front matter key of scribe's", name)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "addon.yaml"))
	if errors.Is(err, os.ErrNotExist) {
		return Addon{}, errors.New("there is none: every directory of addons/ is an add-on")
	}
	if err != nil {
		return Addon{}, err
	}
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return Addon{}, err
	}
	switch {
	case f.Contract == 0:
		return Addon{}, fmt.Errorf("contract is required (this scribe reads version %d)", Contract)
	case f.Contract != Contract:
		return Addon{}, fmt.Errorf("contract %d: this scribe reads version %d of scribe-addons(5); a newer scribe is needed", f.Contract, Contract)
	}
	a := Addon{Name: name, FrontMatter: f.FrontMatter, Restricted: f.Restricted, Pages: f.Pages, Fields: f.Fields, Data: map[string]any{}}
	declared := map[string]bool{}
	for _, k := range f.FrontMatter {
		if !keyRe.MatchString(k) || declared[k] {
			return Addon{}, fmt.Errorf("frontmatter: %q: lower case letters, digits and underscores, each once", k)
		}
		declared[k] = true
	}
	if r := f.Restricted; r != nil && (!page.ValidSlug(r.Dir) || siteDirs[r.Dir]) {
		return Addon{}, fmt.Errorf("restricted.dir %q: a directory name (lower case letters, digits and dashes), not assets, tags or static", r.Dir)
	}
	roles := map[string]bool{}
	for _, p := range f.Pages {
		switch {
		case !keyRe.MatchString(p.Role) || roles[p.Role]:
			return Addon{}, fmt.Errorf("pages: role %q: lower case letters, digits and underscores, each once", p.Role)
		case !page.ValidSlug(p.Slug):
			return Addon{}, fmt.Errorf("pages: slug %q is not a slug", p.Slug)
		}
		roles[p.Role] = true
	}
	keys := map[string]bool{}
	for _, fl := range f.Fields {
		if err := checkField(a, declared, fl); err != nil {
			return Addon{}, fmt.Errorf("fields: %s: %w", fl.Key, err)
		}
		if keys[fl.Key] {
			return Addon{}, fmt.Errorf("fields: %s is given twice", fl.Key)
		}
		keys[fl.Key] = true
	}
	for i := range a.Fields {
		a.Fields[i].Addon = name
		if !OwnFields[a.Fields[i].Key] && a.Fields[i].Kind == "" {
			a.Fields[i].Kind = "text"
		}
	}
	if f.Data != "" {
		p := filepath.Clean(f.Data)
		if filepath.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../") {
			return Addon{}, fmt.Errorf("data %q: a file of the add-on's directory", f.Data)
		}
		b, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil {
			return Addon{}, fmt.Errorf("data: %w", err)
		}
		if err := yaml.Unmarshal(b, &a.Data); err != nil {
			return Addon{}, fmt.Errorf("data %s: %w", f.Data, err)
		}
		if a.Data == nil {
			a.Data = map[string]any{}
		}
	}
	return a, nil
}

// path reports whether u is a path on the editor's host.
func path(u string) bool {
	return strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//") && !strings.ContainsAny(u, " \t\r\n\\\"'<>")
}

func checkField(a Addon, declared map[string]bool, f Field) error {
	if f.Choices != "" && !path(f.Choices) || f.Info != "" && !path(f.Info) {
		return errors.New("choices and info are paths on the editor's host, starting with /")
	}
	if OwnFields[f.Key] {
		switch {
		case f.Label != "" || f.Kind != "":
			return errors.New("a field of scribe's has its own label and kind")
		case f.Key == "access" && a.Restricted == nil:
			return errors.New("only the add-on that serves the restricted pages (restricted:) gives access its choices")
		case f.Key == "access" && f.Choices == "":
			return errors.New("access needs choices")
		case f.Key != "access" && f.Choices != "":
			return errors.New("only access, of scribe's fields, takes choices")
		case f.Key != "access" && f.Info == "":
			return errors.New("an add-on adds info to a field of scribe's")
		}
		return nil
	}
	owner, key, ok := strings.Cut(f.Key, ".")
	switch {
	case !ok || owner != a.Name || !declared[key]:
		return fmt.Errorf("a field of scribe's (tags, access) or %s.<a key of frontmatter>", a.Name)
	case strings.TrimSpace(f.Label) == "":
		return errors.New("label is required")
	case f.Kind != "" && !kinds[f.Kind]:
		return fmt.Errorf("kind %q: this scribe knows text, checks, choice and flag (a newer scribe may know it)", f.Kind)
	case (f.Kind == "checks" || f.Kind == "choice") && f.Choices == "":
		return fmt.Errorf("a %s field needs choices", f.Kind)
	case f.Kind != "checks" && f.Kind != "choice" && f.Choices != "":
		return errors.New("only a checks or choice field takes choices")
	}
	return nil
}

// Restricted answers the add-on that serves the restricted pages, nil
// when none does.
func (s *Set) Restricted() *Addon {
	if s == nil {
		return nil
	}
	for i := range s.List {
		if s.List[i].Restricted != nil {
			return &s.List[i]
		}
	}
	return nil
}

// Get answers the add-on of a name.
func (s *Set) Get(name string) *Addon {
	if s == nil {
		return nil
	}
	for i := range s.List {
		if s.List[i].Name == name {
			return &s.List[i]
		}
	}
	return nil
}

// CheckBlocks checks a page's add-on blocks: each of an add-on the site
// has, with only the keys it declares.
func (s *Set) CheckBlocks(fm page.Frontmatter) error {
	names := make([]string, 0, len(fm.Addons))
	for n := range fm.Addons {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		a := s.Get(n)
		if a == nil {
			return fmt.Errorf("%s: the site has no add-on %s (addons/%s): a misspelt key, or an add-on to install", n, n, n)
		}
		keys := make([]string, 0, len(fm.Addons[n]))
		for k := range fm.Addons[n] {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			ok := false
			for _, d := range a.FrontMatter {
				ok = ok || d == k
			}
			if !ok {
				return fmt.Errorf("%s.%s: %s declares no such key (frontmatter: in addons/%s/addon.yaml)", n, k, n, n)
			}
		}
	}
	return nil
}
