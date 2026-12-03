// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"testing"
)

const envDump = "#!/bin/sh\necho \"$SCRIBE_EVENT|${SCRIBE_ACCESS-unset}|$SCRIBE_URL|$SCRIBE_URLS|${SCRIBE_RESTRICTED-unset}|${SCRIBE_REACH-unset}${SCRIBE_LEVELS-unset}${SCRIBE_MEMBERSHIP-unset}${SCRIBE_MEMBERS-unset}\" >> env.txt\n"

// A hook is told a page's access (post-build runs before post-publish)
// and its one address, in the restricted directory; every hook the
// directory.  What scribe told of membership before add-ons is gone:
// the add-on knows its levels.
func TestHooksAreToldTheAccess(t *testing.T) {
	h := newHookSite(t, map[string]string{"pre-publish": envDump, "post-publish": envDump, "post-build": envDump})
	writeAddon(t, h.dir, "populi", "contract: 1\nrestricted: {dir: club}\n")
	savePage(t, h.ts, "M", "m", []string{"basic", "vip"})
	savePage(t, h.ts, "P", "p", nil)
	for _, slug := range []string{"m", "p"} {
		if code, doc := doMap(t, h.ts, "POST", "/api/pages/"+slug+"/publish", nil, ""); code != 200 {
			t.Fatalf("publish %s: %d %v", slug, code, doc)
		}
	}
	want := "" +
		"pre-publish|basic vip|https://site.test/club/m.html|https://site.test/club/m.html|club|unsetunsetunsetunset\n" +
		"post-build|unset|||club|unsetunsetunsetunset\n" +
		"post-publish|basic vip|https://site.test/club/m.html|https://site.test/club/m.html|club|unsetunsetunsetunset\n" +
		"pre-publish|unset|https://site.test/p.html|https://site.test/p.html|club|unsetunsetunsetunset\n" +
		"post-build|unset|||club|unsetunsetunsetunset\n" +
		"post-publish|unset|https://site.test/p.html|https://site.test/p.html|club|unsetunsetunsetunset\n"
	if got := h.file("env.txt"); got != want {
		t.Errorf("hooks were told\n%s\nwant\n%s", got, want)
	}
}

// A site with no add-on: nothing new is set, and the address is as it
// always was.
func TestHooksWithoutAddon(t *testing.T) {
	h := newHookSite(t, map[string]string{"post-publish": envDump, "post-build": envDump})
	h.draft(t)
	if code, doc := doMap(t, h.ts, "POST", "/api/pages/p/publish", nil, ""); code != 200 {
		t.Fatalf("publish: %d %v", code, doc)
	}
	want := "post-build|unset|||unset|unsetunsetunsetunset\n" +
		"post-publish|unset|https://site.test/p.html|https://site.test/p.html|unset|unsetunsetunsetunset\n"
	if got := h.file("env.txt"); got != want {
		t.Errorf("hooks were told\n%s\nwant\n%s", got, want)
	}
}
