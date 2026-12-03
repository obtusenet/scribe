// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Package members is the member service, scribe-members(8): who is a
// member of the site, at which level, and what they have agreed to and
// asked for.  Signet authenticates; this decides access, from its own
// SQLite database, tied to signet by the account's email address
// (scribe-membership(7)).
package members

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/obtusenet/scribe/internal/config"
	"github.com/obtusenet/scribe/internal/serve"
)

// DefaultConfig is where scribe-members reads its configuration.
const DefaultConfig = "/etc/scribe/members.yaml"

// Config is scribe-members' configuration file.
type Config struct {
	// Listen is the address: host:port for HTTP, or a path starting
	// with / for a FastCGI Unix socket (as scribe serve's listen).
	Listen string `yaml:"listen"`
	// Content is the site's content repository: site.yaml (the levels,
	// the membership section) and the license page are read from it.
	Content string `yaml:"content"`
	// Out is the built site, for serving the levels' directories (the
	// file mode, for a web server that cannot ask).  Empty: site.yaml's
	// output_dir.
	Out string `yaml:"out,omitempty"`
	// Database is the SQLite file of the members.
	Database string `yaml:"database"`
	// Signet is the members' signet, which says who a session is.
	Signet Signet `yaml:"signet"`
	// Mail is how mail on publish is sent (scribe-members mail-publish).
	Mail Mail `yaml:"mail,omitempty"`
	// Admin is the editors' signet, for the members' administration
	// panel.  Not given: there is no panel.
	Admin *Admin `yaml:"admin,omitempty"`
}

// Admin is how the administration panel knows its users: the editors'
// signet, whose session must carry the claim members: admin.
type Admin struct {
	Signet `yaml:",inline"`
	// Login is the editors' signet's sign-in page, on the panel's host
	// (its base_path and /login), where an administrator who is not
	// signed in is sent.
	Login string `yaml:"login"`
	// AppsBar is the editor's apps bar script (scribe-serve(8), APPS),
	// a path on this host, like /editor/apps/bar.js: the panel's page
	// loads it.  Not given: no bar.
	AppsBar string `yaml:"apps_bar,omitempty"`
}

// Signet is how the members' signet is asked about a session.  Not the
// editors' signet: every account of that one may use the editor.
type Signet struct {
	// ValidateURL is the members' signet's /api/v1/validate, under its
	// base_path.
	ValidateURL string `yaml:"validate_url"`
	// APIKeyFile holds the key "signet client-add" printed for
	// scribe-members; a file others can read is refused.
	APIKeyFile string `yaml:"api_key_file"`
	// Cookie is the members' signet's cookie_name.
	Cookie string `yaml:"cookie"`
	// Timeout is how long to wait for signet; 5s when not given.
	Timeout time.Duration `yaml:"timeout,omitempty"`
	// Cache is how long signet's word that a session is good is
	// trusted; one minute when not given.  Who a member is and their
	// level are read from the database on every request, so only a
	// sign-out waits for it.
	Cache *time.Duration `yaml:"cache,omitempty"`
	// VerifyTLS: whether an https validate_url's certificate is
	// checked.  Yes when not given.
	VerifyTLS *config.YesNo `yaml:"verify_tls,omitempty"`
}

// LoadConfig reads the configuration file; unknown keys are errors.
// Relative paths in it are taken from the file's directory.
func LoadConfig(path string) (Config, error) {
	var c Config
	b, err := os.ReadFile(path)
	if err != nil {
		return c, fmt.Errorf("scribe-members: %w", err)
	}
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("scribe-members: %s: %w", path, err)
	}
	dir, err := filepath.Abs(filepath.Dir(path))
	if err != nil {
		return c, fmt.Errorf("scribe-members: %w", err)
	}
	paths := []*string{&c.Content, &c.Out, &c.Database, &c.Signet.APIKeyFile, &c.Mail.Sendmail}
	if c.Admin != nil {
		paths = append(paths, &c.Admin.APIKeyFile)
	}
	if c.Mail.Mailgun != nil {
		paths = append(paths, &c.Mail.Mailgun.APIKeyFile)
	}
	for _, p := range paths {
		if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(dir, *p)
		}
	}
	if err := c.validate(); err != nil {
		return c, fmt.Errorf("scribe-members: %s: %w", path, err)
	}
	return c, nil
}

func (c *Config) validate() error {
	switch {
	case c.Listen == "":
		return errors.New("listen is required")
	case c.Content == "":
		return errors.New("content is required")
	case c.Database == "":
		return errors.New("database is required")
	case c.Signet.ValidateURL == "":
		return errors.New("signet.validate_url is required")
	case c.Signet.APIKeyFile == "":
		return errors.New("signet.api_key_file is required: register scribe-members with signet client-add")
	case c.Signet.Cookie == "":
		return errors.New("signet.cookie is required: the members' signet's cookie_name")
	}
	if !serve.IsUnixSocket(c.Listen) {
		if err := serve.ValidateTCPAddress(c.Listen); err != nil {
			return fmt.Errorf("listen: %w", err)
		}
	}
	if c.Signet.Cache != nil && *c.Signet.Cache < 0 {
		return errors.New("signet.cache cannot be negative")
	}
	if err := c.Mail.check(); err != nil {
		return err
	}
	if a := c.Admin; a != nil {
		switch {
		case a.ValidateURL == "":
			return errors.New("admin.validate_url is required: the editors' signet's /api/v1/validate")
		case a.APIKeyFile == "":
			return errors.New("admin.api_key_file is required: register scribe-members with the editors' signet too")
		case a.Cookie == "":
			return errors.New("admin.cookie is required: the editors' signet's cookie_name")
		case a.Cookie == c.Signet.Cookie:
			return errors.New("admin.cookie and signet.cookie are the same: the editors' and the members' signets need cookies of their own")
		case !strings.HasPrefix(a.Login, "/") || strings.HasPrefix(a.Login, "//"):
			return errors.New("admin.login is required: the editors' signet's /login, a path on this host")
		case a.ValidateURL == c.Signet.ValidateURL:
			return errors.New("admin.validate_url is the members' signet: the panel's users are the editors")
		case a.AppsBar != "" && (!strings.HasPrefix(a.AppsBar, "/") || strings.HasPrefix(a.AppsBar, "//") ||
			!strings.HasSuffix(a.AppsBar, "/apps/bar.js") || strings.ContainsAny(a.AppsBar, "\"'<>&? \t\r\n\\")):
			return errors.New("admin.apps_bar: the editor's apps bar, a path on this host ending in /apps/bar.js, like /editor/apps/bar.js")
		}
		if a.Cache != nil && *a.Cache < 0 {
			return errors.New("admin.cache cannot be negative")
		}
	}
	return nil
}

// APIKey reads the key of scribe-members' signet client, refusing a file
// that others can read.
func (s Signet) APIKey() (string, error) {
	key, err := config.Auth{APIKeyFile: s.APIKeyFile}.APIKey()
	if err != nil {
		// The same rule as scribe's, under this file's name for the key.
		return "", errors.New(strings.Replace(err.Error(), "config: auth.api_key_file", "signet.api_key_file", 1))
	}
	return key, nil
}

// CacheFor is how long a good answer from signet is trusted.
func (s Signet) CacheFor() time.Duration {
	if s.Cache == nil {
		return time.Minute
	}
	return *s.Cache
}

// VerifiesTLS reports whether an https signet's certificate is checked.
func (s Signet) VerifiesTLS() bool {
	return s.VerifyTLS == nil || bool(*s.VerifyTLS)
}
