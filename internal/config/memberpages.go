// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

// The membership pages' own words, for a site with no page of the slug
// (scribe-membership(7), THE PAGES).  The same words as
// examples/membership/pages, which are the pages to copy when a site
// wants its own.  English: a site in another language writes its pages.

// BuiltinText is a membership page's title, description and Markdown
// body.
type BuiltinText struct {
	Title       string
	Description string
	Body        string
}

// BuiltinPage answers scribe's words for the page of role (signin,
// signout, manage, subscribe), and false for any other role: the
// license has none.  The sign-in page's words follow
// membership: register.
func (s Site) BuiltinPage(role string) (BuiltinText, bool) {
	switch role {
	case "signin":
		t := BuiltinText{
			Title:       "Sign in",
			Description: "Sign in as a member, or become one.",
			Body:        "Members sign in with the email address and password of their account.\n\n",
		}
		if s.Membership.RegisterOn() {
			t.Body += "New here? Create an account first: the site mails you a link to finish it. Then sign in, and come back to this page to choose your membership.\n"
		} else {
			t.Body += "Accounts are made by the site's administrator: ask for one. Then sign in, and come back to this page to choose your membership.\n"
		}
		return t, true
	case "signout":
		return BuiltinText{
			Title:       "Sign out",
			Description: "Sign out of your membership on this device.",
			Body:        "Signing out ends your session on this device. Your membership stays as it is.\n",
		}, true
	case "manage":
		return BuiltinText{
			Title:       "Your account",
			Description: "Your membership, your mail, and leaving.",
			Body:        "Your membership: your level, the mail you get from the site, and how to leave.\n",
		}, true
	case "subscribe":
		return BuiltinText{
			Title:       "Members only",
			Description: "Why a page did not open, and how to become a member.",
			Body:        "Some pages of this site are for members, and some for members of a particular level. Here is why the page you asked for did not open, and what to do.\n",
		}, true
	}
	return BuiltinText{}, false
}
