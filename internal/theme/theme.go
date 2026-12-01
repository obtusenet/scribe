// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Package theme loads and checks a site's theme.
//
// A theme is a directory, themes/<name>/ in the content repository,
// named by theme: in site.yaml.  It holds theme.yaml, which declares the
// page types, templates/ and static/.  Scribe does nothing to a theme but
// read it: the theme decides everything about how a page looks.
package theme

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"gopkg.in/yaml.v3"
)

// Required are the templates every theme has, besides one per page type.
var Required = []string{"index.html", "feed.xml.tmpl", "sitemap.xml.tmpl"}

// Reserved are template names that are never page types: the theme's
// own, which the builder uses by name.  membership.html, when there is
// one, writes the membership pages (scribe-themes(5)).
var Reserved = map[string]bool{"index": true, "tags": true, "membership": true}

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Type is a page type: a template an author can pick for a page.
type Type struct {
	Name        string `yaml:"name" json:"name"`
	Label       string `yaml:"label" json:"label"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
}

// Theme is a loaded theme.
type Theme struct {
	// Dir is the name of its directory, which is what theme: says.
	Dir         string `yaml:"-" json:"dir"`
	Name        string `yaml:"name" json:"name"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Types       []Type `yaml:"types" json:"types"`
	// Path is where it is on disk.
	Path string `yaml:"-" json:"-"`
}

// Templates is the theme's templates directory.
func (t *Theme) Templates() string { return filepath.Join(t.Path, "templates") }

// Static is the theme's static directory.
func (t *Theme) Static() string { return filepath.Join(t.Path, "static") }

// HasType says whether the theme declares a page type.
func (t *Theme) HasType(name string) bool {
	for _, ty := range t.Types {
		if ty.Name == name {
			return true
		}
	}
	return false
}

// Load reads and checks the theme name in contentDir.  Every error names
// the file that is wrong, or the setting.
func Load(contentDir, name string) (*Theme, error) {
	// The layout before themes kept the templates at the root.  They are
	// no longer read; a site that still has them is half moved.
	if st, err := os.Stat(filepath.Join(contentDir, "templates")); err == nil && st.IsDir() {
		dest := "themes/<name>/templates"
		if name != "" {
			dest = "themes/" + name + "/templates"
		}
		return nil, fmt.Errorf("theme: templates/ at the root of the content directory is no longer read; move it to %s (see scribe-themes(5))", dest)
	}
	if name == "" {
		return nil, errors.New("theme: site.yaml has no theme; set theme: to a directory in themes/ (see scribe-themes(5))")
	}
	if !nameRe.MatchString(name) {
		return nil, fmt.Errorf("theme: site.yaml: theme %q is not a theme name (lowercase letters, digits and dashes)", name)
	}
	dir := filepath.Join(contentDir, "themes", name)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, fmt.Errorf("theme: site.yaml names the theme %q, but there is no directory themes/%s", name, name)
	}
	rel := "themes/" + name + "/"
	raw, err := os.ReadFile(filepath.Join(dir, "theme.yaml"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("theme: %stheme.yaml is missing", rel)
		}
		return nil, fmt.Errorf("theme: %w", err)
	}
	t := &Theme{Dir: name, Path: dir}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(t); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("theme: %stheme.yaml: %w", rel, err)
	}
	if t.Name == "" {
		return nil, fmt.Errorf("theme: %stheme.yaml: name is required", rel)
	}
	seen := map[string]bool{}
	for i, ty := range t.Types {
		switch {
		case !nameRe.MatchString(ty.Name):
			return nil, fmt.Errorf("theme: %stheme.yaml: type %d: %q is not a type name (lowercase letters, digits and dashes)", rel, i+1, ty.Name)
		case Reserved[ty.Name]:
			return nil, fmt.Errorf("theme: %stheme.yaml: %q is not a page type; that template is the theme's own", rel, ty.Name)
		case seen[ty.Name]:
			return nil, fmt.Errorf("theme: %stheme.yaml: the type %q is declared twice", rel, ty.Name)
		case ty.Label == "":
			return nil, fmt.Errorf("theme: %stheme.yaml: the type %q has no label", rel, ty.Name)
		}
		seen[ty.Name] = true
	}
	if !seen["page"] {
		return nil, fmt.Errorf("theme: %stheme.yaml: the types must include page", rel)
	}
	need := append([]string{}, Required...)
	for _, ty := range t.Types {
		need = append(need, ty.Name+".html")
	}
	for _, f := range need {
		if _, err := os.Stat(filepath.Join(dir, "templates", f)); err != nil {
			return nil, fmt.Errorf("theme: %stemplates/%s is missing", rel, f)
		}
	}
	return t, nil
}
