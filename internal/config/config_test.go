// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	raw := "title: T\nbase_url: https://x.test/\nnav: [a, b]\n"
	if err := os.WriteFile(filepath.Join(dir, "site.yaml"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Title != "T" || s.BaseURL != "https://x.test" {
		t.Errorf("site = %+v", s)
	}
	if s.Language != "en" {
		t.Errorf("Language default = %q", s.Language)
	}
	if len(s.Nav) != 2 || s.Nav[0] != "a" {
		t.Errorf("Nav = %v", s.Nav)
	}
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := Load(dir); err == nil {
		t.Error("missing site.yaml should error")
	}
	cases := map[string]string{
		"no title":    "base_url: https://x.test\n",
		"no base_url": "title: T\n",
		"bad yaml":    "title:\n\t- oops: [\n",
	}
	for name, raw := range cases {
		if err := os.WriteFile(filepath.Join(dir, "site.yaml"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}
