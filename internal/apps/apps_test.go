// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package apps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The apps in the order of their files' names; a file with a mistake
// left out, and said.
func TestLoad(t *testing.T) {
	dir := t.TempDir()
	icon := filepath.Join(dir, "members.svg")
	write(t, dir, "members.svg", "<svg/>")
	write(t, dir, "02-members.yaml", "name: Members\nurl: /membership/admin/\nicon: "+icon+"\nroles: [publisher]\nclaim: {members: admin}\n")
	write(t, dir, "01-editor.yaml", "name: Editor\nurl: /editor/\n")
	write(t, dir, "03-bad.yaml", "name: Bad\nurl: https://elsewhere.example/\n")
	write(t, dir, "04-unknown.yaml", "name: X\nurl: /x/\ncolour: red\n")
	write(t, dir, "05-noicon.yaml", "name: X\nurl: /x/\nicon: /no/such.svg\n")
	write(t, dir, "06-role.yaml", "name: X\nurl: /x/\nroles: [admin]\n")
	write(t, dir, "07-noname.yaml", "url: /x/\n")
	write(t, dir, "notes.txt", "not an app")
	apps, problems := Load(dir)
	var ids []string
	for _, a := range apps {
		ids = append(ids, a.ID)
	}
	if strings.Join(ids, " ") != "01-editor 02-members" {
		t.Errorf("apps %v", ids)
	}
	if m := apps[1]; m.Name != "Members" || m.URL != "/membership/admin/" || m.Icon != icon || m.Claim["members"] != "admin" {
		t.Errorf("members %+v", m)
	}
	want := []string{"03-bad.yaml: url", "04-unknown.yaml: yaml: unmarshal errors", "05-noicon.yaml: icon", "06-role.yaml: roles", "07-noname.yaml: name is required"}
	if len(problems) != len(want) {
		t.Fatalf("problems %q", problems)
	}
	for i, w := range want {
		if !strings.Contains(problems[i], w) || !strings.HasSuffix(problems[i], "left out") {
			t.Errorf("problem %d: %q, want %q", i, problems[i], w)
		}
	}
	if a, p := Load(filepath.Join(dir, "none")); a != nil || p != nil {
		t.Errorf("no directory: %v %v", a, p)
	}
}

// Who sees an app: its roles, and its claim, a string or in a list.
func TestVisible(t *testing.T) {
	members := App{Roles: []string{"publisher"}, Claim: map[string]string{"members": "admin"}}
	for _, c := range []struct {
		role   string
		claims map[string]any
		want   bool
	}{
		{"publisher", map[string]any{"members": "admin"}, true},
		{"publisher", map[string]any{"members": []any{"reader", "admin"}}, true},
		{"publisher", map[string]any{"members": "reader"}, false},
		{"publisher", nil, false},
		{"editor", map[string]any{"members": "admin"}, false},
	} {
		if got := members.Visible(c.role, c.claims); got != c.want {
			t.Errorf("%s %v: %v", c.role, c.claims, got)
		}
	}
	if !(App{}).Visible("contributor", nil) {
		t.Error("an app with no roles or claim is not everyone's")
	}
}

// The directory is read again when a file is added, edited or removed.
func TestDirReloads(t *testing.T) {
	dir := t.TempDir()
	var logged []string
	d := NewDir(dir, func(s string) { logged = append(logged, s) })
	if len(d.Apps()) != 0 {
		t.Fatal("an empty directory has apps")
	}
	write(t, dir, "01-editor.yaml", "name: Editor\nurl: /editor/\n")
	if a := d.Apps(); len(a) != 1 || a[0].Name != "Editor" {
		t.Errorf("added: %+v", a)
	}
	write(t, dir, "01-editor.yaml", "name: The editor\nurl: /editor/\n")
	later := time.Now().Add(time.Minute)
	os.Chtimes(filepath.Join(dir, "01-editor.yaml"), later, later)
	if a, ok := d.Find("01-editor"); !ok || a.Name != "The editor" {
		t.Errorf("edited: %+v %v", a, ok)
	}
	write(t, dir, "02-bad.yaml", "name: Bad\n")
	d.Apps()
	d.Apps()
	if len(logged) != 1 {
		t.Errorf("a bad file is logged once each time it changes, not each read: %q", logged)
	}
	os.Remove(filepath.Join(dir, "01-editor.yaml"))
	if len(d.Apps()) != 0 {
		t.Error("removed, and still there")
	}
}
