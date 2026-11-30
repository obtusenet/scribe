// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package page

import (
	"reflect"
	"strings"
	"testing"
)

const accessFile = "---\ntitle: For members\npublished: false\naccess:\n- basic\n- vip\n---\n\nBody.\n"

// A page's levels survive a parse and a render, in their order, and a
// page with none stays without the key.
func TestAccessRoundTrip(t *testing.T) {
	p, err := Parse("m", []byte(accessFile))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !reflect.DeepEqual(p.Frontmatter.Access, []string{"basic", "vip"}) {
		t.Errorf("Access = %v", p.Frontmatter.Access)
	}
	out, err := Render(p.Frontmatter, p.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "access:\n    - basic\n    - vip\n") {
		t.Errorf("render:\n%s", out)
	}
	again, err := Parse("m", out)
	if err != nil || !reflect.DeepEqual(again.Frontmatter, p.Frontmatter) {
		t.Errorf("re-parse: %+v, %v", again, err)
	}

	pub, err := Parse("p", []byte("---\ntitle: Public\n---\n\nBody.\n"))
	if err != nil {
		t.Fatal(err)
	}
	if pub.Frontmatter.Access != nil {
		t.Errorf("a public page has Access %v", pub.Frontmatter.Access)
	}
	out, _ = Render(pub.Frontmatter, pub.Body)
	if strings.Contains(string(out), "access") {
		t.Errorf("a public page renders access:\n%s", out)
	}
	// null is no levels, as leaving the key out is.
	if p, err := Parse("n", []byte("---\ntitle: N\naccess: null\n---\n")); err != nil || p.Frontmatter.Access != nil {
		t.Errorf("access: null: %v, %v", p, err)
	}
}

func TestAccessParseErrors(t *testing.T) {
	cases := map[string]struct{ access, want string }{
		"empty":     {"access: []", "access is empty"},
		"twice":     {"access: [basic, basic]", "twice"},
		"bad name":  {"access: [Basic Members]", "cannot be a level"},
		"not lists": {"access: basic", "cannot unmarshal"},
	}
	for name, c := range cases {
		_, err := Parse("t", []byte("---\ntitle: T\n"+c.access+"\n---\n"))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want it to say %q", name, err, c.want)
		}
	}
}

func TestCheckAccess(t *testing.T) {
	if err := CheckAccess(nil); err != nil {
		t.Errorf("nil: %v", err)
	}
	if err := CheckAccess([]string{"basic", "vip"}); err != nil {
		t.Errorf("two levels: %v", err)
	}
	for _, bad := range [][]string{{}, {"a", "a"}, {""}, {"a/b"}} {
		if err := CheckAccess(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
