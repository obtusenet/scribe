// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package page

import (
	"strings"
	"testing"
)

func TestNewID(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 1000; i++ {
		id := NewID()
		if !ValidID(id) {
			t.Fatalf("NewID() = %q, not a lowercase version 4 UUID", id)
		}
		if id[14] != '4' || !strings.ContainsRune("89ab", rune(id[19])) {
			t.Fatalf("NewID() = %q: version or variant bits wrong", id)
		}
		if seen[id] {
			t.Fatalf("NewID() repeated %q", id)
		}
		seen[id] = true
	}
}

func TestParseID(t *testing.T) {
	const good = "0b8f5f8e-3c1a-4d2e-9f00-1a2b3c4d5e6f"
	file := func(id string) []byte {
		return []byte("---\ntitle: T\nid: \"" + id + "\"\n---\n\nbody\n")
	}
	p, err := Parse("t", file(good))
	if err != nil || p.Frontmatter.ID != good {
		t.Fatalf("a valid ID: %v, %q", err, p.Frontmatter.ID)
	}
	for _, bad := range []string{
		strings.ToUpper(good),                    // only lowercase is written
		"0b8f5f8e-3c1a-1d2e-9f00-1a2b3c4d5e6f",   // version 1
		"0b8f5f8e-3c1a-4d2e-cf00-1a2b3c4d5e6f",   // the wrong variant
		"{0b8f5f8e-3c1a-4d2e-9f00-1a2b3c4d5e6f}", // braces
		"0b8f5f8e3c1a4d2e9f001a2b3c4d5e6f",       // no dashes
		"c_0123456789abcdef",
		"garbage",
	} {
		if _, err := Parse("t", file(bad)); err == nil || !strings.Contains(err.Error(), "id") {
			t.Errorf("id %q: err = %v, want a front matter error about the id", bad, err)
		}
	}
	p, err = Parse("t", []byte("---\ntitle: T\n---\n\nbody\n"))
	if err != nil || p.Frontmatter.ID != "" {
		t.Fatalf("no ID is fine: %v, %q", err, p.Frontmatter.ID)
	}
}

// The ID is written after updated, as the editor's field order says.
func TestRenderIDOrder(t *testing.T) {
	const id = "0b8f5f8e-3c1a-4d2e-9f00-1a2b3c4d5e6f"
	out, err := Render(Frontmatter{Title: "T", ID: id, Author: "a"}, "b")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	u, i, a := strings.Index(s, "\nupdated:"), strings.Index(s, "\nid: "+id), strings.Index(s, "\nauthor:")
	if !(u >= 0 && u < i && i < a) {
		t.Errorf("order wrong:\n%s", s)
	}
	if strings.Contains(string(mustRender(t, Frontmatter{Title: "T"})), "id:") {
		t.Errorf("a page with no ID has an id line")
	}
}

func mustRender(t *testing.T, fm Frontmatter) []byte {
	t.Helper()
	out, err := Render(fm, "")
	if err != nil {
		t.Fatal(err)
	}
	return out
}
