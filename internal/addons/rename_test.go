// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package addons

import (
	"os"
	"path/filepath"
	"testing"
)

// A renamed page an add-on supplies keeps its place in addon.yaml, in
// either style; other slugs, keys and comments are left alone.
func TestRenamePageSlug(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(dir, "addons", name, "addon.yaml")
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(body), 0o644)
	}
	write("populi", "contract: 1\n# slug: join, in a comment\npages:\n  - {role: signin, slug: join}\n  - {role: subscribe, slug: joiner}\n  - role: manage\n    slug: \"join\"  # the account\n")
	write("other", "contract: 1\npages:\n  - {role: x, slug: other}\n")
	changed, err := RenamePageSlug(dir, "join", "welcome")
	if err != nil {
		t.Fatal(err)
	}
	if len(changed) != 1 || changed[0] != "addons/populi/addon.yaml" {
		t.Errorf("changed %v", changed)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "addons", "populi", "addon.yaml"))
	want := "contract: 1\n# slug: join, in a comment\npages:\n  - {role: signin, slug: welcome}\n  - {role: subscribe, slug: joiner}\n  - role: manage\n    slug: \"welcome\"  # the account\n"
	if string(b) != want {
		t.Errorf("addon.yaml:\n%s\nwant\n%s", b, want)
	}
	if changed, err := RenamePageSlug(t.TempDir(), "a", "b"); err != nil || changed != nil {
		t.Errorf("no addons/: %v %v", changed, err)
	}
}
