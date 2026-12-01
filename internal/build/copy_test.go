// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func stat(t *testing.T, p string) os.FileInfo {
	t.Helper()
	st, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// An image that has not changed is linked from the live site, not
// copied again; one that has changed is copied; and no file of the site
// is ever the repository's own.
func TestUnchangedFilesAreLinkedFromTheLiveSite(t *testing.T) {
	content := draftRepo(t)
	out := filepath.Join(t.TempDir(), "site")
	pic := filepath.Join(out, "assets", "live", "aaaa-pic.png")
	src := filepath.Join(content, "assets", "live", "aaaa-pic.png")

	if err := Run(content, out); err != nil {
		t.Fatal(err)
	}
	first := stat(t, pic)
	if !first.ModTime().Equal(stat(t, src).ModTime()) {
		t.Errorf("the copy's time is %v, the source's %v: the next build cannot tell it is unchanged",
			first.ModTime(), stat(t, src).ModTime())
	}
	if os.SameFile(first, stat(t, src)) {
		t.Fatal("the site's image is the repository's file")
	}

	if err := Run(content, out); err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(first, stat(t, pic)) {
		t.Error("an unchanged image was copied again, not linked from the live site")
	}

	// Changed: the same size, a later time.
	if err := os.WriteFile(src, []byte("GIF"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(src, later, later); err != nil {
		t.Fatal(err)
	}
	if err := Run(content, out); err != nil {
		t.Fatal(err)
	}
	if os.SameFile(first, stat(t, pic)) {
		t.Error("a changed image was linked from the live site")
	}
	if got := readFile(t, pic); got != "GIF" {
		t.Errorf("the site's image holds %q, want the new %q", got, "GIF")
	}
}

// A file the new site replaces (a theme's static file that the site's
// own static/ overrides) is replaced, not written into: it may be a
// link to the live site's file, which must not change while it is
// being served.
func TestOverridingALinkedFileLeavesTheLiveSiteAlone(t *testing.T) {
	content := draftRepo(t)
	out := filepath.Join(t.TempDir(), "site")
	if err := os.MkdirAll(filepath.Join(content, "themes", "t", "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(content, "themes", "t", "static", "site.css"), []byte("theme"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(content, out); err != nil {
		t.Fatal(err)
	}
	// Keep a name for the live site's file, to see it after the swap.
	keep := filepath.Join(t.TempDir(), "kept.css")
	if err := os.Link(filepath.Join(out, "site.css"), keep); err != nil {
		t.Skipf("no hard links here: %v", err)
	}

	if err := os.MkdirAll(filepath.Join(content, "static"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(content, "static", "site.css"), []byte("site!"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(content, out); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(out, "site.css")); got != "site!" {
		t.Errorf("site.css is %q, want the site's own", got)
	}
	if got := readFile(t, keep); got != "theme" {
		t.Errorf("the previous site's site.css was written into: it holds %q", got)
	}
}

// A file of the live site that differs from its source but has kept
// its size and time is the one case reuse cannot see.  Writing into
// the site is not something scribe does, so the case is a hook's; this
// pins down that an edit which moves the time is seen.
func TestAnEditedSiteFileIsCopiedAgain(t *testing.T) {
	content := draftRepo(t)
	out := filepath.Join(t.TempDir(), "site")
	// The source an hour old: a file's time moves only once per clock
	// tick on some systems (OpenBSD), so an edit made just after the
	// source was written could otherwise get the source's very time.
	src := filepath.Join(content, "assets", "live", "aaaa-pic.png")
	earlier := time.Now().Add(-time.Hour)
	if err := os.Chtimes(src, earlier, earlier); err != nil {
		t.Fatal(err)
	}
	if err := Run(content, out); err != nil {
		t.Fatal(err)
	}
	pic := filepath.Join(out, "assets", "live", "aaaa-pic.png")
	if err := os.WriteFile(pic, []byte("BAD"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Run(content, out); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, pic); got != "PNG" {
		t.Errorf("the site's image holds %q, want the repository's %q", got, "PNG")
	}
}
