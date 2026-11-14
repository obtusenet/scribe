// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"path/filepath"
	"testing"
)

// A path in scribe.yaml that is not absolute is relative to the file.  A
// path that is not written must stay empty: an empty out means "use
// output_dir in site.yaml", and joining it with the file's directory
// turned it into that directory, which the builder then replaced.
func TestResolvePaths(t *testing.T) {
	cases := []struct {
		name        string
		configAt    string
		content     string
		out         string
		wantContent string
		wantOut     string
	}{
		{"no file", "", "content", "", "content", ""},
		{"file in cwd, out unset", "scribe.yaml", "content", "", "content", ""},
		{"file elsewhere, out unset", "/etc/scribe.yaml", "/var/www/c", "", "/var/www/c", ""},
		{"file in content dir, out unset", "content/scribe.yaml", ".", "", "content", ""},
		{"relative out", "/etc/scribe/scribe.yaml", "c", "../site", "/etc/scribe/c", "/etc/site"},
		{"absolute out", "/etc/scribe.yaml", "/c", "/srv/site", "/c", "/srv/site"},
		{"content unset", "/etc/scribe.yaml", "", "", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := Server{Content: c.content, Out: c.out}
			s.ResolvePaths(c.configAt)
			if s.Content != filepath.FromSlash(c.wantContent) {
				t.Errorf("content = %q, want %q", s.Content, c.wantContent)
			}
			if s.Out != filepath.FromSlash(c.wantOut) {
				t.Errorf("out = %q, want %q", s.Out, c.wantOut)
			}
		})
	}
}
