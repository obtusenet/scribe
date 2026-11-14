// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The editor's Page type menu comes from the theme.
func TestThemeListsThePageTypes(t *testing.T) {
	ts, repo := newTestServer(t)
	dir := repo.Dir()
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("site.yaml", "title: T\nbase_url: https://t.test\ntheme: t\n")
	write("themes/t/theme.yaml", "name: Tee\ndescription: D.\ntypes:\n  - name: page\n    label: Page\n  - name: wide\n    label: Wide\n    description: Wider.\n")
	for _, f := range []string{"page.html", "wide.html", "index.html", "feed.xml.tmpl", "sitemap.xml.tmpl"} {
		write("themes/t/templates/"+f, "x")
	}
	code, body := doRaw(t, ts, "GET", "/api/theme", "")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	var got struct {
		Dir, Name, Description string
		Types                  []struct{ Name, Label, Description string }
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if got.Dir != "t" || got.Name != "Tee" || len(got.Types) != 2 || got.Types[1].Label != "Wide" || got.Types[1].Description != "Wider." {
		t.Errorf("theme = %+v", got)
	}
	if strings.Contains(body, "path") {
		t.Errorf("the answer carries the path on disk: %s", body)
	}

	// A theme that does not load: the reason, as the build gives it.
	write("site.yaml", "title: T\nbase_url: https://t.test\ntheme: gone\n")
	code, body = doRaw(t, ts, "GET", "/api/theme", "")
	if code != 500 || !strings.Contains(body, "no directory themes/gone") {
		t.Errorf("%d %s", code, body)
	}
}
