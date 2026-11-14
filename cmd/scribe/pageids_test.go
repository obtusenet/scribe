// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/obtusenet/scribe/internal/gitrepo"
)

func TestPageIDsCommand(t *testing.T) {
	dir := t.TempDir()
	r, err := gitrepo.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.WriteDraft("a", []byte("---\ntitle: A\n---\n\na\n")); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit("a", "save", "t"); err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`^a [0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}\n$`)

	var out, errb bytes.Buffer
	if rc := runPageIDs([]string{"--dry-run", dir}, &out, &errb); rc != 0 || !line.MatchString(out.String()) {
		t.Fatalf("dry run: rc %d, %q %q", rc, out.String(), errb.String())
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "drafts", "a.md"))
	if bytes.Contains(raw, []byte("id:")) {
		t.Fatal("the dry run wrote")
	}

	out.Reset()
	if rc := runPageIDs([]string{"--content", dir}, &out, &errb); rc != 0 || !line.MatchString(out.String()) {
		t.Fatalf("run: rc %d, %q %q", rc, out.String(), errb.String())
	}
	out.Reset()
	if rc := runPageIDs([]string{dir}, &out, &errb); rc != 0 || out.Len() != 0 {
		t.Fatalf("second run: rc %d, %q", rc, out.String())
	}

	errb.Reset()
	if rc := runPageIDs([]string{filepath.Join(dir, "nope")}, &out, &errb); rc != 1 || errb.Len() == 0 {
		t.Errorf("not a repository: rc %d, %q", rc, errb.String())
	}
	if rc := runPageIDs([]string{"a", "b"}, &out, &errb); rc != 2 {
		t.Errorf("two directories: rc %d", rc)
	}
}
