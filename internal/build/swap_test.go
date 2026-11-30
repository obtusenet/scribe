// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package build

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// locked makes dir/locked/file, which the builder cannot delete: the
// directory it is in may not be written.  The test's cleanup unlocks it.
func locked(t *testing.T, dir string) {
	t.Helper()
	l := filepath.Join(dir, "locked")
	if err := os.MkdirAll(l, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(l, "file"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(l, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(l, 0o755) })
}

// unlockAll lets t.TempDir's cleanup delete what locked made, wherever a
// build moved it.
func unlockAll(t *testing.T, root string) {
	t.Cleanup(func() {
		_ = filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
			if err == nil && info.IsDir() {
				_ = os.Chmod(p, 0o755)
			}
			return nil
		})
	})
}

// A tree the builder may not delete, in the previous site or left
// behind as .old, does not stop the builds after it: the site is
// swapped in, the tree is moved aside with a warning naming it, and the
// build succeeds.
func TestSwapPastATreeItCannotDelete(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root deletes the locked directory")
	}
	var warned []string
	defer func(w func(string, ...any)) { Warn = w }(Warn)
	Warn = func(format string, args ...any) { warned = append(warned, fmt.Sprintf(format, args...)) }

	parent := t.TempDir()
	unlockAll(t, parent)
	out := filepath.Join(parent, "site")
	src := filepath.Join("testdata", "site")
	if err := Run(src, out); err != nil {
		t.Fatalf("first build: %v", err)
	}

	// The previous site holds what cannot be deleted: the new one goes in,
	// and the build succeeds with a warning.
	locked(t, out)
	if err := Run(src, out); err != nil {
		t.Fatalf("build over an undeletable site: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "locked")); !os.IsNotExist(err) {
		t.Errorf("the new site has the old one's locked directory")
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil {
		t.Errorf("the new site is not in place: %v", err)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], out+".old") {
		t.Errorf("warnings = %q, want one naming %s.old", warned, out)
	}

	// The next build finds .old in its way and moves it aside.
	warned = nil
	if err := Run(src, out); err != nil {
		t.Fatalf("build with an undeletable .old: %v", err)
	}
	stale, _ := filepath.Glob(out + ".old.stale-*")
	if len(stale) != 1 {
		t.Fatalf("moved aside: %q, want one", stale)
	}
	if _, err := os.Stat(filepath.Join(stale[0], "locked", "file")); err != nil {
		t.Errorf("the undeletable tree is not in %s: %v", stale[0], err)
	}
	if len(warned) != 1 || !strings.Contains(warned[0], stale[0]) {
		t.Errorf("warnings = %q, want one naming %s", warned, stale[0])
	}
	if _, err := os.Stat(out + ".old"); !os.IsNotExist(err) {
		t.Errorf("%s.old is left: %v", out, err)
	}

	// And then the builds are quiet again.
	warned = nil
	if err := Run(src, out); err != nil {
		t.Fatalf("build after: %v", err)
	}
	if len(warned) != 0 {
		t.Errorf("warnings after: %q", warned)
	}
}

// A .tmp left by a build that stopped, and that cannot be deleted, is
// moved aside the same way.
func TestBuildPastATmpItCannotDelete(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root deletes the locked directory")
	}
	var warned []string
	defer func(w func(string, ...any)) { Warn = w }(Warn)
	Warn = func(format string, args ...any) { warned = append(warned, fmt.Sprintf(format, args...)) }

	parent := t.TempDir()
	unlockAll(t, parent)
	out := filepath.Join(parent, "site")
	locked(t, out+".tmp")
	if err := Run(filepath.Join("testdata", "site"), out); err != nil {
		t.Fatalf("build: %v", err)
	}
	if _, err := os.Stat(filepath.Join(out, "locked")); !os.IsNotExist(err) {
		t.Errorf("the site has the old .tmp's locked directory")
	}
	stale, _ := filepath.Glob(out + ".tmp.stale-*")
	if len(stale) != 1 || len(warned) != 1 || !strings.Contains(warned[0], stale[0]) {
		t.Errorf("moved aside %q, warnings %q", stale, warned)
	}
}
