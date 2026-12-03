// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Package apps reads the apps bar's drop-ins (scribe-serve(8), APPS):
// one file per app, in a directory scribe.yaml names, which an app's
// package or its administrator puts there.  Each says the app's name,
// its address on the editor's host, its icon and who sees it.
package apps

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// App is one app of the bar.
type App struct {
	// ID is the file's name without .yaml: it orders the bar
	// (01-editor, 02-members) and names the icon's address.
	ID string
	// Name is the label: the icon's tooltip, and its name to a screen
	// reader.
	Name string
	// URL is the app's address, a path on the editor's host.
	URL string
	// Icon is the icon's file; "" for none (the bar shows the name's
	// first letter).
	Icon string
	// Roles are the editor's roles that see it; none: every role.
	Roles []string
	// Claim is a claim the session must hold, name and value, as the
	// editors' signet gives claims (a string, or a list with it); none:
	// no claim is needed.
	Claim map[string]string
}

type file struct {
	Name  string            `yaml:"name"`
	URL   string            `yaml:"url"`
	Icon  string            `yaml:"icon,omitempty"`
	Roles []string          `yaml:"roles,omitempty"`
	Claim map[string]string `yaml:"claim,omitempty"`
}

var (
	idRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	roles  = map[string]bool{"publisher": true, "editor": true, "contributor": true}
	icons  = map[string]bool{".svg": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true}
	maxApp = 64 << 10
)

// Load reads every *.yaml of dir, in the order of their names, and
// answers the apps, and what was wrong with the files left out.  A
// directory that is not there has no apps.
func Load(dir string) ([]App, []string) {
	if dir == "" {
		return nil, nil
	}
	names, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, nil
	}
	sort.Strings(names)
	var out []App
	var problems []string
	for _, p := range names {
		a, err := loadOne(p)
		if err != nil {
			problems = append(problems, fmt.Sprintf("apps: %s: %v: left out", p, err))
			continue
		}
		out = append(out, a)
	}
	return out, problems
}

func loadOne(p string) (App, error) {
	id := strings.TrimSuffix(filepath.Base(p), ".yaml")
	if !idRe.MatchString(id) {
		return App{}, fmt.Errorf("the file's name is letters, digits, dots, dashes and underscores")
	}
	st, err := os.Stat(p)
	if err != nil {
		return App{}, err
	}
	if !st.Mode().IsRegular() || st.Size() > int64(maxApp) {
		return App{}, fmt.Errorf("not a file of at most %d bytes", maxApp)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return App{}, err
	}
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil {
		return App{}, err
	}
	switch {
	case strings.TrimSpace(f.Name) == "":
		return App{}, fmt.Errorf("name is required")
	case !strings.HasPrefix(f.URL, "/") || strings.HasPrefix(f.URL, "//") || strings.ContainsAny(f.URL, " \t\r\n\\"):
		return App{}, fmt.Errorf("url %q: a path on this host, starting with /", f.URL)
	}
	for _, r := range f.Roles {
		if !roles[r] {
			return App{}, fmt.Errorf("roles: %q is not publisher, editor or contributor", r)
		}
	}
	for k, v := range f.Claim {
		if k == "" || v == "" {
			return App{}, fmt.Errorf("claim: a name and a value")
		}
	}
	if f.Icon != "" {
		if !filepath.IsAbs(f.Icon) {
			return App{}, fmt.Errorf("icon %q: the file's full path", f.Icon)
		}
		if !icons[strings.ToLower(filepath.Ext(f.Icon))] {
			return App{}, fmt.Errorf("icon %q: an SVG, PNG, JPEG, GIF or WebP file", f.Icon)
		}
		if st, err := os.Stat(f.Icon); err != nil || !st.Mode().IsRegular() {
			return App{}, fmt.Errorf("icon %q: no such file", f.Icon)
		}
	}
	return App{ID: id, Name: strings.TrimSpace(f.Name), URL: f.URL, Icon: f.Icon, Roles: f.Roles, Claim: f.Claim}, nil
}

// Visible reports whether a session of that role and claims sees the
// app.  Who may use the app is the app's to decide: this only keeps an
// icon from those it is not for.
func (a App) Visible(role string, claims map[string]any) bool {
	if len(a.Roles) > 0 {
		ok := false
		for _, r := range a.Roles {
			ok = ok || r == role
		}
		if !ok {
			return false
		}
	}
	for k, want := range a.Claim {
		if !holds(claims[k], want) {
			return false
		}
	}
	return true
}

// holds reports whether a claim's value is want, or a list with it.
func holds(v any, want string) bool {
	switch v := v.(type) {
	case string:
		return v == want
	case []any:
		for _, x := range v {
			if s, ok := x.(string); ok && s == want {
				return true
			}
		}
	case []string:
		for _, s := range v {
			if s == want {
				return true
			}
		}
	}
	return false
}

// Dir is a drop-in directory, read again when it changes: a file added,
// removed or edited.
type Dir struct {
	path string
	// Log is told what is wrong with a file, each time it is read.
	Log func(string)

	mu   sync.Mutex
	sig  string
	apps []App
}

// NewDir answers the directory at path.
func NewDir(path string, log func(string)) *Dir {
	return &Dir{path: path, Log: log}
}

// Apps answers the apps, reading the directory again when it changed.
func (d *Dir) Apps() []App {
	sig := signature(d.path)
	d.mu.Lock()
	defer d.mu.Unlock()
	if sig != d.sig {
		apps, problems := Load(d.path)
		for _, p := range problems {
			if d.Log != nil {
				d.Log(p)
			}
		}
		d.apps, d.sig = apps, sig
	}
	return d.apps
}

// signature is what changes when a file of the directory does.
func signature(dir string) string {
	names, _ := filepath.Glob(filepath.Join(dir, "*.yaml"))
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		if st, err := os.Stat(n); err == nil {
			fmt.Fprintf(&b, "%s %d %d\n", n, st.Size(), st.ModTime().UnixNano())
		}
	}
	return b.String()
}

// Find answers the app of an id.
func (d *Dir) Find(id string) (App, bool) {
	for _, a := range d.Apps() {
		if a.ID == id {
			return a, true
		}
	}
	return App{}, false
}
