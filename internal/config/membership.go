// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"errors"
	"fmt"
	"strings"

	"github.com/obtusenet/scribe/internal/page"
)

// Membership is site.yaml's membership section (scribe-membership(7)):
// the switch for the site's members, where the pages' script finds the
// member service, and the pages a member is sent to.  Its pages are
// named by slug.  With membership on, the builder writes signin,
// signout, manage and subscribe whether or not the site has a page of
// that slug: a published one gives the words, else they are scribe's
// own (BuiltinPage).  The license page has no words of scribe's: it
// must be a page of the site.
type Membership struct {
	// Enabled is the switch.  Off (or not given): the member service is
	// off, the pages for members are not built at all, and no mail goes
	// out on publish.  A pointer, so a section without it can be warned
	// of: it reads as off.
	Enabled *bool `yaml:"enabled,omitempty" json:"-"`
	// Service is the address, a path on the site's host, where the
	// pages' script finds the member service.  DefaultService when not
	// given.
	Service string `yaml:"service,omitempty" json:"service"`
	// Dir is the directory every page for members is written into, one
	// path segment: /<dir>/<slug>.html, whatever the page's levels.
	// DefaultMembersDir when not given.
	Dir string `yaml:"dir,omitempty" json:"dir"`
	// Signet is where the members' signet is on the site's host (its
	// base_path): the pages send a reader to <signet>/login,
	// <signet>/register and <signet>/account, and sign out at
	// <signet>/logout.  DefaultSignet when not given.
	Signet string `yaml:"signet,omitempty" json:"signet"`
	// Signin is the page that signs a member in, or lets a new reader
	// create an account.
	Signin string `yaml:"signin,omitempty" json:"signin"`
	// Signout is the page that signs a member out.
	Signout string `yaml:"signout,omitempty" json:"signout"`
	// Manage is the member's own page: their level, mail, and the
	// add-ons' settings.
	Manage string `yaml:"manage,omitempty" json:"manage"`
	// Subscribe is the page a reader without a page's level is sent to
	// by the web server.
	Subscribe string `yaml:"subscribe,omitempty" json:"subscribe"`
	// Register says whether readers may create their own account in
	// the members' signet (its self_registration), so the pages offer
	// it: true when not given.  Becoming a member, for an account that
	// exists, is open either way.  A pointer, for the default.
	Register *bool `yaml:"register,omitempty" json:"register"`
	// License is the agreement a member accepts, each time it changes.
	// Empty: there is none.
	License string `yaml:"license,omitempty" json:"license,omitempty"`
	// Addons are the add-ons (comments, ...) whose settings the member's
	// manage page shows, a section each, in this order.
	Addons []Addon `yaml:"addons,omitempty" json:"addons,omitempty"`
	// Mail is which pages are mailed to the members when first
	// published; nil, or no types: none.
	Mail *MembershipMail `yaml:"mail,omitempty" json:"mail,omitempty"`
}

// MembershipMail says which pages the members are mailed about
// (scribe-membership(7), MAIL).
type MembershipMail struct {
	// Types are the theme's page type names (not their labels) whose
	// first publish is mailed; a page with the flag nomail is not.
	// None: nothing is mailed.
	Types []string `yaml:"types,omitempty" json:"types"`
}

// NoMailFlag is the flag that keeps a page of a mailed type from being
// mailed.
const NoMailFlag = "nomail"

// MailsType reports whether the first publish of a page of type typ
// ("" is page) is mailed to the members.
func (s Site) MailsType(typ string) bool {
	if !s.MembershipOn() || s.Membership.Mail == nil {
		return false
	}
	if typ == "" {
		typ = "page"
	}
	for _, t := range s.Membership.Mail.Types {
		if t == typ {
			return true
		}
	}
	return false
}

// Addon is an add-on whose settings a member manages on the manage
// page (scribe-membership(7), ADD-ONS).
type Addon struct {
	// Name is the add-on's: lowercase letters, digits and dashes.  Its
	// tables in the member database are named <name>_...
	Name string `yaml:"name" json:"name"`
	// Label is the section's heading; the name when not given.
	Label string `yaml:"label,omitempty" json:"label"`
	// Settings is where the add-on answers the member's settings, a
	// path on the site's host (GET to read, POST to change).
	Settings string `yaml:"settings" json:"settings"`
}

// The pages membership names when site.yaml does not.
const (
	DefaultService = "/membership"
	// DefaultMembersDir is the members' directory.
	DefaultMembersDir = "members"
	DefaultSignet     = "/account"
	DefaultSignin     = "signin"
	DefaultSignout    = "signout"
	DefaultManage     = "account"
	// DefaultSubscribe is the subscribe page's slug.
	DefaultSubscribe = "subscribe"
)

// MembershipOn reports whether the site has members: a membership
// section with enabled: true.
func (s Site) MembershipOn() bool {
	return s.Membership != nil && s.Membership.Enabled != nil && *s.Membership.Enabled
}

// RegisterOn reports whether readers may create their own account in
// the members' signet (membership: register, true when not given).
func (m *Membership) RegisterOn() bool {
	return m == nil || m.Register == nil || *m.Register
}

// MemberPage is a page the membership section names, and what it is
// for.
type MemberPage struct {
	Role string `json:"role"` // the key of site.yaml: signin, signout, manage, subscribe, license
	Slug string `json:"slug"`
	// Builtin is true when the site has no published page of the slug,
	// so the words are scribe's own.  Set by the caller, which knows
	// the pages; MemberPages leaves it false.
	Builtin bool `json:"builtin"`
}

// CanBeBuiltin reports whether scribe has words of its own for the
// page: every role but the license, whose words are the agreement.
func (p MemberPage) CanBeBuiltin() bool { return p.Role != "license" }

// MemberPages answers the pages membership names, license last and only
// when given; nil when membership is off.
func (s Site) MemberPages() []MemberPage {
	if !s.MembershipOn() {
		return nil
	}
	m := s.Membership
	out := []MemberPage{
		{Role: "signin", Slug: m.Signin}, {Role: "signout", Slug: m.Signout},
		{Role: "manage", Slug: m.Manage}, {Role: "subscribe", Slug: m.Subscribe},
	}
	if m.License != "" {
		out = append(out, MemberPage{Role: "license", Slug: m.License})
	}
	return out
}

// MemberPageRole answers what the page of that slug is for, when
// membership is on and names it ("" otherwise).  A page may be named
// twice (one page to sign in and out); the first role is answered.
func (s Site) MemberPageRole(slug string) string {
	for _, p := range s.MemberPages() {
		if p.Slug == slug {
			return p.Role
		}
	}
	return ""
}

// checkMembership validates the membership section and fills its
// defaults.  Called by Load after checkAccess, so the levels are known.
func (s *Site) checkMembership() error {
	if s.OldSubscribe != "" {
		return errors.New("subscribe: moved into the membership section in scribe 0.26.0: write it as membership: subscribe: " +
			s.OldSubscribe + " (scribe-membership(7))")
	}
	if s.Membership == nil {
		if len(s.Access) > 0 {
			return errors.New("access: the levels need a membership section: membership: enabled: true to build the pages for members, or enabled: false to leave them off the site (scribe-membership(7))")
		}
		return nil
	}
	m := s.Membership
	if m.Enabled == nil {
		s.Warnings = append(s.Warnings, "site.yaml: membership: enabled is not given, so membership is off: the pages for members are not built")
	}
	for _, f := range []struct {
		key  string
		v    *string
		def  string
		need bool
	}{
		{"signin", &m.Signin, DefaultSignin, true},
		{"signout", &m.Signout, DefaultSignout, true},
		{"manage", &m.Manage, DefaultManage, true},
		{"subscribe", &m.Subscribe, DefaultSubscribe, true},
		{"license", &m.License, "", false},
	} {
		if *f.v == "" {
			*f.v = f.def
		}
		if *f.v != "" && !page.ValidSlug(*f.v) {
			return fmt.Errorf("membership: %s: %q is not a page slug", f.key, *f.v)
		}
	}
	if m.Dir == "" {
		m.Dir = DefaultMembersDir
	}
	switch {
	case !page.ValidSlug(m.Dir):
		return fmt.Errorf("membership: dir: %q must be one directory name: lowercase letters, digits and dashes", m.Dir)
	case reservedDirs[m.Dir]:
		return fmt.Errorf("membership: dir: %q is the builder's own", m.Dir)
	}
	if m.Service == "" {
		m.Service = DefaultService
	}
	if err := s.checkService(m.Service); err != nil {
		return fmt.Errorf("membership: service: %w", err)
	}
	if m.Signet == "" {
		m.Signet = DefaultSignet
	}
	if err := s.checkService(m.Signet); err != nil {
		return fmt.Errorf("membership: signet: %w", err)
	}
	if strings.Trim(m.Signet, "/") == strings.Trim(m.Service, "/") {
		return fmt.Errorf("membership: signet and service are both %s", m.Service)
	}
	if mm := m.Mail; mm != nil {
		named := map[string]bool{}
		for _, t := range mm.Types {
			switch {
			case !page.ValidSlug(t):
				return fmt.Errorf("membership: mail: types: %q is not a page type name: lowercase letters, digits and dashes", t)
			case named[t]:
				return fmt.Errorf("membership: mail: types: %q is named twice", t)
			}
			named[t] = true
		}
	}
	seen := map[string]bool{}
	for i := range m.Addons {
		a := &m.Addons[i]
		switch {
		case !page.ValidSlug(a.Name):
			return fmt.Errorf("membership: addons: %q is not a name: lowercase letters, digits and dashes", a.Name)
		case seen[a.Name]:
			return fmt.Errorf("membership: addons: %q is named twice", a.Name)
		}
		seen[a.Name] = true
		if a.Label == "" {
			a.Label = a.Name
		}
		if err := s.checkService(a.Settings); err != nil {
			return fmt.Errorf("membership: addons: %s: settings: %w", a.Name, err)
		}
	}
	if s.MembershipOn() && len(s.Access) == 0 {
		return errors.New("membership: enabled, but access declares no levels: a member has one (scribe-membership(7))")
	}
	return nil
}

// checkService checks the address of the service or of signet: a path
// on the site's own host, so the member's cookie goes with the
// script's requests, whose first directory is not one the builder
// writes (the members' directory among them).
func (s Site) checkService(p string) error {
	if !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return fmt.Errorf("%q must be a path on the site's host, starting with /", p)
	}
	for _, seg := range strings.Split(strings.Trim(p, "/"), "/") {
		if !page.ValidSlug(seg) {
			return fmt.Errorf("%q: each part of the path is lowercase letters, digits and dashes", p)
		}
	}
	first, _, _ := strings.Cut(strings.Trim(p, "/"), "/")
	if reservedDirs[first] {
		return fmt.Errorf("%q is under /%s/, which the builder writes", p, first)
	}
	if m := s.Membership; m != nil && m.Dir == first {
		return fmt.Errorf("%q is under /%s/, the members' directory (membership: dir)", p, first)
	}
	return nil
}

// MembershipEnv is what a hook is told of membership (scribe-hooks(8),
// SCRIBE_MEMBERSHIP): "on", "off", or "" for a site without the
// section.
func (s Site) MembershipEnv() string {
	switch {
	case s.Membership == nil:
		return ""
	case s.MembershipOn():
		return "on"
	}
	return "off"
}

// SubscribeSlug answers the subscribe page's slug when membership is on,
// else "".
func (s Site) SubscribeSlug() string {
	if !s.MembershipOn() {
		return ""
	}
	return s.Membership.Subscribe
}
