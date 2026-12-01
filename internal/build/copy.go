// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Copying files into the new site.
//
// The site is built whole in <out>.tmp and swapped in (swap), so every
// file of it is written on every build.  For the pages that is cheap;
// for the images it is not: a site with a few hundred megabytes of them
// spent a minute copying the same files at each publish.  So a file
// that the site being replaced already has, unchanged, is hard-linked
// from it instead of copied.
//
// Unchanged means the same size and the same modification time as the
// source: a copy is given its source's modification time, so the next
// build finds it.  Anything else (a new or changed file, a file the
// live site does not have, a link the file system refuses) is copied.
// The links are only ever between the live site and the new one, never
// to the content repository, so nothing done to the site's files can
// change the repository's.

// copier puts files into the new site, tmp, reusing those of the live
// site, live ("" for none).
type copier struct {
	tmp, live string
}

// dir copies a directory tree into dst, under c.tmp.  A missing source
// is a no-op.
func (c copier) dir(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !st.IsDir() {
		return c.file(src, dst)
	}
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		// A .gitkeep only keeps an empty directory in git; the site
		// has no use for it.  Other dot files (.well-known/) are copied.
		if info.Name() == ".gitkeep" {
			return nil
		}
		return c.file(p, target)
	})
}

// file puts src at dst, under c.tmp: a link to the live site's copy when
// it is unchanged, else a copy.
func (c copier) file(src, dst string) error {
	st, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	// What is at dst is replaced, never written into: it may be a link
	// to a file of the live site (a theme's file the site's static/
	// overrides), which writing would change on the live site.
	if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
		return err
	}
	if c.reuse(st, dst) {
		return nil
	}
	if err := copyFile(src, dst); err != nil {
		return err
	}
	return os.Chtimes(dst, st.ModTime(), st.ModTime())
}

// reuse links dst to the live site's file at the same place when it is
// a plain file of src's size and modification time, and says whether it
// did.
func (c copier) reuse(src os.FileInfo, dst string) bool {
	if c.live == "" || !src.Mode().IsRegular() {
		return false
	}
	rel, err := filepath.Rel(c.tmp, dst)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	prev := filepath.Join(c.live, rel)
	st, err := os.Lstat(prev)
	if err != nil || !st.Mode().IsRegular() || st.Size() != src.Size() || !st.ModTime().Equal(src.ModTime()) {
		return false
	}
	return os.Link(prev, dst) == nil
}

// copyFile copies the bytes of src to dst.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
