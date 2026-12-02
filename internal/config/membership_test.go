// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/page"
)

const oneLevel = "title: T\nbase_url: https://x.test\naccess:\n  - name: basic\n"

// Membership on: the pages it names, with their defaults, and the
// service's address.
func TestMembershipDefaults(t *testing.T) {
	s, err := Load(writeSite(t, oneLevel+"membership:\n  enabled: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !s.MembershipOn() {
		t.Fatal("membership is off")
	}
	m := s.Membership
	if m.Service != "/membership" || m.Signet != "/account" || m.Signin != "signin" || m.Signout != "signout" ||
		m.Manage != "account" || m.Subscribe != "subscribe" || m.License != "" {
		t.Errorf("membership = %+v", m)
	}
	var roles []string
	for _, p := range s.MemberPages() {
		roles = append(roles, p.Role+"="+p.Slug)
	}
	if got := strings.Join(roles, " "); got != "signin=signin signout=signout manage=account subscribe=subscribe" {
		t.Errorf("MemberPages = %s", got)
	}
	if len(s.Warnings) != 0 {
		t.Errorf("warnings: %q", s.Warnings)
	}
}

func TestMembershipNamedPages(t *testing.T) {
	s, err := Load(writeSite(t, oneLevel+"membership:\n  enabled: true\n  service: /api/members\n"+
		"  signin: join\n  signout: join\n  manage: me\n  subscribe: upgrade\n  license: terms\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s.MemberPageRole("terms") != "license" || s.MemberPageRole("join") != "signin" ||
		s.MemberPageRole("upgrade") != "subscribe" || s.MemberPageRole("hello") != "" {
		t.Errorf("roles: terms %q, join %q, upgrade %q, hello %q", s.MemberPageRole("terms"),
			s.MemberPageRole("join"), s.MemberPageRole("upgrade"), s.MemberPageRole("hello"))
	}
	if s.Membership.Service != "/api/members" || s.SubscribeSlug() != "upgrade" {
		t.Errorf("membership = %+v", s.Membership)
	}
}

// Off, by enabled: false or by leaving enabled out (with a warning):
// the levels are still checked, but nothing of them is built, and the
// hooks are told of none.
func TestMembershipOff(t *testing.T) {
	for name, body := range map[string]string{
		"enabled: false": "membership:\n  enabled: false\n",
		"no enabled":     "membership:\n  subscribe: join\n",
	} {
		s, err := Load(writeSite(t, oneLevel+body))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if s.MembershipOn() || s.MemberPages() != nil || s.SubscribeSlug() != "" {
			t.Errorf("%s: membership is on: %+v", name, s.Membership)
		}
		if s.LevelsEnv() != "" || s.PageURLs("p", []string{"basic"}) != nil {
			t.Errorf("%s: levels %q, urls %q", name, s.LevelsEnv(), s.PageURLs("p", []string{"basic"}))
		}
		if got := s.PageURLs("p", nil); len(got) != 1 || got[0] != "https://x.test/p.html" {
			t.Errorf("%s: a public page's address: %q", name, got)
		}
		warned := strings.Contains(strings.Join(s.Warnings, "\n"), "enabled is not given")
		if warned != (name == "no enabled") {
			t.Errorf("%s: warnings %q", name, s.Warnings)
		}
	}
	// No levels and no membership: as before 0.26.0.
	s, err := Load(writeSite(t, "title: T\nbase_url: https://x.test\n"))
	if err != nil || s.MembershipOn() {
		t.Errorf("a plain site: on %v, err %v", s.MembershipOn(), err)
	}
}

func TestMembershipPaid(t *testing.T) {
	s, err := Load(writeSite(t, "title: T\nbase_url: https://x.test\naccess:\n  - name: free\n"+
		"  - name: gold\n    paid: yes\n  - name: silver\n    paid: true\nmembership:\n  enabled: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s.Access[0].Paid || !s.Access[1].Paid || !s.Access[2].Paid {
		t.Errorf("paid: %+v", s.Access)
	}
}

func TestMembershipErrors(t *testing.T) {
	const head = "title: T\nbase_url: https://x.test\n"
	cases := map[string]struct{ yaml, want string }{
		"levels, no section": {
			oneLevel[len(head):], "need a membership section"},
		"on, no levels": {
			"membership:\n  enabled: true\n", "declares no levels"},
		"bad slug": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  manage: My Account\n", `manage: "My Account" is not a page slug`},
		"bad license": {
			oneLevel[len(head):] + "membership:\n  enabled: false\n  license: ../terms\n", "license"},
		"service not a path": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  service: https://m.example.com/api\n", "path on the site's host"},
		"service on another host": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  service: //m.example.com/api\n", "path on the site's host"},
		"service with dots": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  service: /a/../b\n", "lowercase letters"},
		"service in the members' directory": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  service: /members/api\n", "the members' directory"},
		"service in another members' directory": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  dir: club\n  service: /club/api\n", "the members' directory"},
		"dir not a name": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  dir: a/b\n", "one directory name"},
		"dir the builder's": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  dir: tags\n", "builder's own"},
		"service in assets": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  service: /assets\n", "builder writes"},
		"signet not a path": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  signet: https://login.example.com\n", "signet: \"https://login.example.com\" must be a path"},
		"signet is the service": {
			oneLevel[len(head):] + "membership:\n  enabled: true\n  signet: /membership/\n", "both /membership"},
		"old subscribe": {
			oneLevel[len(head):] + "subscribe: join\nmembership:\n  enabled: true\n", "membership: subscribe: join"},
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

func TestMembershipAddons(t *testing.T) {
	s, err := Load(writeSite(t, oneLevel+"membership:\n  enabled: true\n  addons:\n"+
		"    - name: comments\n      label: Comments\n      settings: /scholia/api/settings\n"+
		"    - name: forum\n      settings: /forum/me\n"))
	if err != nil {
		t.Fatal(err)
	}
	a := s.Membership.Addons
	if len(a) != 2 || a[0].Label != "Comments" || a[1].Label != "forum" || a[1].Settings != "/forum/me" {
		t.Errorf("addons = %+v", a)
	}
	const head = "title: T\nbase_url: https://x.test\naccess:\n  - name: basic\nmembership:\n  enabled: true\n  addons:\n"
	for name, c := range map[string]struct{ yaml, want string }{
		"bad name":     {"    - name: Comments\n      settings: /c\n", "not a name"},
		"twice":        {"    - name: c\n      settings: /c\n    - name: c\n      settings: /d\n", "named twice"},
		"no settings":  {"    - name: c\n", "settings"},
		"another host": {"    - name: c\n      settings: https://c.example.com/s\n", "path on the site's host"},
		"in members":   {"    - name: c\n      settings: /members/s\n", "the members' directory"},
	} {
		if _, err := Load(writeSite(t, head+c.yaml)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// membership: register: true when not given; false changes the sign-in
// page's words.
func TestMembershipRegister(t *testing.T) {
	for body, want := range map[string]bool{
		"":                    true,
		"  register: true\n":  true,
		"  register: false\n": false,
	} {
		s, err := Load(writeSite(t, oneLevel+"membership:\n  enabled: true\n"+body))
		if err != nil {
			t.Fatalf("%q: %v", body, err)
		}
		if s.Membership.RegisterOn() != want {
			t.Errorf("%q: RegisterOn = %v", body, !want)
		}
		in, _ := s.BuiltinPage("signin")
		if strings.Contains(in.Body, "Create an account") != want {
			t.Errorf("%q: the sign-in words: %q", body, in.Body)
		}
	}
	var none *Membership
	if !none.RegisterOn() {
		t.Error("no section: RegisterOn is false")
	}
}

// Every role but the license has words of scribe's own.
func TestMembershipBuiltinPages(t *testing.T) {
	s, err := Load(writeSite(t, oneLevel+"membership:\n  enabled: true\n  license: terms\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range s.MemberPages() {
		w, ok := s.BuiltinPage(p.Role)
		if ok != p.CanBeBuiltin() || ok != (p.Role != "license") {
			t.Errorf("%s: BuiltinPage %v, CanBeBuiltin %v", p.Role, ok, p.CanBeBuiltin())
		}
		if ok && (w.Title == "" || w.Description == "" || w.Body == "") {
			t.Errorf("%s: %+v", p.Role, w)
		}
		if p.Builtin {
			t.Errorf("%s: MemberPages set Builtin", p.Role)
		}
	}
}

// The built-in words are those of examples/membership/pages, the pages a
// site copies to change them (the sign-in page's with register on).
func TestMembershipBuiltinPagesAreTheExamples(t *testing.T) {
	s, err := Load(writeSite(t, oneLevel+"membership:\n  enabled: true\n"))
	if err != nil {
		t.Fatal(err)
	}
	words := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for role, file := range map[string]string{"signin": "signin", "signout": "signout", "manage": "account", "subscribe": "subscribe"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "examples", "membership", "pages", file+".md"))
		if err != nil {
			t.Fatal(err)
		}
		p, err := page.Parse(file, raw)
		if err != nil {
			t.Fatal(err)
		}
		w, _ := s.BuiltinPage(role)
		if p.Frontmatter.Title != w.Title || p.Frontmatter.Description != w.Description || words(p.Body) != words(w.Body) {
			t.Errorf("%s: the example %q / %q / %q, built in %q / %q / %q", role,
				p.Frontmatter.Title, p.Frontmatter.Description, words(p.Body), w.Title, w.Description, words(w.Body))
		}
	}
}

// membership: mail: types: the page types whose first publish is
// mailed; none given, nothing is.
func TestMembershipMailTypes(t *testing.T) {
	s, err := Load(writeSite(t, oneLevel+"membership:\n  enabled: true\n  mail:\n    types: [page, brief]\n"))
	if err != nil {
		t.Fatal(err)
	}
	for typ, want := range map[string]bool{"page": true, "": true, "brief": true, "static": false} {
		if got := s.MailsType(typ); got != want {
			t.Errorf("MailsType(%q) = %v", typ, got)
		}
	}
	for name, yaml := range map[string]string{
		"no mail section": "membership:\n  enabled: true\n",
		"no types":        "membership:\n  enabled: true\n  mail: {}\n",
		"empty types":     "membership:\n  enabled: true\n  mail:\n    types: []\n",
		"membership off":  "membership:\n  enabled: false\n  mail:\n    types: [page]\n",
	} {
		s, err := Load(writeSite(t, oneLevel+yaml))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if s.MailsType("page") {
			t.Errorf("%s: a page is mailed", name)
		}
	}
	for name, c := range map[string]struct{ yaml, want string }{
		"a label":   {"    types: [My Posts]\n", "is not a page type name"},
		"twice":     {"    types: [page, page]\n", "named twice"},
		"a mapping": {"    types: {page: yes}\n", "cannot unmarshal"},
	} {
		_, err := Load(writeSite(t, oneLevel+"membership:\n  enabled: true\n  mail:\n"+c.yaml))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}
