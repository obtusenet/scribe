// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const hookLevelsSite = "title: T\nbase_url: https://site.test/\naccess:\n" +
	"  - {name: basic, label: Basic, dir: members}\n" +
	"  - {name: vip, label: VIP, dir: vip, includes: [basic]}\n" +
	"membership: {enabled: true}\n"

const envDump = "#!/bin/sh\necho \"$SCRIBE_EVENT|${SCRIBE_ACCESS-unset}|${SCRIBE_REACH-unset}|$SCRIBE_URL|$SCRIBE_URLS|${SCRIBE_LEVELS-unset}|${SCRIBE_MEMBERSHIP-unset}\" >> env.txt\n"

// A hook is told a page's levels (post-build runs before post-publish), the levels it reaches and every
// address it has; post-build is told the site's levels.
func TestHooksAreToldTheLevels(t *testing.T) {
	h := newHookSite(t, map[string]string{"pre-publish": envDump, "post-publish": envDump, "post-build": envDump})
	os.WriteFile(filepath.Join(h.dir, "site.yaml"), []byte(hookLevelsSite), 0o644)
	// The pages membership names, which the build needs.
	for _, slug := range []string{"signin", "signout", "account", "subscribe"} {
		os.WriteFile(filepath.Join(h.dir, "pages", slug+".md"),
			[]byte("---\ntitle: "+slug+"\npublished: true\n---\n\n"+slug+".\n"), 0o644)
	}
	savePage(t, h.ts, "M", "m", []string{"basic"})
	savePage(t, h.ts, "P", "p", nil)
	for _, slug := range []string{"m", "p"} {
		if code, doc := doMap(t, h.ts, "POST", "/api/pages/"+slug+"/publish", nil, ""); code != 200 {
			t.Fatalf("publish %s: %d %v", slug, code, doc)
		}
	}
	want := "" +
		"pre-publish|basic|basic vip|https://site.test/members/m.html|https://site.test/members/m.html https://site.test/vip/m.html|unset|on\n" +
		"post-build|unset|unset|||basic=members vip=vip|on\n" +
		"post-publish|basic|basic vip|https://site.test/members/m.html|https://site.test/members/m.html https://site.test/vip/m.html|unset|on\n" +
		"pre-publish|unset|unset|https://site.test/p.html|https://site.test/p.html|unset|on\n" +
		"post-build|unset|unset|||basic=members vip=vip|on\n" +
		"post-publish|unset|unset|https://site.test/p.html|https://site.test/p.html|unset|on\n"
	if got := h.file("env.txt"); got != want {
		t.Errorf("hooks were told\n%s\nwant\n%s", got, want)
	}
}

// A site with no levels: nothing new is set, and the address is as it
// always was.
func TestHooksWithoutLevels(t *testing.T) {
	h := newHookSite(t, map[string]string{"post-publish": envDump, "post-build": envDump})
	h.draft(t)
	if code, doc := doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, ""); code != 200 {
		t.Fatalf("publish: %d %v", code, doc)
	}
	want := "post-build|unset|unset|||unset|unset\n" +
		"post-publish|unset|unset|https://site.test/p.html|https://site.test/p.html|unset|unset\n"
	if got := h.file("env.txt"); got != want {
		t.Errorf("hooks were told\n%s\nwant\n%s", got, want)
	}
}

// Membership off: a page for members has no address and reaches no
// level, and post-build is told of no levels, since none is built.
func TestHooksWithMembershipOff(t *testing.T) {
	h := newHookSite(t, map[string]string{"post-publish": envDump, "post-build": envDump})
	os.WriteFile(filepath.Join(h.dir, "site.yaml"),
		[]byte(strings.Replace(hookLevelsSite, "enabled: true", "enabled: false", 1)), 0o644)
	savePage(t, h.ts, "M", "m", []string{"basic"})
	if code, doc := doMap(t, h.ts, "POST", "/api/pages/m/publish", nil, ""); code != 200 {
		t.Fatalf("publish m: %d %v", code, doc)
	}
	want := "post-build|unset|unset|||unset|off\n" +
		"post-publish|basic|unset|||unset|off\n"
	if got := h.file("env.txt"); got != want {
		t.Errorf("hooks were told\n%s\nwant\n%s", got, want)
	}
}
