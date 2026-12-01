// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Site is the content-repo site configuration (site.yaml).
type Site struct {
	Title     string `yaml:"title"`
	BaseURL   string `yaml:"base_url"`
	Author    string `yaml:"author,omitempty"`
	Language  string `yaml:"language,omitempty"`
	OutputDir string `yaml:"output_dir,omitempty"`
	// Theme is the directory in themes/ the site is built with
	// (scribe-themes(5)).
	Theme  string   `yaml:"theme,omitempty"`
	Nav    []string `yaml:"nav,omitempty"`
	Images Images   `yaml:"images,omitempty"`
	// Access is the site's membership levels, in the order the editor
	// offers them (scribe-content(5)).  None: every page is public.
	Access []Level `yaml:"access,omitempty"`
	// Membership is the switch for the site's members and the pages
	// they are sent to (scribe-membership(7)).  Needed when Access
	// declares levels.
	Membership *Membership `yaml:"membership,omitempty"`
	// OldSubscribe is the top-level subscribe key of scribe 0.24 and
	// 0.25, read only to say where it moved (membership: subscribe).
	OldSubscribe string `yaml:"subscribe,omitempty" json:"-"`
	// Video names the video providers whose addresses, written as an
	// image, become a player (scribe-content(5)).  Absent: every one of
	// VideoProviders.  Empty: none, and such an address is a link.
	Video *[]string `yaml:"video,omitempty"`
	// Warnings are what Load found wrong but not fatal: the keys of
	// site.yaml that scribe does not know, which are ignored.  The
	// builder logs them on every build.
	Warnings []string `yaml:"-" json:"-"`
}

// Images is how the pages' images are written into the site.
type Images struct {
	// Sizes is the sizes attribute of an image that has several sizes:
	// how wide the theme shows it, so the browser can pick the file.
	// Like "(max-width: 760px) 100vw, 760px".  Empty is 100vw.
	Sizes string `yaml:"sizes,omitempty"`
}

// OutputPath resolves the configured output directory. A relative
// output_dir is interpreted relative to the content repo, so the generated
// site can live outside the repo (the usual choice).
func (s Site) OutputPath(contentDir string) string {
	if s.OutputDir == "" {
		return ""
	}
	if filepath.IsAbs(s.OutputDir) {
		return s.OutputDir
	}
	return filepath.Join(contentDir, s.OutputDir)
}

// Load reads and validates <contentDir>/site.yaml.
func Load(contentDir string) (Site, error) {
	var s Site
	b, err := os.ReadFile(filepath.Join(contentDir, "site.yaml"))
	if err != nil {
		return s, fmt.Errorf("config: %w", err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return s, fmt.Errorf("config: site.yaml: %w", err)
	}
	if err := doc.Decode(&s); err != nil {
		return s, fmt.Errorf("config: site.yaml: %w", err)
	}
	// Unknown keys are reported, not refused: a site that carries one
	// keeps building, and the log says what was ignored.
	for _, k := range unknownKeys(&doc, reflect.TypeOf(s)) {
		s.Warnings = append(s.Warnings, fmt.Sprintf("site.yaml: unknown key %q is ignored", k))
	}
	if s.Title == "" {
		return s, errors.New("config: site.yaml: title is required")
	}
	if s.BaseURL == "" {
		return s, errors.New("config: site.yaml: base_url is required")
	}
	s.BaseURL = strings.TrimRight(s.BaseURL, "/")
	if s.Language == "" {
		s.Language = "en"
	}
	if err := s.checkAccess(); err != nil {
		return s, fmt.Errorf("config: site.yaml: %w", err)
	}
	if err := s.checkMembership(); err != nil {
		return s, fmt.Errorf("config: site.yaml: %w", err)
	}
	s.checkVideo()
	return s, nil
}

// VideoProviders are the video providers scribe knows, in the order a
// site that does not name them allows them.
var VideoProviders = []string{"youtube", "vimeo"}

// Videos is the providers the site allows: those of video, or every one
// of VideoProviders when video is not given.
func (s Site) Videos() []string {
	if s.Video == nil {
		return slices.Clone(VideoProviders)
	}
	return slices.Clone(*s.Video)
}

// checkVideo keeps the providers scribe knows, lowercased, and warns of
// the rest, like an unknown key: the site still builds.
func (s *Site) checkVideo() {
	if s.Video == nil {
		return
	}
	known := []string{}
	for _, p := range *s.Video {
		n := strings.ToLower(strings.TrimSpace(p))
		switch {
		case slices.Contains(VideoProviders, n):
			if !slices.Contains(known, n) {
				known = append(known, n)
			}
		default:
			s.Warnings = append(s.Warnings, fmt.Sprintf("site.yaml: video: unknown provider %q is ignored (scribe knows %s)", p, strings.Join(VideoProviders, ", ")))
		}
	}
	*s.Video = known
}

// RenameMemberSlug rewrites the lines of site.yaml's membership section
// that name the page being renamed (signin, signout, manage, subscribe,
// license), so that the build still finds it.  The rest of the file,
// comments included, is left as it is.  It reports whether the file
// changed.
func RenameMemberSlug(contentDir, oldSlug, newSlug string) (bool, error) {
	path := filepath.Join(contentDir, "site.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	lines := strings.Split(string(b), "\n")
	changed := false
	in := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		// A top-level key starts or ends the section.
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			key, _, _ := strings.Cut(trimmed, ":")
			in = key == "membership"
			continue
		}
		if !in {
			continue
		}
		key, value, ok := strings.Cut(trimmed, ":")
		if !ok || !memberSlugKeys[key] {
			continue
		}
		value = strings.TrimSpace(value)
		comment := ""
		if j := strings.Index(value, "#"); j >= 0 {
			comment = " " + value[j:]
			value = strings.TrimSpace(value[:j])
		}
		if strings.Trim(value, `"'`) != oldSlug {
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		lines[i] = indent + key + ": " + newSlug + comment
		changed = true
	}
	if !changed {
		return false, nil
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// memberSlugKeys are the keys of the membership section that name a
// page.
var memberSlugKeys = map[string]bool{"signin": true, "signout": true, "manage": true, "subscribe": true, "license": true}

// RenameNavSlug rewrites a nav entry of site.yaml in place, so that a
// renamed page stays in the navigation.  The rest of the file, comments
// included, is left as it is.  It reports whether the file changed.
func RenameNavSlug(contentDir, oldSlug, newSlug string) (bool, error) {
	return editNav(contentDir, oldSlug, func(indent, comment string) (string, bool) {
		return indent + "- " + newSlug + comment, true
	})
}

// RemoveNavSlug drops a nav entry of site.yaml, so that a deleted page
// leaves the navigation: an entry that names no page stops the build.
// It reports whether the file changed.
func RemoveNavSlug(contentDir, slug string) (bool, error) {
	return editNav(contentDir, slug, func(string, string) (string, bool) {
		return "", false
	})
}

// editNav finds the nav entries of site.yaml that name slug and passes
// each to edit, which answers the replacement line and whether to keep
// a line at all.  The file is edited as text so its comments survive.
func editNav(contentDir, slug string, edit func(indent, comment string) (string, bool)) (bool, error) {
	path := filepath.Join(contentDir, "site.yaml")
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	lines := strings.Split(string(b), "\n")
	out := make([]string, 0, len(lines))
	changed := false
	inNav := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			out = append(out, line)
			continue
		}
		// A top-level key ends the nav block.
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "-") && strings.Contains(line, ":") {
			inNav = trimmed == "nav:"
			out = append(out, line)
			continue
		}
		// A list item: "  - slug" (optionally with a trailing comment).
		if !inNav || !strings.HasPrefix(trimmed, "- ") {
			out = append(out, line)
			continue
		}
		item := strings.TrimSpace(strings.TrimPrefix(trimmed, "- "))
		comment := ""
		if i := strings.Index(item, "#"); i >= 0 {
			comment = " " + item[i:]
			item = strings.TrimSpace(item[:i])
		}
		if item != slug {
			out = append(out, line)
			continue
		}
		indent := line[:len(line)-len(strings.TrimLeft(line, " "))]
		if repl, keep := edit(indent, comment); keep {
			out = append(out, repl)
		}
		changed = true
	}
	if !changed {
		return false, nil
	}
	if err := os.WriteFile(path, []byte(strings.Join(out, "\n")), 0o644); err != nil {
		return false, err
	}
	return true, nil
}
