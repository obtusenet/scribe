// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package page

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitFlags(t *testing.T) {
	tags, flags := SplitFlags([]string{"Web Dev", "#Featured", " #members only", "go", "#featured"}, []string{"Pinned"})
	if !reflect.DeepEqual(tags, []string{"web-dev", "go"}) {
		t.Errorf("tags = %q", tags)
	}
	if !reflect.DeepEqual(flags, []string{"pinned", "featured", "members-only"}) {
		t.Errorf("flags = %q", flags)
	}
	if tags, flags := SplitFlags(nil, nil); tags != nil || flags != nil {
		t.Errorf("nothing gave %q %q", tags, flags)
	}
	if got := NormalizeFlag(" #Members Only "); got != "members-only" {
		t.Errorf("NormalizeFlag = %q", got)
	}
}

const fmHead = "---\ntitle: T\npublished: true\ndate: 2026-10-19T14:00:00Z\nupdated: 2026-10-19T14:00:00Z\n"

func TestParseTakesFlagsFromTagsAndFlags(t *testing.T) {
	p, err := Parse("t", []byte(fmHead+"tags:\n  - News\n  - \"#Featured\"\nflags: [pinned]\n---\n\nBody.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Frontmatter.Tags, []string{"news"}) || !reflect.DeepEqual(p.Frontmatter.Flags, []string{"pinned", "featured"}) {
		t.Errorf("tags %q flags %q", p.Frontmatter.Tags, p.Frontmatter.Flags)
	}
}

// "- #featured" is a YAML comment: the entry is empty, and the page says
// why instead of losing the flag.
func TestParseRefusesAFlagLostToAComment(t *testing.T) {
	for _, fm := range []string{"tags:\n  - news\n  - #featured\n", "flags:\n  - #featured\n"} {
		_, err := Parse("t", []byte(fmHead+fm+"---\n\nBody.\n"))
		if err == nil || !strings.Contains(err.Error(), "YAML comment") {
			t.Errorf("%q: err = %v", fm, err)
		}
	}
}

func TestRenderWritesFlags(t *testing.T) {
	fm := Frontmatter{Title: "T", Tags: []string{"news", "#Featured"}, Flags: []string{"Pinned"}}
	out, err := Render(fm, "Body.\n")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "tags:\n    - news\nflags:\n    - pinned\n    - featured\n") {
		t.Errorf("rendered:\n%s", s)
	}
	p, err := Parse("t", out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Frontmatter.Flags, []string{"pinned", "featured"}) {
		t.Errorf("round trip flags = %q", p.Frontmatter.Flags)
	}
	// No flags, no key.
	out, _ = Render(Frontmatter{Title: "T", Tags: []string{"news"}}, "")
	if strings.Contains(string(out), "flags") {
		t.Errorf("empty flags written:\n%s", out)
	}
}
