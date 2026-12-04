// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package addons

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/page"
)

const populi = `contract: 1
frontmatter: [plan]
restricted:
  dir: members
pages:
  - {role: signin, slug: signin}
  - {role: account, slug: account}
fields:
  - {key: access, choices: /membership/api/levels, info: /membership/api/describe}
  - {key: tags, info: /membership/api/describe}
  - {key: populi.plan, label: Plan}
data: data.yaml
`

// site writes add-ons into a content directory: name -> addon.yaml.
func site(t *testing.T, addons map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range addons {
		d := filepath.Join(dir, Dir, name)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if body != "" {
			os.WriteFile(filepath.Join(d, "addon.yaml"), []byte(body), 0o644)
		}
	}
	return dir
}

func TestLoad(t *testing.T) {
	dir := site(t, map[string]string{"populi": populi})
	os.WriteFile(filepath.Join(dir, Dir, "populi", "data.yaml"), []byte("labels: {basic: Basic}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, Dir, "README"), []byte("not an add-on"), 0o644)
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := s.Restricted()
	if a == nil || a.Name != "populi" || a.Restricted.Dir != "members" || len(a.Pages) != 2 || len(a.Fields) != 3 {
		t.Fatalf("%+v", a)
	}
	if a.Fields[2].Kind != "text" || a.Fields[0].Addon != "populi" {
		t.Errorf("a field's kind is text when not given: %q", a.Fields[2].Kind)
	}
	if l, _ := a.Data["labels"].(map[string]any); l["basic"] != "Basic" {
		t.Errorf("data %v", a.Data)
	}
	// A choice field, with its choices.
	c, err := Load(site(t, map[string]string{"scholia": "contract: 1\nfrontmatter: [comments]\nfields: [{key: scholia.comments, label: Comments, kind: choice, choices: /c, info: /i}]\n"}))
	if err != nil {
		t.Fatal(err)
	}
	if f := c.Get("scholia").Fields[0]; f.Kind != "choice" || f.Choices != "/c" {
		t.Errorf("choice field %+v", f)
	}
	// No addons/: none, and nothing restricted.
	if s, err := Load(t.TempDir()); err != nil || len(s.List) != 0 || s.Restricted() != nil {
		t.Errorf("none: %v %v", s, err)
	}
	var none *Set
	if none.Restricted() != nil || none.Get("x") != nil {
		t.Error("a nil set has add-ons")
	}
}

func TestLoadRefuses(t *testing.T) {
	for name, c := range map[string]struct {
		addons map[string]string
		want   string
	}{
		"no addon.yaml":       {map[string]string{"populi": ""}, "there is none"},
		"no contract":         {map[string]string{"populi": "frontmatter: []\n"}, "contract is required"},
		"a newer contract":    {map[string]string{"populi": "contract: 2\n"}, "a newer scribe is needed"},
		"an unknown key":      {map[string]string{"populi": "contract: 1\ncolour: red\n"}, "field colour not found"},
		"a bad name":          {map[string]string{"Pop": "contract: 1\n"}, "cannot be an add-on's name"},
		"scribe's key":        {map[string]string{"tags": "contract: 1\n"}, "cannot be an add-on's name"},
		"two restricted":      {map[string]string{"a": "contract: 1\nrestricted: {dir: m}\n", "b": "contract: 1\nrestricted: {dir: n}\n"}, "all serve the restricted pages"},
		"restricted assets":   {map[string]string{"a": "contract: 1\nrestricted: {dir: assets}\n"}, "restricted.dir"},
		"a page twice":        {map[string]string{"a": "contract: 1\npages: [{role: x, slug: s}]\n", "b": "contract: 1\npages: [{role: y, slug: s}]\n"}, "both supply the page"},
		"a bad slug":          {map[string]string{"a": "contract: 1\npages: [{role: x, slug: Bad}]\n"}, "not a slug"},
		"access unrestricted": {map[string]string{"a": "contract: 1\nfields: [{key: access, choices: /c}]\n"}, "only the add-on that serves"},
		"undeclared key":      {map[string]string{"a": "contract: 1\nfields: [{key: a.price, label: P}]\n"}, "a key of frontmatter"},
		"another's key":       {map[string]string{"a": "contract: 1\nfrontmatter: [price]\nfields: [{key: b.price, label: P}]\n"}, "a key of frontmatter"},
		"no label":            {map[string]string{"a": "contract: 1\nfrontmatter: [price]\nfields: [{key: a.price}]\n"}, "label is required"},
		"choice no choices":   {map[string]string{"a": "contract: 1\nfrontmatter: [t]\nfields: [{key: a.t, label: T, kind: choice}]\n"}, "a choice field needs choices"},
		"an unknown kind":     {map[string]string{"a": "contract: 1\nfrontmatter: [t]\nfields: [{key: a.t, label: T, kind: slider}]\n"}, "a newer scribe may know it"},
		"flag with choices":   {map[string]string{"a": "contract: 1\nfrontmatter: [t]\nfields: [{key: a.t, label: T, kind: flag, choices: /c}]\n"}, "only a checks or choice field"},
		"checks no choices":   {map[string]string{"a": "contract: 1\nfrontmatter: [t]\nfields: [{key: a.t, label: T, kind: checks}]\n"}, "needs choices"},
		"a url elsewhere":     {map[string]string{"a": "contract: 1\nfields: [{key: tags, info: 'https://x/'}]\n"}, "paths on the editor's host"},
		"info required":       {map[string]string{"a": "contract: 1\nfields: [{key: tags}]\n"}, "adds info"},
		"title":               {map[string]string{"a": "contract: 1\nfields: [{key: title, info: /i}]\n"}, "a field of scribe's (tags, access)"},
		"data outside":        {map[string]string{"a": "contract: 1\ndata: ../site.yaml\n"}, "a file of the add-on's directory"},
		"no data file":        {map[string]string{"a": "contract: 1\ndata: data.yaml\n"}, "data:"},
	} {
		_, err := Load(site(t, c.addons))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

func TestCheckBlocks(t *testing.T) {
	s, err := Load(site(t, map[string]string{"populi": strings.Replace(populi, "data: data.yaml\n", "", 1)}))
	if err != nil {
		t.Fatal(err)
	}
	ok := page.Frontmatter{Addons: map[string]map[string]any{"populi": {"plan": "gold"}}}
	if err := s.CheckBlocks(ok); err != nil {
		t.Error(err)
	}
	if err := s.CheckBlocks(page.Frontmatter{}); err != nil {
		t.Error(err)
	}
	for want, fm := range map[string]page.Frontmatter{
		"the site has no add-on comments": {Addons: map[string]map[string]any{"comments": {}}},
		"populi declares no such key":     {Addons: map[string]map[string]any{"populi": {"price": 1}}},
	} {
		if err := s.CheckBlocks(fm); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v, want %q", err, want)
		}
	}
}
