// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/obtusenet/scribe/internal/serve"
)

// Server is the configuration of the serve process (scribe.yaml).
//
// The site configuration lives in site.yaml and describes the site: its
// title, its address, its navigation.  This one describes the server:
// where it listens, and who it trusts.  The two are kept apart because
// they change for different reasons and are read by different
// programs.
//
// The command line flags override what is in here, so a file holds the
// usual settings and a flag can still change one of them for a run.
type Server struct {
	// Listen is the address to serve on.  It is the only address
	// setting, and its shape decides the protocol: a host and a port
	// (127.0.0.1:8080) answers HTTP, and a path that starts with a
	// slash (/var/run/scribe/fcgi.sock) is a Unix socket answering
	// FastCGI.  Keep a TCP address on the loopback: the proxy in
	// front authenticates the users.
	Listen string `yaml:"listen"`
	// BasePath is the URL path prefix the editor is served under, like
	// "/scribe".  Empty means the root.  It is a URL path, not a
	// filesystem path, and it has to start with a slash.  The editor's
	// own asset links and its API calls follow it, so a proxy can mount
	// the whole editor under a prefix.
	BasePath string `yaml:"base_path,omitempty"`
	// Content is the content repository directory.
	Content string `yaml:"content"`
	// Out is where the site is built.  Empty means the output_dir in
	// site.yaml.
	Out string `yaml:"out,omitempty"`
	// DevUser makes every request this user.  DEVELOPMENT ONLY.
	DevUser string `yaml:"dev_user,omitempty"`
	// Auth is how the server decides who a request is from.
	Auth Auth `yaml:"auth,omitempty"`
	// Search is the editor's page search.
	Search Search `yaml:"search,omitempty"`
	// Hooks is how the hooks of the content repository are run.
	Hooks Hooks `yaml:"hooks,omitempty"`
	// Apps is the apps bar's drop-in directory (scribe-serve(8),
	// APPS): one file per app.  DefaultAppsDir when not given; a
	// directory that is not there has no apps.
	Apps string `yaml:"apps,omitempty"`
}

// DefaultAppsDir is where the apps bar's drop-ins are.
const DefaultAppsDir = "/etc/scribe/apps.d"

// Hooks is how the hooks are run (scribe-hooks(8)).
type Hooks struct {
	// PreTimeout is how long a pre-* hook may run before it is killed,
	// which refuses the operation.  The user is waiting on it.  The
	// default is a minute.
	PreTimeout time.Duration `yaml:"pre_timeout,omitempty"`
}

// Auth is the authentication configuration.
type Auth struct {
	// Redirect is where a request with no identity is sent.  Empty
	// means such a request is refused with 401.
	Redirect string `yaml:"redirect,omitempty"`
	// Cookie is the name of the session cookie the client sends.
	Cookie string `yaml:"cookie,omitempty"`
	// ValidateURL is signet's validation API, which says whether a
	// session is still good: <signet>/api/v1/validate, with signet's
	// base_path when it has one.  When it is set, the cookie is checked
	// against it.
	ValidateURL string `yaml:"validate_url,omitempty"`
	// APIKeyFile holds the API key of scribe's registered client, as
	// "signet client-add" printed it.  It is a file, not a setting,
	// because this file is commonly world-readable and the key is a
	// secret; a key file that others can read is refused.
	APIKeyFile string `yaml:"api_key_file,omitempty"`
	// ValidateTimeout is how long to wait for the answer.  The default
	// is five seconds.
	ValidateTimeout time.Duration `yaml:"validate_timeout,omitempty"`
	// Cache is how long a successful validation is trusted before the
	// backend is asked again.  The default is one minute; 0s asks the
	// backend on every request.
	Cache time.Duration `yaml:"cache,omitempty"`
	// Logout is where the editor posts to sign out: signet's /logout,
	// under signet's base_path when it has one.  It is a path on the
	// editor's own host, because signet refuses a cross-origin POST.
	// The default is /logout.
	Logout string `yaml:"logout,omitempty"`
	// Account is signet's account page, which the user's name in the
	// editor links to: /account, under signet's base_path when it has
	// one.  A path on the editor's own host, like Logout.  The link is
	// offered only when sessions are checked with signet.
	Account string `yaml:"account,omitempty"`
	// VerifyTLS decides whether the certificate of an https
	// validate_url is checked.  The default is yes.  Set to no, any
	// certificate is accepted, so a backend with a self-signed one
	// can still be asked about sessions.  It says nothing when the
	// backend is plain http, where there is no TLS at all.
	VerifyTLS *YesNo `yaml:"verify_tls,omitempty"`
}

// VerifiesTLS reports whether the certificate of an https backend is
// checked.  A key that is not written means yes.
func (a Auth) VerifiesTLS() bool {
	return a.VerifyTLS == nil || bool(*a.VerifyTLS)
}

// YesNo is a switch that the file writes in words: yes or no, with
// true and false accepted too.  A plain bool would read only the
// latter, and the settings that speak about trust are asked about in
// yes/no terms, so both are taken.
type YesNo bool

// UnmarshalYAML reads the word.  The value stays nil when the key is
// not written, which is how the default is told apart from a choice.
func (y *YesNo) UnmarshalYAML(value *yaml.Node) error {
	var word string
	if err := value.Decode(&word); err == nil {
		switch strings.ToLower(word) {
		case "yes", "on", "true":
			*y = true
			return nil
		case "no", "off", "false":
			*y = false
			return nil
		}
		return fmt.Errorf("config: %q is neither yes nor no", word)
	}
	var b bool
	if err := value.Decode(&b); err != nil {
		return errors.New("config: expected yes or no")
	}
	*y = YesNo(b)
	return nil
}

// Search is the editor's page search.
type Search struct {
	// Enabled turns the search off.  It is on by default.
	Enabled *bool `yaml:"enabled,omitempty"`
}

// IsEnabled reports whether the search is on.
func (s Search) IsEnabled() bool {
	return s.Enabled == nil || *s.Enabled
}

// DefaultServer is what the serve process uses when nothing says
// otherwise.
func DefaultServer() Server {
	return Server{
		Listen:  "127.0.0.1:8080",
		Content: "content",
		Auth: Auth{
			ValidateTimeout: 5 * time.Second,
			Logout:          "/logout",
			Account:         "/account",
			Cache:           time.Minute,
		},
		Hooks: Hooks{PreTimeout: time.Minute},
		Apps:  DefaultAppsDir,
	}
}

// ServerConfigName is the file the server configuration is read from.
const ServerConfigName = "scribe.yaml"

// validateListenAddress checks the address the server is to answer on.
//
// The shape of the value decides the protocol, so this is the only
// place the two kinds of address are told apart.  A path that starts
// with a slash is a Unix socket (and answers FastCGI), and it has to
// be a full path: a relative one would be resolved against the working
// directory of whatever started the server, and the proxy would be
// looking for it somewhere else entirely.  Anything else is a TCP
// address (and answers HTTP), and it has to be a host and a port.
func validateListenAddress(addr string) error {
	if strings.TrimSpace(addr) == "" {
		return errors.New("config: listen is empty: name a TCP address like 127.0.0.1:8080, or a socket path that starts with /")
	}
	addr = strings.TrimSpace(addr)
	if serve.IsUnixSocket(addr) {
		return nil
	}
	// A name with no slash and no port is almost certainly a socket
	// path that was left relative, and that is worth saying: "missing
	// port" would send the operator looking for a port.  It could also
	// be a host name, so the message says both.
	if !strings.Contains(addr, ":") && !strings.Contains(addr, "/") {
		return fmt.Errorf("config: listen %q: a TCP address needs a host and a port, like 127.0.0.1:8080; a socket path must be a full path, starting with /", addr)
	}
	if err := serve.ValidateTCPAddress(addr); err != nil {
		return fmt.Errorf("config: listen %q: %w", addr, err)
	}
	return nil
}

// LoadServer reads the server configuration.
//
// The file is looked for in the current directory, and in the content
// directory when one is known.  A file that is not there is not an
// error: the defaults are enough to run.
//
// The content directory may itself be named in the file, so the file
// cannot be looked for only there: the current directory comes first.
func LoadServer(contentDir, path string) (Server, error) {
	cfg, _, err := LoadServerAt(contentDir, path)
	return cfg, err
}

// LoadServerAt reads the server configuration and says where the file
// was.  A path in the file that is not absolute is taken to be
// relative to the file itself, so a configuration and the things it
// names can be moved together.
func LoadServerAt(contentDir, path string) (Server, string, error) {
	cfg := DefaultServer()

	candidates := []string{}
	if path != "" {
		candidates = append(candidates, path)
	} else {
		candidates = append(candidates, ServerConfigName)
		if contentDir != "" {
			candidates = append(candidates, filepath.Join(contentDir, ServerConfigName))
		}
	}

	for _, c := range candidates {
		b, err := os.ReadFile(c)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && path == "" {
				continue
			}
			if errors.Is(err, os.ErrNotExist) {
				return cfg, "", fmt.Errorf("config: %s: no such file", c)
			}
			return cfg, "", fmt.Errorf("config: %w", err)
		}
		// Unknown keys are refused, as they are in front matter: a
		// misspelt setting must not be silently ignored.
		dec := yaml.NewDecoder(bytes.NewReader(b))
		dec.KnownFields(true)
		if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
			return cfg, "", fmt.Errorf("config: %s: %w", c, err)
		}
		return cfg, c, nil
	}
	return cfg, "", nil
}

// ResolvePaths makes the paths written in the file relative to the file.
//
// A path that is absolute is left alone, and so is one that is empty:
// an empty out means "use output_dir in site.yaml", and joining it with
// the file's directory would turn it into that directory — which the
// builder then replaces whole.  configAt is where the file was found,
// empty when there was none.
func (s *Server) ResolvePaths(configAt string) {
	if configAt == "" {
		return
	}
	base := filepath.Dir(configAt)
	for _, p := range []*string{&s.Content, &s.Out, &s.Auth.APIKeyFile, &s.Apps} {
		if *p != "" && !filepath.IsAbs(*p) {
			*p = filepath.Join(base, *p)
		}
	}
}

// Protocol says how the server speaks to the proxy.
//
// The address is the whole of it: a socket path answers FastCGI, and a
// TCP address answers HTTP.  The caller does not have to know which of
// the two the configuration enabled.
func (s Server) Protocol() serve.Protocol {
	return serve.ProtocolFor(s.Listen)
}

// basePathReserved holds the first path segments the editor cannot take
// as its prefix: /api and /assets are its own mounts, and the rest are
// the authentication service's, which shares the host.
var basePathReserved = map[string]bool{
	"api": true, "assets": true,
	"login": true, "logout": true, "session": true,
	"recover": true, "webauthn": true, "email-pin": true, "static": true,
	"register": true, "account": true, "health": true,
}

// normalizeBasePath checks and cleans the URL prefix the editor is
// mounted under.
//
// An empty value and "/" both mean the root.  Anything else has to be
// an absolute URL path with no query, fragment or relative segments: a
// prefix is matched literally against the request path, so a value that
// needs cleaning would not match what the operator wrote in the proxy.
func normalizeBasePath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return "", nil
	}
	if !strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("config: base_path %q: the prefix must be an absolute URL path, starting with /", p)
	}
	p = strings.TrimRight(p, "/")
	if p == "" {
		return "", nil
	}
	if strings.ContainsAny(p, "?#") || strings.ContainsAny(p, " 	\n") {
		return "", fmt.Errorf("config: base_path %q: a prefix cannot carry a query, a fragment or spaces", p)
	}
	if path.Clean(p) != p {
		return "", fmt.Errorf("config: base_path %q: use a clean path, like /scribe", p)
	}
	first := strings.SplitN(strings.TrimPrefix(p, "/"), "/", 2)[0]
	if basePathReserved[first] {
		return "", fmt.Errorf("config: base_path %q: /%s belongs to scribe or the authentication service", p, first)
	}
	return p, nil
}

// Validate checks the configuration and fills in what can be worked out.
func (s *Server) Validate() error {
	if strings.TrimSpace(s.Listen) == "" {
		s.Listen = DefaultServer().Listen
	}
	if err := validateListenAddress(s.Listen); err != nil {
		return err
	}
	base, err := normalizeBasePath(s.BasePath)
	if err != nil {
		return err
	}
	s.BasePath = base
	if s.Content == "" {
		s.Content = DefaultServer().Content
	}
	if s.Hooks.PreTimeout < 0 {
		return fmt.Errorf("config: hooks.pre_timeout %v: a timeout cannot be negative", s.Hooks.PreTimeout)
	}
	if s.Hooks.PreTimeout == 0 {
		s.Hooks.PreTimeout = DefaultServer().Hooks.PreTimeout
	}
	if s.Auth.ValidateTimeout <= 0 {
		s.Auth.ValidateTimeout = DefaultServer().Auth.ValidateTimeout
	}
	// The cache is filled in by DefaultServer, so a file that leaves
	// it out gets a minute; a file that writes 0s turns it off.
	if s.Auth.Cache < 0 {
		return fmt.Errorf("config: auth.cache %v: a cache cannot be negative; 0s turns it off", s.Auth.Cache)
	}
	if s.Auth.Logout == "" {
		s.Auth.Logout = DefaultServer().Auth.Logout
	}
	if s.Auth.Account == "" {
		s.Auth.Account = DefaultServer().Auth.Account
	}
	return s.Auth.validate()
}

// ownPath says whether p is a clean path on the editor's own host: no
// scheme, no other host, nothing a link or a POST could be steered by.
func ownPath(p string) bool {
	return strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") &&
		!strings.ContainsAny(p, " \t\n?#") && path.Clean(p) == p
}

// validate checks the session settings: the cookie, signet's validation
// API and the client's key go together, and one without the others
// cannot be checked.
func (a Auth) validate() error {
	// Empty is filled in with the default by Validate.
	if a.Logout != "" && !ownPath(a.Logout) {
		return fmt.Errorf("config: auth.logout %q: a clean path on the editor's own host, like /logout; signet refuses a sign-out from another origin", a.Logout)
	}
	if a.Account != "" && !ownPath(a.Account) {
		return fmt.Errorf("config: auth.account %q: a clean path on the editor's own host, like /account", a.Account)
	}
	if a.Cookie == "" && a.ValidateURL == "" && a.APIKeyFile == "" {
		return nil
	}
	if a.ValidateURL == "" {
		return errors.New("config: auth.cookie and auth.api_key_file need auth.validate_url: there is nothing to check the cookie against")
	}
	if a.Cookie == "" {
		return errors.New("config: auth.validate_url needs auth.cookie: there is no cookie to check")
	}
	if a.APIKeyFile == "" {
		return errors.New("config: auth.validate_url needs auth.api_key_file: signet answers a registered client only; register one with `signet client-add ... scribe` and put the key in a file")
	}
	u, err := url.Parse(a.ValidateURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("config: auth.validate_url %q: an absolute http or https URL is needed", a.ValidateURL)
	}
	if !strings.HasSuffix(u.Path, "/api/v1/validate") {
		return fmt.Errorf("config: auth.validate_url %q: it is signet's validation API, <signet>/api/v1/validate (the /session check is no longer used)", a.ValidateURL)
	}
	return nil
}

// APIKey reads the client's key from APIKeyFile.  Empty without a file.
//
// The key is a secret, so a file that others can read is refused, the
// way ssh refuses a private key; readable by the group is allowed, so a
// key can be shared with the service user's group.
func (a Auth) APIKey() (string, error) {
	if a.APIKeyFile == "" {
		return "", nil
	}
	st, err := os.Stat(a.APIKeyFile)
	if err != nil {
		return "", fmt.Errorf("config: auth.api_key_file: %w", err)
	}
	if st.Mode().Perm()&0o004 != 0 {
		return "", fmt.Errorf("config: auth.api_key_file %s can be read by anybody (mode %04o); chmod o-r it", a.APIKeyFile, st.Mode().Perm())
	}
	b, err := os.ReadFile(a.APIKeyFile)
	if err != nil {
		return "", fmt.Errorf("config: auth.api_key_file: %w", err)
	}
	key := strings.TrimSpace(string(b))
	if key == "" {
		return "", fmt.Errorf("config: auth.api_key_file %s is empty", a.APIKeyFile)
	}
	return key, nil
}
