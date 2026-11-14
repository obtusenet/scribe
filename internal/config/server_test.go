// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/obtusenet/scribe/internal/serve"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadServerReadsTheFile(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ServerConfigName, `
listen: 127.0.0.1:9999
content: /var/www/site
out: /var/www/out

auth:
  redirect: https://login.example.com/signin
  cookie: session
  validate_url: https://auth.example.com/api/v1/validate
  api_key_file: /etc/scribe/signet.key
  validate_timeout: 3s
  cache: 30s

search:
  enabled: false
`)

	cfg, err := LoadServer("", filepath.Join(dir, ServerConfigName))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:9999" {
		t.Errorf("listen = %q", cfg.Listen)
	}
	if cfg.Content != "/var/www/site" {
		t.Errorf("content = %q", cfg.Content)
	}
	if cfg.Auth.Redirect != "https://login.example.com/signin" {
		t.Errorf("redirect = %q", cfg.Auth.Redirect)
	}
	if cfg.Auth.Cookie != "session" {
		t.Errorf("cookie = %q", cfg.Auth.Cookie)
	}
	if cfg.Auth.ValidateTimeout != 3*time.Second {
		t.Errorf("validate_timeout = %v", cfg.Auth.ValidateTimeout)
	}
	if cfg.Auth.Cache != 30*time.Second {
		t.Errorf("cache = %v", cfg.Auth.Cache)
	}
	if cfg.Search.IsEnabled() {
		t.Error("the search was turned on")
	}
}

func TestLoadServerWithoutAFile(t *testing.T) {
	cfg, err := LoadServer("", filepath.Join(t.TempDir(), "nothing.yaml"))
	if err == nil {
		t.Fatal("a file that is not there was accepted")
	}
	if cfg.Listen == "" {
		t.Error("the defaults were lost")
	}
}

func TestLoadServerFindsTheFileInTheDirectory(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ServerConfigName, "listen: 127.0.0.1:8888\n")

	// The current directory is where the command was run from.
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })

	cfg, err := LoadServer("", "")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "127.0.0.1:8888" {
		t.Errorf("listen = %q", cfg.Listen)
	}
}

func TestValidateFillsInTheDefaults(t *testing.T) {
	cfg := Server{}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != DefaultServer().Listen {
		t.Errorf("listen = %q", cfg.Listen)
	}
	if cfg.Content != DefaultServer().Content {
		t.Errorf("content = %q", cfg.Content)
	}
	if cfg.Auth.ValidateTimeout <= 0 {
		t.Error("the timeout was not filled in")
	}
}

// The cache is a minute unless the file says otherwise, and a file that
// says 0 turns it off: zero is a choice, not a missing value.
func TestTheCacheCanBeTurnedOff(t *testing.T) {
	dir := t.TempDir()
	for body, want := range map[string]time.Duration{
		"listen: 127.0.0.1:8080\n": time.Minute,
		"auth:\n  cache: 0s\n":     0,
		"auth:\n  cache: 10s\n":    10 * time.Second,
	} {
		at := write(t, dir, ServerConfigName, body)
		cfg, err := LoadServer("", at)
		if err != nil {
			t.Fatal(err)
		}
		if err := cfg.Validate(); err != nil {
			t.Fatalf("%q: %v", body, err)
		}
		if cfg.Auth.Cache != want {
			t.Errorf("%q: cache = %v, want %v", body, cfg.Auth.Cache, want)
		}
	}
	cfg := DefaultServer()
	cfg.Auth.Cache = -time.Second
	if err := cfg.Validate(); err == nil {
		t.Error("a negative cache was accepted")
	}
}

func TestValidateRefusesHalfAnAuthSetup(t *testing.T) {
	const url = "http://127.0.0.1:9090/api/v1/validate"
	for name, a := range map[string]Auth{
		"a cookie alone":              {Cookie: "session"},
		"a backend with no cookie":    {ValidateURL: url, APIKeyFile: "/k"},
		"a backend with no key":       {Cookie: "session", ValidateURL: url},
		"a key with no backend":       {Cookie: "session", APIKeyFile: "/k"},
		"the old /session endpoint":   {Cookie: "session", ValidateURL: "http://127.0.0.1:9090/session", APIKeyFile: "/k"},
		"a backend that is not a URL": {Cookie: "session", ValidateURL: "127.0.0.1:9090/api/v1/validate", APIKeyFile: "/k"},
	} {
		cfg := Server{Auth: a}
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	cfg := Server{Auth: Auth{Cookie: "session", ValidateURL: url, APIKeyFile: "/k"}}
	if err := cfg.Validate(); err != nil {
		t.Errorf("a whole setup was refused: %v", err)
	}
	// A signet mounted under a base path has the API under it too.
	cfg = Server{Auth: Auth{Cookie: "session", ValidateURL: "http://127.0.0.1:9092/comments-auth/api/v1/validate", APIKeyFile: "/k"}}
	if err := cfg.Validate(); err != nil {
		t.Errorf("a signet under a base path was refused: %v", err)
	}
}

// The key is read from its file, trimmed, and refused when the file is
// empty or others can read it: it is a secret, and the configuration
// files that name it are world-readable.
func TestTheAPIKeyFile(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.key")
	os.WriteFile(good, []byte("sk_abc123\n"), 0o600)
	open := filepath.Join(dir, "open.key")
	os.WriteFile(open, []byte("sk_abc123\n"), 0o644)
	os.Chmod(open, 0o644)
	empty := filepath.Join(dir, "empty.key")
	os.WriteFile(empty, []byte(" \n"), 0o600)
	group := filepath.Join(dir, "group.key")
	os.WriteFile(group, []byte("sk_abc123"), 0o640)
	os.Chmod(group, 0o640)

	if key, err := (Auth{APIKeyFile: good}).APIKey(); err != nil || key != "sk_abc123" {
		t.Errorf("good: %q, %v", key, err)
	}
	// Group-readable is how a key is shared with the service user's
	// group; others is what is refused.
	if _, err := (Auth{APIKeyFile: group}).APIKey(); err != nil {
		t.Errorf("group-readable: %v", err)
	}
	for name, path := range map[string]string{
		"world-readable": open, "empty": empty, "missing": filepath.Join(dir, "nope.key"),
	} {
		if _, err := (Auth{APIKeyFile: path}).APIKey(); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if key, err := (Auth{}).APIKey(); err != nil || key != "" {
		t.Errorf("no file: %q, %v", key, err)
	}
}

// The key file, like the other paths in the file, is relative to it.
func TestResolvePathsTakesTheKeyFile(t *testing.T) {
	s := Server{Auth: Auth{APIKeyFile: "signet.key"}}
	s.ResolvePaths("/etc/scribe/scribe.yaml")
	if s.Auth.APIKeyFile != "/etc/scribe/signet.key" {
		t.Errorf("api_key_file = %q", s.Auth.APIKeyFile)
	}
}

// A socket path in listen is the FastCGI form.  This goes through the
// real loader and then Validate, because the bug this replaced was
// invisible to a test that only looked at the field.
func TestLoadServerReadsASocketAddress(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ServerConfigName, "listen: /var/run/scribe/fcgi.sock\n")
	cfg, err := LoadServer("", filepath.Join(dir, ServerConfigName))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "/var/run/scribe/fcgi.sock" {
		t.Errorf("listen = %q", cfg.Listen)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("a socket-only configuration was refused: %v", err)
	}
	if got := cfg.Protocol(); got != serve.ProtocolFastCGI {
		t.Errorf("the protocol is %v, want FastCGI", got)
	}
}

// A TCP address in listen is the HTTP form, and the default is one.
func TestAListenTCPAddressIsHTTP(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ServerConfigName, "listen: 127.0.0.1:9999\n")
	cfg, err := LoadServer("", filepath.Join(dir, ServerConfigName))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Protocol(); got != serve.ProtocolHTTP {
		t.Errorf("the protocol is %v, want HTTP", got)
	}
}

// A listen address that is neither a socket path nor a TCP address is
// refused, and the message says what an address looks like.
func TestValidateRefusesABadListenAddress(t *testing.T) {
	cfg := Server{Listen: "not-an-address"}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("an address that is not a host and a port was accepted")
	}
	if !strings.Contains(err.Error(), "127.0.0.1:8080") {
		t.Errorf("the message %q does not say what an address looks like", err)
	}
}

// The two kinds of mistake have their own messages: an address that is
// meant to be a host and a port, and a socket path that was left
// relative.
func TestValidateSaysWhichKindOfMistakeItIs(t *testing.T) {
	host := Server{Listen: "not-an-address"}
	if err := host.Validate(); err == nil {
		t.Fatal("no error")
	} else if !strings.Contains(err.Error(), "host and a port") {
		t.Errorf("the message %q does not say the address needs a host and a port", err)
	}
	relative := Server{Listen: "fcgi.sock"}
	if err := relative.Validate(); err == nil {
		t.Fatal("no error")
	} else if !strings.Contains(err.Error(), "full path") {
		t.Errorf("the message %q does not say the socket path must be full", err)
	}
}

// A socket path has to be a full path, and the message has to say so:
// "missing port" would send the operator looking for a port they never
// wanted.
func TestValidateRefusesARelativeListenPath(t *testing.T) {
	cfg := Server{Listen: "fcgi.sock"}
	err := cfg.Validate()
	if err == nil {
		t.Fatal("a relative socket path was accepted")
	}
	if !strings.Contains(err.Error(), "full path") {
		t.Errorf("the message %q does not say the path must be full", err)
	}
}

// A prefix is a literal URL path.  It is cleaned only in the harmless
// trailing-slash sense; anything a proxy would have to reinterpret is
// refused, because the match against the request path is literal.
func TestBasePath(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "", true},
		{"/", "", true},
		{"/scribe", "/scribe", true},
		{"/scribe/", "/scribe", true},
		{"/scribe/editor", "/scribe/editor", true},
		{"scribe", "", false},
		{"/scribe//x", "", false},
		{"/scribe/../x", "", false},
		{"/scribe?x=1", "", false},
		{"/scribe#x", "", false},
		{"/api", "", false},
		{"/api/editor", "", false},
		{"/assets", "", false},
		{"/login", "", false},
		{"https://example.com/scribe", "", false},
	}
	for _, c := range cases {
		cfg := Server{BasePath: c.in}
		err := cfg.Validate()
		if c.ok {
			if err != nil {
				t.Errorf("base_path %q was refused: %v", c.in, err)
				continue
			}
			if cfg.BasePath != c.want {
				t.Errorf("base_path %q = %q, want %q", c.in, cfg.BasePath, c.want)
			}
			continue
		}
		if err == nil {
			t.Errorf("base_path %q was accepted", c.in)
		}
	}
}

// The real loader has to carry the prefix into a validated server.
func TestLoadServerReadsTheBasePath(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, ServerConfigName, "listen: 127.0.0.1:8080\nbase_path: /scribe/\n")
	cfg, err := LoadServer("", filepath.Join(dir, ServerConfigName))
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.BasePath != "/scribe" {
		t.Errorf("base_path = %q", cfg.BasePath)
	}
}

// The protocol is asked for, so the caller does not have to know which
// shape of address was configured.
func TestProtocol(t *testing.T) {
	http := Server{Listen: "127.0.0.1:8080"}
	if got := http.Protocol(); got != serve.ProtocolHTTP {
		t.Errorf("the protocol of a TCP address is %v", got)
	}
	fcgi := Server{Listen: "/var/run/scribe/fcgi.sock"}
	if got := fcgi.Protocol(); got != serve.ProtocolFastCGI {
		t.Errorf("the protocol of a socket path is %v", got)
	}
}

func TestTheSearchIsOnByDefault(t *testing.T) {
	if !(Search{}).IsEnabled() {
		t.Error("the search is off by default")
	}
	on := true
	if !(Search{Enabled: &on}).IsEnabled() {
		t.Error("the search was not turned on")
	}
	off := false
	if (Search{Enabled: &off}).IsEnabled() {
		t.Error("the search was not turned off")
	}
}

// verify_tls is written in words.  A key that is not written means
// yes: trust is on unless the file says otherwise.
func TestLoadServerReadsVerifyTLS(t *testing.T) {
	cases := []struct {
		text  string
		want  bool
		fails bool
	}{
		{"", true, false},
		{"yes", true, false},
		{"no", false, false},
		{"No", false, false},
		{"true", true, false},
		{"false", false, false},
		{"maybe", false, true},
	}
	for _, c := range cases {
		dir := t.TempDir()
		body := `
content: ` + dir + `

auth:
  cookie: session
  validate_url: https://auth.example.com/api/v1/validate
  api_key_file: /etc/scribe/signet.key
`
		if c.text != "" {
			body += "  verify_tls: " + c.text + "\n"
		}
		write(t, dir, ServerConfigName, body)
		cfg, err := LoadServer("", filepath.Join(dir, ServerConfigName))
		if c.fails {
			if err == nil {
				t.Errorf("verify_tls: %s was accepted", c.text)
			}
			continue
		}
		if err != nil {
			t.Errorf("verify_tls: %s: %v", c.text, err)
			continue
		}
		if got := cfg.Auth.VerifiesTLS(); got != c.want {
			t.Errorf("verify_tls %q gives %v, want %v", c.text, got, c.want)
		}
	}
}

// A misspelt key is an error, not a setting that silently does nothing:
// "validate-url" for validate_url would leave the session unchecked.
func TestLoadServerRefusesAnUnknownKey(t *testing.T) {
	dir := t.TempDir()
	at := write(t, dir, ServerConfigName, "auth:\n  validate-url: http://127.0.0.1:9090/session\n")
	if _, err := LoadServer("", at); err == nil || !strings.Contains(err.Error(), "validate-url") {
		t.Errorf("err = %v, want one naming the unknown key", err)
	}
}

// An empty file, or one of comments only, is the defaults.
func TestLoadServerTakesAnEmptyFile(t *testing.T) {
	dir := t.TempDir()
	at := write(t, dir, ServerConfigName, "# nothing yet\n")
	cfg, err := LoadServer("", at)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != DefaultServer().Listen {
		t.Errorf("listen = %q", cfg.Listen)
	}
}

// The sign-out address is a path on the editor's own host: signet
// refuses a cross-origin POST (SIGNET-API §1 "Cross-origin").
func TestTheLogoutAddress(t *testing.T) {
	cfg := DefaultServer()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.Logout != "/logout" {
		t.Errorf("default logout = %q", cfg.Auth.Logout)
	}
	for _, good := range []string{"/logout", "/comments-auth/logout"} {
		c := DefaultServer()
		c.Auth.Logout = good
		if err := c.Validate(); err != nil {
			t.Errorf("%q was refused: %v", good, err)
		}
	}
	for _, bad := range []string{"https://login.example.com/logout", "//evil.example.com/logout", "logout", "/log out"} {
		c := DefaultServer()
		c.Auth.Logout = bad
		if err := c.Validate(); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// The editor cannot be mounted over one of signet's own paths, the new
// ones included.
func TestBasePathRefusesSignetsPaths(t *testing.T) {
	for _, p := range []string{"/register", "/account", "/health", "/login", "/session"} {
		c := DefaultServer()
		c.BasePath = p
		if err := c.Validate(); err == nil {
			t.Errorf("base_path %q was accepted", p)
		}
	}
}

// The account page the user's name links to: /account by default, and
// like the sign-out, a path on the editor's own host.
func TestTheAccountAddress(t *testing.T) {
	cfg := DefaultServer()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Auth.Account != "/account" {
		t.Errorf("default account = %q", cfg.Auth.Account)
	}
	for _, good := range []string{"/account", "/comments-auth/account"} {
		c := DefaultServer()
		c.Auth.Account = good
		if err := c.Validate(); err != nil {
			t.Errorf("%q was refused: %v", good, err)
		}
	}
	for _, bad := range []string{"https://login.example.com/account", "//evil.example.com/account",
		"account", "/my account", "/account?x=1", "/a/../account", "javascript:alert(1)"} {
		c := DefaultServer()
		c.Auth.Account = bad
		if err := c.Validate(); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}
