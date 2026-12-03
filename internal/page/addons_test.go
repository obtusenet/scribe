// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package page

import (
	"strings"
	"testing"
)

// An add-on's block (scribe-addons(5), FRONT MATTER) is read, kept,
// and written back after scribe's own keys; any other unknown key is
// still an error.
func TestAddonBlocks(t *testing.T) {
	raw := "---\ntitle: Sale\nplan:\n  price: 12\n  tiers: [a, b]\naccess: [basic]\npopuli: {}\n---\n\nBody.\n"
	p, err := Parse("sale", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	fm := p.Frontmatter
	if fm.Title != "Sale" || len(fm.Access) != 1 || fm.Addons["plan"]["price"] != 12 || fm.Addons["populi"] == nil {
		t.Fatalf("parsed %+v", fm)
	}
	out, err := Render(fm, p.Body)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Index(s, "access:") > strings.Index(s, "plan:") {
		t.Errorf("a block before scribe's keys:\n%s", s)
	}
	if !strings.Contains(s, "plan:\n    price: 12\n    tiers:\n        - a\n        - b\npopuli: {}\n---") {
		t.Errorf("rendered:\n%s", s)
	}
	again, err := Parse("sale", out)
	if err != nil || again.Frontmatter.Addons["plan"]["price"] != 12 {
		t.Errorf("round trip: %v %+v", err, again)
	}

	for name, bad := range map[string]string{
		"a misspelt key, a list":   "---\ntitle: x\nacess: [basic]\n---\n",
		"a misspelt key, a string": "---\ntitle: x\ndescripton: y\n---\n",
		"scribe's key as a block":  "---\ntitle: x\ntags: {a: b}\n---\n",
		"not an add-on's name":     "---\ntitle: x\nPlan: {a: b}\n---\n",
	} {
		if _, err := Parse("x", []byte(bad)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Only blocks: scribe's keys decode from nothing.
	if p, err := Parse("x", []byte("---\nplan: {a: 1}\n---\n")); err != nil || p.Frontmatter.Addons["plan"]["a"] != 1 {
		t.Errorf("only a block: %v", err)
	}
	if _, err := Render(Frontmatter{Title: "x", Addons: map[string]map[string]any{"title": {}}}, ""); err == nil {
		t.Error("a block named title rendered")
	}
}
