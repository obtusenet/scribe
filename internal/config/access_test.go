// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const levelsSite = `title: T
base_url: https://x.test
access:
  - name: basic
    label: Basic members
  - name: advanced
    dir: adv
    includes: [basic]
  - name: vip
    label: VIP
    includes: [advanced]
membership:
  enabled: true
`

func names(ls []Level) string {
	var out []string
	for _, l := range ls {
		out = append(out, l.Name)
	}
	return strings.Join(out, " ")
}

func TestLoadLevels(t *testing.T) {
	s, err := Load(writeSite(t, levelsSite))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(s.Access) != 3 {
		t.Fatalf("Access = %+v", s.Access)
	}
	basic, adv, vip := s.Access[0], s.Access[1], s.Access[2]
	if basic.Label != "Basic members" || basic.Dir != "basic" {
		t.Errorf("basic = %+v", basic)
	}
	// The label and the directory default to the name.
	if adv.Label != "advanced" || adv.Dir != "adv" {
		t.Errorf("advanced = %+v", adv)
	}
	if vip.Dir != "vip" {
		t.Errorf("vip = %+v", vip)
	}
	if s.SubscribeSlug() != DefaultSubscribe {
		t.Errorf("SubscribeSlug = %q, want the default", s.SubscribeSlug())
	}
}

// A site with no levels loads as before: every page is public.
func TestLoadNoLevels(t *testing.T) {
	s, err := Load(writeSite(t, "title: T\nbase_url: https://x.test\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Access) != 0 || len(s.Reach([]string{"basic"})) != 0 {
		t.Errorf("Access = %+v", s.Access)
	}
}

func TestLoadLevelErrors(t *testing.T) {
	const head = "title: T\nbase_url: https://x.test\n"
	cases := map[string]struct{ yaml, want string }{
		"no name": {
			"access:\n  - label: X\n", "has no name"},
		"bad name": {
			"access:\n  - name: Basic\n", "lowercase"},
		"twice": {
			"access:\n  - name: a\n  - name: a\n", "declared twice"},
		"bad dir": {
			"access:\n  - name: a\n    dir: members/a\n", "one directory name"},
		"reserved dir": {
			"access:\n  - name: a\n    dir: assets\n", "builder's own"},
		"tags dir": {
			"access:\n  - name: tags\n", "builder's own"},
		"same dir": {
			"access:\n  - name: a\n    dir: m\n  - name: b\n    dir: m\n", "same dir"},
		"unknown include": {
			"access:\n  - name: a\n    includes: [b]\n", "not a level"},
		"includes itself": {
			"access:\n  - name: a\n    includes: [a]\n", "includes itself"},
		"include twice": {
			"access:\n  - name: a\n  - name: b\n    includes: [a, a]\n", "twice"},
		"cycle": {
			"access:\n  - name: a\n    includes: [c]\n  - name: b\n    includes: [a]\n  - name: c\n    includes: [b]\n",
			"circle"},
		"not a mapping": {
			"access:\n  - basic\n", "cannot unmarshal"},
		"the old subscribe key": {
			"subscribe: join\n", "moved into the membership section"},
	}
	for name, c := range cases {
		_, err := Load(writeSite(t, head+c.yaml))
		if err == nil {
			t.Errorf("%s: loaded, want an error", name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q, want it to say %q", name, err, c.want)
		}
	}
}

// A key scribe does not know, at the top or inside a level, is reported
// and ignored: the site still loads.
func TestLoadWarnsOfUnknownKeys(t *testing.T) {
	s, err := Load(writeSite(t, levelsSite+"colour: blue\nimages:\n  size: 10\naccess2: x\n"+
		"nav: [a]\n"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got := strings.Join(s.Warnings, "\n")
	for _, want := range []string{`"colour"`, `"images.size"`, `"access2"`} {
		if !strings.Contains(got, want) {
			t.Errorf("warnings %q do not name %s", got, want)
		}
	}
	if len(s.Warnings) != 3 {
		t.Errorf("warnings = %q, want 3", s.Warnings)
	}

	s, err = Load(writeSite(t, "title: T\nbase_url: https://x.test\naccess:\n  - name: a\n  - name: b\n    include: [a]\nmembership:\n  enabled: true\n"))
	if err != nil {
		t.Fatalf("Load with a misspelt key in a level: %v", err)
	}
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0], `"access[2].include"`) {
		t.Errorf("warnings = %q", s.Warnings)
	}
	// The misspelt key is ignored, so b does not get a's pages.
	if got := names(s.Reach([]string{"a"})); got != "a" {
		t.Errorf("Reach(a) = %q", got)
	}

	s, err = Load(writeSite(t, levelsSite))
	if err != nil || len(s.Warnings) != 0 {
		t.Errorf("a clean site: warnings %q, err %v", s.Warnings, err)
	}
}

func TestReach(t *testing.T) {
	s, err := Load(writeSite(t, levelsSite))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		access []string
		want   string
	}{
		{nil, ""},
		{[]string{"basic"}, "basic advanced vip"},
		{[]string{"advanced"}, "advanced vip"},
		{[]string{"vip"}, "vip"},
		// Ticking several adds nothing twice, and keeps site.yaml's order.
		{[]string{"vip", "basic"}, "basic advanced vip"},
	}
	for _, c := range cases {
		if got := names(s.Reach(c.access)); got != c.want {
			t.Errorf("Reach(%v) = %q, want %q", c.access, got, c.want)
		}
	}
}

func TestCheckAccess(t *testing.T) {
	s, err := Load(writeSite(t, levelsSite))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckAccess(nil); err != nil {
		t.Errorf("public page: %v", err)
	}
	if err := s.CheckAccess([]string{"basic", "vip"}); err != nil {
		t.Errorf("two levels: %v", err)
	}
	bad := map[string][]string{
		"empty":   {},
		"unknown": {"gold"},
		"twice":   {"basic", "basic"},
	}
	for name, access := range bad {
		if err := s.CheckAccess(access); err == nil {
			t.Errorf("%s: accepted %v", name, access)
		}
	}
	var none Site
	if err := none.CheckAccess([]string{"basic"}); err == nil || !strings.Contains(err.Error(), "declares no levels") {
		t.Errorf("a site with no levels: %v", err)
	}
}

func TestRenameMemberSlug(t *testing.T) {
	dir := writeSite(t, "title: T\n# the pages members are sent to\nmembership:\n  enabled: true\n"+
		"  # readers without the level\n  subscribe: join # ours\n  signin: \"join\"\n  manage: me\nnav:\n  - join\nother:\n  subscribe: join\n")
	changed, err := RenameMemberSlug(dir, "join", "members")
	if err != nil || !changed {
		t.Fatalf("changed = %v, err = %v", changed, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "site.yaml"))
	got := string(b)
	for _, want := range []string{"  subscribe: members # ours\n", "  signin: members\n", "  manage: me\n",
		"# readers without the level", "# the pages members are sent to",
		// The nav is RenameNavSlug's; another section's key of the same
		// name is not membership's.
		"  - join\n", "other:\n  subscribe: join\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("site.yaml lacks %q:\n%s", want, got)
		}
	}
	if changed, _ := RenameMemberSlug(dir, "other", "x"); changed {
		t.Error("renamed a page site.yaml does not name")
	}
	if changed, err := RenameMemberSlug(t.TempDir(), "a", "b"); changed || err != nil {
		t.Errorf("no site.yaml: changed = %v, err = %v", changed, err)
	}
}

func TestPageURLsAndLevelsEnv(t *testing.T) {
	s, err := Load(writeSite(t, levelsSite))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.PageURLs("p", nil), " "); got != "https://x.test/p.html" {
		t.Errorf("public: %q", got)
	}
	want := "https://x.test/basic/p.html https://x.test/adv/p.html https://x.test/vip/p.html"
	if got := strings.Join(s.PageURLs("p", []string{"basic"}), " "); got != want {
		t.Errorf("basic: %q", got)
	}
	if got := s.PageURLs("p", []string{"gold"}); len(got) != 0 {
		t.Errorf("a level the site lacks has addresses: %q", got)
	}
	if got := s.LevelsEnv(); got != "basic=basic advanced=adv vip=vip" {
		t.Errorf("LevelsEnv = %q", got)
	}
	if got := strings.Join(LevelNames(s.Reach([]string{"advanced"})), " "); got != "advanced vip" {
		t.Errorf("LevelNames = %q", got)
	}
	var none Site
	if none.LevelsEnv() != "" {
		t.Error("no levels, LevelsEnv not empty")
	}
}
