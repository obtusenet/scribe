// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// video in site.yaml: absent allows every provider scribe knows, a list
// allows those, an empty list none; a name scribe does not know is
// warned of and ignored.
func TestVideoProviders(t *testing.T) {
	for _, c := range []struct {
		yaml string
		want []string
		warn string
	}{
		{"", []string{"youtube", "vimeo"}, ""},
		{"video: [YouTube]\n", []string{"youtube"}, ""},
		{"video: []\n", []string{}, ""},
		{"video: [vimeo, peertube]\n", []string{"vimeo"}, `unknown provider "peertube"`},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "site.yaml"), []byte("title: T\nbase_url: https://x.test\n"+c.yaml), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := Load(dir)
		if err != nil {
			t.Fatalf("%q: %v", c.yaml, err)
		}
		if got := s.Videos(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q: Videos() = %q, want %q", c.yaml, got, c.want)
		}
		warned := strings.Join(s.Warnings, "\n")
		if (c.warn == "") != (warned == "") || !strings.Contains(warned, c.warn) {
			t.Errorf("%q: warnings %q, want %q", c.yaml, warned, c.warn)
		}
	}
}
