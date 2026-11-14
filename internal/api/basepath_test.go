// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/gitrepo"
	"github.com/obtusenet/scribe/internal/webui"
)

// newBaseServer serves the editor as if it were mounted at base.  The
// client is there so the index and its bundle can be checked; the tests
// that care about identity set a header themselves.
func newBaseServer(t *testing.T, base string) *httptest.Server {
	t.Helper()
	repo, err := gitrepo.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New(repo, log.New(io.Discard, "", 0))
	s.BasePath = base
	ui, err := webui.HandlerAt(base)
	if err != nil {
		t.Fatal(err)
	}
	s.UI = ui
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts
}

// The prefix is stripped before routing, and a path outside it is not
// the editor's at all.
func TestBasePathStripsThePrefix(t *testing.T) {
	ts := newBaseServer(t, "/scribe")

	code, body := do(t, ts, "GET", "/scribe/api/pages", nil, "")
	if code != http.StatusOK {
		t.Errorf("GET /scribe/api/pages = %d, want 200 (%s)", code, body)
	}

	code, _ = do(t, ts, "GET", "/api/pages", nil, "")
	if code != http.StatusNotFound {
		t.Errorf("GET /api/pages outside the prefix = %d, want 404", code)
	}
}

// The bare prefix is the only path that redirects: the editor's client
// is served at the prefix with a trailing slash.
func TestBasePathRedirectsTheBarePrefix(t *testing.T) {
	ts := newBaseServer(t, "/scribe")
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Get(ts.URL + "/scribe?x=1")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusPermanentRedirect {
		t.Fatalf("status = %d, want 308", res.StatusCode)
	}
	if loc := res.Header.Get("Location"); loc != "/scribe/?x=1" {
		t.Errorf("Location = %q", loc)
	}
}

// The index points its bundle at the prefix, and the bundle is served
// when the request carries it.
func TestBasePathServesTheIndexAndBundle(t *testing.T) {
	ts := newBaseServer(t, "/scribe")
	code, body := do(t, ts, "GET", "/scribe/", nil, "")
	if code != http.StatusOK {
		t.Fatalf("GET /scribe/ = %d", code)
	}
	if !strings.Contains(string(body), `src="/scribe/assets/`) &&
		!strings.Contains(string(body), `href="/scribe/assets/`) {
		t.Fatalf("the index does not point at the prefix:\n%s", body)
	}
	if !strings.Contains(string(body), `window.SCRIBE_BASE="/scribe"`) {
		t.Errorf("SCRIBE_BASE is missing:\n%s", body)
	}

	m := regexp.MustCompile(`(?:src|href)="(/scribe/assets/[^"]+)"`).FindStringSubmatch(string(body))
	if m == nil {
		t.Fatal("no prefixed bundle reference")
	}
	code, _ = do(t, ts, "GET", m[1], nil, "")
	if code != http.StatusOK {
		t.Errorf("GET %s = %d, want 200", m[1], code)
	}
}

// The login redirect has to send the visitor back to the prefixed
// address, not to the path the server routed on.
func TestBasePathKeepsThePrefixInTheLoginReferrer(t *testing.T) {
	repo, err := gitrepo.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := New(repo, log.New(io.Discard, "", 0))
	srv.BasePath = "/scribe"
	srv.AuthRedirect = "https://login.example.com/signin"
	ts2 := httptest.NewServer(srv.Handler())
	defer ts2.Close()

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Get(ts2.URL + "/scribe/hello?q=1")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusFound {
		t.Fatalf("status = %d, want 302", res.StatusCode)
	}
	loc, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	back := loc.Query().Get("referrer")
	if !strings.HasSuffix(back, "/scribe/hello?q=1") {
		t.Errorf("referrer = %q, want the prefixed request", back)
	}
}
