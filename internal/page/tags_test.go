// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package page

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNormalizeTags(t *testing.T) {
	cases := []struct {
		in   []string
		want []string
	}{
		{nil, nil},
		{[]string{}, nil},
		{[]string{"web"}, []string{"web"}},
		{[]string{"Web Dev"}, []string{"web-dev"}},
		{[]string{"  Web   Dev  "}, []string{"web-dev"}},
		{[]string{"WEB-DEV"}, []string{"web-dev"}},
		{[]string{"web", "web"}, []string{"web"}},
		{[]string{"web", "Web Dev"}, []string{"web", "web-dev"}},
		{[]string{"!!!"}, nil},
		{[]string{"c++"}, []string{"c"}},
		{[]string{"2024"}, []string{"2024"}},
		{[]string{"a-b-c"}, []string{"a-b-c"}},
	}
	for _, c := range cases {
		got := NormalizeTags(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("NormalizeTags(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestNormalizeTagsAlwaysValidSlug(t *testing.T) {
	in := []string{"Web Dev!", "UPPER", "with  spaces", "---", "42"}
	for _, tag := range NormalizeTags(in) {
		if !ValidSlug(tag) {
			t.Errorf("normalized tag %q is not a valid slug", tag)
		}
	}
}

func TestNormalizeTagsCapsLength(t *testing.T) {
	long := strings.Repeat("a", 200)
	got := NormalizeTags([]string{long})
	if len(got) != 1 {
		t.Fatalf("expected one tag, got %q", got)
	}
	if len(got[0]) > 64 {
		t.Errorf("tag length %d exceeds the 64 cap", len(got[0]))
	}
	if !ValidSlug(got[0]) {
		t.Errorf("long tag %q is not a valid slug", got[0])
	}
}

func TestParseNormalizesTags(t *testing.T) {
	raw := "---\ntitle: T\npublished: true\ndate: 2026-10-19T14:00:00Z\n" +
		"updated: 2026-10-19T14:00:00Z\ntags:\n  - Web Dev\n  - Go\n---\n\nBody.\n"
	p, err := Parse("t", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Frontmatter.Tags, []string{"web-dev", "go"}) {
		t.Errorf("tags = %q", p.Frontmatter.Tags)
	}
}

func TestParseRejectsUnknownFrontmatterKey(t *testing.T) {
	raw := "---\ntitle: T\npublished: true\ndate: 2026-10-19T14:00:00Z\n" +
		"updated: 2026-10-19T14:00:00Z\ntagss: [a]\n---\n\nBody.\n"
	if _, err := Parse("t", []byte(raw)); err == nil {
		t.Error("expected an error for the unknown key")
	}
}

func TestRenderWritesTags(t *testing.T) {
	fm := Frontmatter{
		Title:     "T",
		Published: true,
		Date:      mustTime(t, "2026-10-19T14:00:00Z"),
		Updated:   mustTime(t, "2026-10-19T14:00:00Z"),
		Tags:      []string{"Web Dev", "go"},
	}
	out, err := Render(fm, "Body.\n")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.Contains(s, "tags:") {
		t.Fatalf("no tags in output:\n%s", s)
	}
	if !strings.Contains(s, "web-dev") {
		t.Errorf("tags not normalized in output:\n%s", s)
	}
	// Round-trip: the parsed tags equal the normalized ones.
	p, err := Parse("t", out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Frontmatter.Tags, []string{"web-dev", "go"}) {
		t.Errorf("round-trip tags = %q", p.Frontmatter.Tags)
	}
}

func TestRenderOmitsEmptyTags(t *testing.T) {
	fm := Frontmatter{
		Title:     "T",
		Published: true,
		Date:      mustTime(t, "2026-10-19T14:00:00Z"),
		Updated:   mustTime(t, "2026-10-19T14:00:00Z"),
	}
	out, err := Render(fm, "Body.\n")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "tags:") {
		t.Errorf("empty tags should be omitted:\n%s", out)
	}
}
