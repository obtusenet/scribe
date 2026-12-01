// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package members

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime"
	"net/mail"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"github.com/obtusenet/scribe/internal/config"
)

// Mail on publish (scribe-membership(7)): when membership is on, only
// members get mail about a new page, those who turned it on, and only
// about a page they can read.  Each gets a message of their own, with
// an unsubscribe link that needs no sign-in and the one-click headers
// of RFC 8058, handed to the system's sendmail(8).

// Mail is how scribe-members sends mail.
type Mail struct {
	// From is the sender, an address or "Name <address>".  Required to
	// send.
	From string `yaml:"from,omitempty"`
	// Sendmail is the mail system's sendmail program; /usr/sbin/sendmail
	// when not given.
	Sendmail string `yaml:"sendmail,omitempty"`
}

// SendmailPath is the sendmail program to run.
func (m Mail) SendmailPath() string {
	if m.Sendmail == "" {
		return "/usr/sbin/sendmail"
	}
	return m.Sendmail
}

// Published is what the mail says of a page: its title, description
// and address, and the levels it reaches (none: a public page).
type Published struct {
	Slug        string
	Title       string
	Description string
	URL         string
	Reach       []string
}

// UnsubscribeURL is the link in a member's mail that turns it off.
func UnsubscribeURL(site config.Site, key string) string {
	return site.BaseURL + strings.TrimRight(site.Membership.Service, "/") + "/unsubscribe?key=" + url.QueryEscape(key)
}

// oneLine refuses a header value that would start another header.
func oneLine(name, v string) error {
	if strings.ContainsAny(v, "\r\n") {
		return fmt.Errorf("members: the mail's %s has a line break", name)
	}
	return nil
}

// Compose writes the message to one member about a page.
func Compose(site config.Site, from string, m Member, p Published, now time.Time) ([]byte, error) {
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return nil, fmt.Errorf("members: mail.from %q: %w", from, err)
	}
	to, err := mail.ParseAddress(m.Email)
	if err != nil {
		return nil, fmt.Errorf("members: %q: %w", m.Email, err)
	}
	if m.Name != "" {
		to.Name = m.Name
	}
	title := p.Title
	if title == "" {
		title = p.Slug
	}
	unsub := UnsubscribeURL(site, m.UnsubscribeKey)
	for name, v := range map[string]string{"title": title, "address": p.URL, "unsubscribe link": unsub} {
		if err := oneLine(name, v); err != nil {
			return nil, err
		}
	}
	var b bytes.Buffer
	h := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	h("From", sender.String())
	h("To", to.String())
	h("Subject", mime.QEncoding.Encode("utf-8", title))
	h("Date", now.Format(time.RFC1123Z))
	h("MIME-Version", "1.0")
	h("Content-Type", "text/plain; charset=utf-8")
	h("Content-Transfer-Encoding", "8bit")
	// RFC 8058: a mail program may offer one-click unsubscribing, which
	// posts List-Unsubscribe=One-Click to this link.
	h("List-Unsubscribe", "<"+unsub+">")
	h("List-Unsubscribe-Post", "List-Unsubscribe=One-Click")
	h("Auto-Submitted", "auto-generated")
	b.WriteString("\r\n")
	body := &strings.Builder{}
	if m.Name != "" {
		fmt.Fprintf(body, "Hello %s,\n\n", m.Name)
	}
	fmt.Fprintf(body, "%s has published:\n\n%s\n", site.Title, title)
	if p.Description != "" {
		fmt.Fprintf(body, "\n%s\n", p.Description)
	}
	if p.URL != "" {
		fmt.Fprintf(body, "\n%s\n", p.URL)
	}
	fmt.Fprintf(body, "\n-- \nYou get this mail as a member of %s. To stop it:\n%s\n", site.Title, unsub)
	b.WriteString(strings.ReplaceAll(body.String(), "\n", "\r\n"))
	return b.Bytes(), nil
}

// Send hands a message to sendmail for one recipient.
func Send(ctx context.Context, sendmail, from, to string, msg []byte) error {
	sender, err := mail.ParseAddress(from)
	if err != nil {
		return fmt.Errorf("members: mail.from %q: %w", from, err)
	}
	// -i: a line of a single dot does not end the message; -f: the
	// envelope sender, where bounces go; "--" before the recipient.
	cmd := exec.CommandContext(ctx, sendmail, "-i", "-f", sender.Address, "--", to)
	cmd.Stdin = bytes.NewReader(msg)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("members: %s to %s: %v: %s", sendmail, to, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// MailPublished mails the members who should hear of a page: of every
// level when it is public, else of the levels it reaches.  It answers
// how many were mailed, and the failures; one that fails does not stop
// the others.
func MailPublished(ctx context.Context, store *Store, contentDir string, site config.Site, m Mail, p Published, now time.Time) (int, []error) {
	if !site.MembershipOn() {
		return 0, nil
	}
	if m.From == "" {
		return 0, []error{errors.New("members: mail.from is not set in the configuration: nobody mailed")}
	}
	license := ""
	if site.Membership.License != "" {
		v, err := LicenseVersion(contentDir, site)
		if err != nil {
			return 0, []error{fmt.Errorf("members: the license page: %w", err)}
		}
		license = v
	}
	var levels []string
	if len(p.Reach) > 0 {
		levels = p.Reach
	}
	list, err := store.Recipients(ctx, levels, license)
	if err != nil {
		return 0, []error{err}
	}
	sent := 0
	var errs []error
	for _, r := range list {
		msg, err := Compose(site, m.From, r, p, now)
		if err == nil {
			err = Send(ctx, m.SendmailPath(), m.From, r.Email, msg)
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		sent++
	}
	return sent, errs
}
