// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obtusenet/scribe/internal/auth"
	"github.com/obtusenet/scribe/internal/auth/authtest"
	"github.com/obtusenet/scribe/internal/gitrepo"
)

// A server whose session is checked against a fake signet, which can be
// told to accept or refuse.
func newSessionServer(t *testing.T) (*httptest.Server, *Server, *authtest.Signet, *atomic.Int64) {
	t.Helper()
	signet := authtest.New(t)

	dir := t.TempDir()
	repo, err := gitrepo.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(repo, log.New(io.Discard, "", 0))
	// The answer is cached, so a burst of requests does not ask the
	// service over and over.
	s.Validator = auth.New(signet.ValidateURL(), "session", authtest.Key, time.Second, time.Minute, true)
	s.AuthRedirect = "https://login.example.com/login"
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, s, signet, &signet.Calls
}

func get(t *testing.T, ts *httptest.Server, path string, cookie string) *http.Response {
	t.Helper()
	req, err := http.NewRequest("GET", ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-User", "alice")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	}
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// The editor's first load checks the session.
func TestTheListNeedsAValidSession(t *testing.T) {
	ts, _, signet, calls := newSessionServer(t)
	signet.Valid.Store(false)

	res := get(t, ts, "/api/pages", "abc")
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", res.StatusCode)
	}
	if calls.Load() == 0 {
		t.Error("the session was not checked")
	}
}

// A good session lets the editor load.
func TestAGoodSessionIsAccepted(t *testing.T) {
	ts, _, _, _ := newSessionServer(t)

	res := get(t, ts, "/api/pages", "abc")
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", res.StatusCode)
	}
}

// The proxy and the session have to be talking about the same person.
func TestAMismatchIsRefused(t *testing.T) {
	ts, _, _, _ := newSessionServer(t)

	// The proxy says one thing and the session says another.
	req, err := http.NewRequest("GET", ts.URL+"/api/pages", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-User", "someone-else")
	req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401: the proxy and the session disagree", res.StatusCode)
	}
}

// The identity comes from the session when the proxy sends nothing.
func TestTheIdentityComesFromTheSession(t *testing.T) {
	ts, _, _, _ := newSessionServer(t)

	req, err := http.NewRequest("GET", ts.URL+"/api/me", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `"user":"alice"`) {
		t.Errorf("the answer does not name the user: %s", body)
	}
}

// A request with no cookie at all is refused when the cookie is
// expected.
func TestNoCookieIsRefused(t *testing.T) {
	ts, _, _, _ := newSessionServer(t)

	res := get(t, ts, "/api/pages", "")
	defer res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", res.StatusCode)
	}
}

// The check is made where it matters.  Everywhere else the answer is
// taken from the cache, so a burst of requests does not ask the
// authentication service over and over.
func TestWhereTheSessionIsChecked(t *testing.T) {
	ts, _, _, calls := newSessionServer(t)

	// Reading a page resolves the identity, which the answer gives.
	// The first request asks the service.
	res := get(t, ts, "/api/pages/something", "abc")
	res.Body.Close()
	if calls.Load() != 1 {
		t.Errorf("the service was asked %d times, want 1", calls.Load())
	}

	// The next one comes from the cache.
	res = get(t, ts, "/api/pages/other", "abc")
	res.Body.Close()
	if calls.Load() != 1 {
		t.Errorf("the service was asked %d times, want 1: the answer is cached", calls.Load())
	}

	// The list is the first thing the editor asks for, and it is
	// checked afresh: the session may have been revoked.
	before := calls.Load()
	res = get(t, ts, "/api/pages", "abc")
	res.Body.Close()
	if calls.Load() <= before {
		t.Error("the list did not check the session again")
	}
}

// Publishing checks the session.
func TestPublishingChecksTheSession(t *testing.T) {
	ts, _, signet, calls := newSessionServer(t)

	// A page to publish.
	req, _ := http.NewRequest("POST", ts.URL+"/api/pages", strings.NewReader(`{"title":"One"}`))
	req.Header.Set("X-Forwarded-User", "alice")
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	// With a good session it is published.
	req, _ = http.NewRequest("POST", ts.URL+"/api/pages/one/publish", nil)
	req.Header.Set("X-Forwarded-User", "alice")
	req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	res, err = ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("publish: status = %d, want 200", res.StatusCode)
	}

	// With a revoked session it is not.
	signet.Valid.Store(false)
	before := calls.Load()
	req, _ = http.NewRequest("POST", ts.URL+"/api/pages/one/unpublish", nil)
	req.Header.Set("X-Forwarded-User", "alice")
	req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	res, err = ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("unpublish: status = %d, want 401", res.StatusCode)
	}
	if calls.Load() <= before {
		t.Error("the session was not checked before publishing")
	}
}

// A bad API key is the server's fault: the visitor gets a 503 and is not
// sent to sign in, which would go round in a loop.  Neither a page nor
// the API redirects.
func TestABadKeyIsAServiceErrorNotALogin(t *testing.T) {
	ts, _, signet, _ := newSessionServer(t)
	signet.SetKey("sk_rotated")
	for _, path := range []string{"/api/pages", "/api/pages/x", "/", "/some/page"} {
		res := getNoRedirect(t, ts, path, "abc")
		res.Body.Close()
		if res.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("%s: status = %d, want 503", path, res.StatusCode)
		}
		if loc := res.Header.Get("Location"); loc != "" {
			t.Errorf("%s: redirected to %q", path, loc)
		}
	}
}

// Over the client's budget, signet answers 429: the visitor is asked to
// try again, not to sign in.
func TestARateLimitIsAServiceErrorWithARetry(t *testing.T) {
	ts, _, signet, _ := newSessionServer(t)
	signet.Limited.Store(true)
	res := getNoRedirect(t, ts, "/api/pages/x", "abc")
	defer res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", res.StatusCode)
	}
	if res.Header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
}

// Publishing checks the session afresh, and a bad key there is a 503 as
// well.
func TestPublishingWithABadKeyIsAServiceError(t *testing.T) {
	ts, _, signet, _ := newSessionServer(t)
	res := get(t, ts, "/api/pages/x", "abc") // fills the cache
	res.Body.Close()
	signet.SetKey("sk_rotated")
	req, _ := http.NewRequest("POST", ts.URL+"/api/pages/x/publish", nil)
	req.Header.Set("X-Forwarded-User", "alice")
	req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503", res.StatusCode)
	}
}

// getNoRedirect is get, without following a redirect.
func getNoRedirect(t *testing.T, ts *httptest.Server, path, cookie string) *http.Response {
	t.Helper()
	req, err := http.NewRequest("GET", ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-User", "alice")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: cookie})
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}
