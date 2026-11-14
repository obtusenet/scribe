// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package page

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

const fullFile = "---\n" +
	"title: Guide\n" +
	"published: true\n" +
	"date: 2026-10-19T14:00:00Z\n" +
	"updated: 2026-10-19T15:30:00Z\n" +
	"description: A guide\n" +
	"---\n" +
	"\n" +
	"Intro.\n" +
	"\n" +
	"```\n" +
	"---\n" +
	"fenced delimiter line\n" +
	"```\n" +
	"\n" +
	"Bye.\n"

func TestParse(t *testing.T) {
	p, err := Parse("guide", []byte(fullFile))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if p.Slug != "guide" {
		t.Errorf("Slug = %q, want %q", p.Slug, "guide")
	}
	fm := p.Frontmatter
	if fm.Title != "Guide" || !fm.Published {
		t.Errorf("frontmatter = %+v", fm)
	}
	want, _ := time.Parse(time.RFC3339, "2026-10-19T14:00:00Z")
	if !fm.Date.Equal(want) {
		t.Errorf("Date = %v, want %v", fm.Date, want)
	}
	if fm.Description != "A guide" {
		t.Errorf("Description = %q", fm.Description)
	}
	// Body must survive verbatim, including the --- inside the fence.
	if !strings.Contains(p.Body, "```\n---\nfenced delimiter line\n```") {
		t.Errorf("body lost fence content: %q", p.Body)
	}
	if !strings.HasPrefix(p.Body, "Intro.") {
		t.Errorf("body should start after exactly one leading blank line: %q", p.Body)
	}
	if !strings.HasSuffix(p.Body, "Bye.\n") || strings.HasSuffix(p.Body, "\n\n") {
		t.Errorf("body trailing newline not single: %q", p.Body)
	}
	if len(p.Etag) != 12 {
		t.Errorf("Etag = %q, want 12 hex chars", p.Etag)
	}
}

func TestParseErrors(t *testing.T) {
	cases := map[string]string{
		"empty":         "",
		"no opener":     "Just a body.\n",
		"no closer":     "---\ntitle: x\n",
		"bad yaml":      "---\n\tbad indent: [\n---\nbody\n",
		"unknown field": "---\ntitle: x\nextra: y\npublished: false\n---\nbody\n",
	}
	for name, raw := range cases {
		if _, err := Parse("t", []byte(raw)); err == nil {
			t.Errorf("%s: expected error, got nil", name)
		}
	}
}

func TestRenderFormat(t *testing.T) {
	d := time.Date(2026, 10, 19, 14, 0, 0, 0, time.UTC)
	fm := Frontmatter{Title: "T", Published: false, Date: d, Updated: d}
	out, err := Render(fm, "Body line\nmore\n\n\n")
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	s := string(out)
	if !strings.HasPrefix(s, "---\ntitle: T\npublished: false\n") {
		t.Errorf("unexpected header: %q", s[:min(40, len(s))])
	}
	if !strings.Contains(s, "\n---\n\nBody line\nmore\n") {
		t.Errorf("body not verbatim after closer: %q", s)
	}
	if strings.HasSuffix(s, "\n\n") {
		t.Errorf("must end with exactly one newline")
	}
}

func TestRenderEmptyBody(t *testing.T) {
	d := time.Date(2026, 10, 19, 14, 0, 0, 0, time.UTC)
	out, err := Render(Frontmatter{Title: "T", Date: d, Updated: d}, "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if !strings.HasSuffix(s, "\n---\n\n") {
		t.Errorf("empty body render = %q", s)
	}
	p, err := Parse("t", out)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if p.Body != "" {
		t.Errorf("Body = %q, want empty", p.Body)
	}
}

func TestRoundTrip(t *testing.T) {
	p1, err := Parse("guide", []byte(fullFile))
	if err != nil {
		t.Fatal(err)
	}
	out, err := Render(p1.Frontmatter, p1.Body)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Parse("guide", out)
	if err != nil {
		t.Fatalf("re-parse: %v", err)
	}
	if !reflect.DeepEqual(p2.Frontmatter, p1.Frontmatter) {
		t.Errorf("frontmatter changed: %+v vs %+v", p2.Frontmatter, p1.Frontmatter)
	}
	if p2.Body != p1.Body {
		t.Errorf("body changed")
	}
	if p2.Etag != p1.Etag {
		t.Errorf("etag changed after round-trip")
	}
}

func TestParseCRLF(t *testing.T) {
	crlf := strings.ReplaceAll(fullFile, "\n", "\r\n")
	p, err := Parse("guide", []byte(crlf))
	if err != nil {
		t.Fatalf("CRLF input should be normalized: %v", err)
	}
	if strings.Contains(p.Body, "\r") {
		t.Errorf("body contains \\r: %q", p.Body)
	}
}

func TestValidSlug(t *testing.T) {
	cases := map[string]bool{
		"my-page":               true,
		"a":                     true,
		"3-abc":                 true,
		"a--b":                  true,
		"":                      false,
		"-a":                    false,
		"A":                     false,
		"a_b":                   false,
		"a b":                   false,
		"a/b":                   false,
		"ä":                     false,
		strings.Repeat("a", 64): true,
		strings.Repeat("a", 65): false,
	}
	for slug, want := range cases {
		if got := ValidSlug(slug); got != want {
			t.Errorf("ValidSlug(%q) = %v, want %v", slug, got, want)
		}
	}
}

func TestEtagStable(t *testing.T) {
	a := Etag([]byte("one"))
	b := Etag([]byte("one"))
	c := Etag([]byte("two"))
	if a != b || a == c {
		t.Errorf("etag unstable")
	}
	if strings.Trim(a, "0123456789abcdef") != "" || len(a) != 12 {
		t.Errorf("etag not 12 hex: %q", a)
	}
}
