// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSite(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

const navSite = `# Site configuration
title: My Site
base_url: https://example.com

# Navigation: page slugs in display order.
nav:
  - hello
  - about
  - notes # a comment

output_dir: ../site-out
`

func TestRenameNavSlug(t *testing.T) {
	dir := writeSite(t, navSite)
	changed, err := RenameNavSlug(dir, "hello", "greeting")
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected a change")
	}
	b, err := os.ReadFile(filepath.Join(dir, "site.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if !strings.Contains(got, "  - greeting\n") {
		t.Errorf("nav entry not renamed:\n%s", got)
	}
	if strings.Contains(got, "- hello") {
		t.Errorf("old nav entry remains:\n%s", got)
	}
	// The rest of the file must be untouched, comments included.
	if !strings.Contains(got, "# Site configuration") {
		t.Errorf("comments lost:\n%s", got)
	}
	if !strings.Contains(got, "# Navigation: page slugs in display order.") {
		t.Errorf("comments lost:\n%s", got)
	}
	if !strings.Contains(got, "  - notes # a comment") {
		t.Errorf("trailing comment lost:\n%s", got)
	}
	if !strings.Contains(got, "output_dir: ../site-out") {
		t.Errorf("settings lost:\n%s", got)
	}
}

func TestRenameNavSlugIgnoresOtherLists(t *testing.T) {
	dir := writeSite(t, "title: T\nbase_url: https://x.test\nother:\n  - hello\n")
	changed, err := RenameNavSlug(dir, "hello", "greeting")
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Error("a slug outside the nav block must not be rewritten")
	}
}

func TestRenameNavSlugMissingEntry(t *testing.T) {
	dir := writeSite(t, navSite)
	changed, err := RenameNavSlug(dir, "not-there", "greeting")
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Error("expected no change for a slug that is not in the nav")
	}
}

func TestRenameNavSlugNoFile(t *testing.T) {
	changed, err := RenameNavSlug(t.TempDir(), "a", "b")
	if err != nil {
		t.Fatalf("a missing site.yaml must not be an error: %v", err)
	}
	if changed {
		t.Error("expected no change")
	}
}

// A deleted page leaves the navigation: a nav entry that names no page
// stops the whole build.
func TestRemoveNavSlug(t *testing.T) {
	dir := writeSite(t, navSite)
	changed, err := RemoveNavSlug(dir, "hello")
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected a change")
	}
	b, err := os.ReadFile(filepath.Join(dir, "site.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if strings.Contains(got, "- hello") {
		t.Errorf("the entry is still there:\n%s", got)
	}
	if !strings.Contains(got, "  - notes # a comment") || !strings.Contains(got, "output_dir: ../site-out") {
		t.Errorf("the rest of the file changed:\n%s", got)
	}
	site, err := Load(dir)
	if err != nil {
		t.Fatalf("the file no longer loads: %v", err)
	}
	for _, s := range site.Nav {
		if s == "hello" {
			t.Errorf("nav = %v", site.Nav)
		}
	}
	if changed, _ := RemoveNavSlug(dir, "nowhere"); changed {
		t.Error("removing a slug that is not there changed the file")
	}
}
