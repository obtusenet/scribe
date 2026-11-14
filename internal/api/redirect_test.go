// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/gitrepo"
)

// The administrator can point a request that carries no identity at their
// login page instead of refusing it.

func newRedirectServer(t *testing.T, redirect, devUser string) *httptest.Server {
	t.Helper()
	dir := t.TempDir()
	repo, err := gitrepo.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(repo, log.New(io.Discard, "", 0))
	s.AuthRedirect = redirect
	s.DevUser = devUser
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

// A request without the header and without a redirect is still refused.
func TestNoRedirectMeansUnauthorized(t *testing.T) {
	ts := newRedirectServer(t, "", "")
	req, err := http.NewRequest("GET", ts.URL+"/api/pages", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", res.StatusCode)
	}
}

// With a redirect, a visitor is sent to the login page.
//
// The page the visitor asked for is redirected: their browser follows
// it and lands on the login form.  The API is refused with 401
// instead, and the answer carries the login page, so that the editor
// can send the browser there rather than follow a redirect into a page
// of HTML.
func TestRedirectWhenNoIdentity(t *testing.T) {
	ts := newRedirectServer(t, "https://login.example.com/signin", "")

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	// The page is redirected.
	req, err := http.NewRequest("GET", ts.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Errorf("status = %d, want 302", res.StatusCode)
	}
	// The address of the request goes along, so the login page can
	// send the visitor back to where they were.
	loc := res.Header.Get("Location")
	if !strings.HasPrefix(loc, "https://login.example.com/signin?referrer=") {
		t.Errorf("Location = %q", loc)
	}
	back, err := url.QueryUnescape(strings.TrimPrefix(loc, "https://login.example.com/signin?referrer="))
	if err != nil {
		t.Fatalf("the referrer is not escaped: %v", err)
	}
	if !strings.HasSuffix(back, "/") {
		t.Errorf("the referrer is %q, want it to end with %q", back, "/")
	}

	// The API is refused, and says where the login page is.
	req, err = http.NewRequest("GET", ts.URL+"/api/pages", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("the api: status = %d, want 401", res.StatusCode)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "https://login.example.com/signin") {
		t.Errorf("the answer does not carry the login page: %s", body)
	}
}

// The Referer header says where the visitor came from, unless the
// request already carried one.
func TestTheReferrerJoinsAnExistingQuery(t *testing.T) {
	ts := newRedirectServer(t, "https://login.example.com/signin?next=/editor", "")

	req, err := http.NewRequest("GET", ts.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	loc := res.Header.Get("Location")
	if !strings.Contains(loc, "next=/editor&referrer=") {
		t.Errorf("Location = %q", loc)
	}
}

// The scheme comes from the proxy, which is what the visitor used.
func TestTheReferrerUsesTheForwardedScheme(t *testing.T) {
	ts := newRedirectServer(t, "https://login.example.com/signin", "")

	req, err := http.NewRequest("GET", ts.URL+"/page", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-Proto", "https")
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	loc := res.Header.Get("Location")
	if !strings.Contains(loc, "referrer=https%3A%2F%2F") {
		t.Errorf("Location = %q", loc)
	}
}

// A request that carries an identity is served as usual.
func TestRedirectNotUsedWithAnIdentity(t *testing.T) {
	ts := newRedirectServer(t, "https://login.example.com/signin", "")
	req, err := http.NewRequest("GET", ts.URL+"/api/pages", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-User", "alice")
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", res.StatusCode)
	}
	if loc := res.Header.Get("Location"); loc != "" {
		t.Errorf("Location = %q, want none", loc)
	}
}

// In development the identity comes from the flag, so nothing is
// redirected: the flag that overrides the redirect wins.
func TestDevUserOverridesTheRedirect(t *testing.T) {
	ts := newRedirectServer(t, "https://login.example.com/signin", "dev")
	req, err := http.NewRequest("GET", ts.URL+"/api/pages", nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200: the dev user overrides the redirect", res.StatusCode)
	}
}

// An empty header is no identity.
func TestRedirectOnAnEmptyHeader(t *testing.T) {
	ts := newRedirectServer(t, "https://login.example.com/signin", "")
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	req, err := http.NewRequest("GET", ts.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-User", "   ")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Errorf("the page: status = %d, want 302", res.StatusCode)
	}

	req, err = http.NewRequest("GET", ts.URL+"/api/pages", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-User", "   ")
	res, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("the api: status = %d, want 401", res.StatusCode)
	}
}

// The redirect target has to be an absolute http or https URL.
func TestValidateRedirect(t *testing.T) {
	good := []string{
		"https://login.example.com/signin",
		"http://login.example.com:8080/signin?next=%s",
		"https://example.com/",
	}
	for _, g := range good {
		if err := ValidateRedirect(g); err != nil {
			t.Errorf("%q was refused: %v", g, err)
		}
	}
	bad := []string{
		"",
		"/login",
		"login.example.com/signin",
		"ftp://example.com/",
		"javascript:alert(1)",
		"//example.com/login",
		"https://",
	}
	for _, b := range bad {
		if err := ValidateRedirect(b); err == nil {
			t.Errorf("%q was accepted", b)
		}
	}
}

// The redirect target is used exactly as it was given.
func TestRedirectKeepsTheQuery(t *testing.T) {
	ts := newRedirectServer(t, "https://login.example.com/signin?next=/editor", "")
	req, err := http.NewRequest("GET", ts.URL+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	loc := res.Header.Get("Location")
	if !strings.Contains(loc, "next=/editor") {
		t.Errorf("Location = %q", loc)
	}
}
