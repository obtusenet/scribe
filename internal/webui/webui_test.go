// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

func handler(t *testing.T) http.Handler {
	t.Helper()
	h, err := Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	return h
}

func TestServesIndex(t *testing.T) {
	rec := httptest.NewRecorder()
	handler(t).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<html") {
		t.Errorf("index.html not served:\n%s", body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("content-type = %q", ct)
	}
}

func TestServesBundledAssets(t *testing.T) {
	rec := httptest.NewRecorder()
	handler(t).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body := rec.Body.String()

	// The built index references the hashed bundle; it must be servable.
	m := regexp.MustCompile(`(?:src|href)="(/assets/[^"]+)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("no asset reference in index.html:\n%s", body)
	}
	assetPath := m[1]

	rec = httptest.NewRecorder()
	handler(t).ServeHTTP(rec, httptest.NewRequest("GET", assetPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("asset %s: status = %d", assetPath, rec.Code)
	}
	if rec.Body.Len() == 0 {
		t.Errorf("asset %s is empty", assetPath)
	}
	if ct := rec.Header().Get("Content-Type"); ct == "" {
		t.Errorf("asset %s has no content type", assetPath)
	}
}

func TestSPAFallback(t *testing.T) {
	// Unknown client-side routes fall back to index.html.
	rec := httptest.NewRecorder()
	handler(t).ServeHTTP(rec, httptest.NewRequest("GET", "/some/client/route", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "<html") {
		t.Error("expected index.html fallback")
	}
}

// Under a prefix the built index points its bundle at the prefix, and
// the client is told where the API lives.
func TestServesIndexUnderAPrefix(t *testing.T) {
	h, err := HandlerAt("/scribe")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `src="/scribe/assets/`) &&
		!strings.Contains(body, `href="/scribe/assets/`) {
		t.Errorf("the index does not point at the prefix:\n%s", body)
	}
	if strings.Contains(body, `src="/assets/`) || strings.Contains(body, `href="/assets/`) {
		t.Errorf("an unprefixed asset link remains:\n%s", body)
	}
	if !strings.Contains(body, `window.SCRIBE_BASE="/scribe"`) {
		t.Errorf("SCRIBE_BASE is missing:\n%s", body)
	}
}

// A prefix is quoted into JavaScript, so a path with a quote cannot end
// the script early.  The configuration refuses such a path already;
// this pins the second line of defence.
func TestIndexAtQuotesTheBase(t *testing.T) {
	got := string(indexAt([]byte("<head></head>"), `/x"y`))
	if !strings.Contains(got, `window.SCRIBE_BASE="/x\"y"`) {
		t.Errorf("the base was not escaped: %s", got)
	}
}

func TestEmbeddedBundleIsNotEmpty(t *testing.T) {
	sub, err := Assets()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := fs.ReadDir(sub, ".")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("embedded bundle is empty — run `make web-build`")
	}
}

// The sign-out address is handed to the client, so a signet under a base
// path is signed out of at its own /logout.  It is handed over with or
// without a prefix of the editor's own.
func TestTheLogoutAddressIsHandedToTheClient(t *testing.T) {
	for _, base := range []string{"", "/scribe"} {
		h, err := HandlerWith(Options{Base: base, Logout: "/auth/logout"})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
		body := rec.Body.String()
		if !strings.Contains(body, `window.SCRIBE_LOGOUT="/auth/logout"`) {
			t.Errorf("base %q: SCRIBE_LOGOUT is missing:\n%s", base, body)
		}
		if base == "" && strings.Contains(body, "SCRIBE_BASE") {
			t.Errorf("a root editor was given a base:\n%s", body)
		}
	}
}

// The account page is handed to the client when there is one, and left
// out when there is none, so the client offers no link.
func TestTheAccountAddressIsHandedToTheClient(t *testing.T) {
	got := string(indexWith([]byte("<head></head>"), Options{Account: "/auth/account"}))
	if !strings.Contains(got, `window.SCRIBE_ACCOUNT="/auth/account"`) {
		t.Errorf("SCRIBE_ACCOUNT is missing: %s", got)
	}
	got = string(indexWith([]byte("<head></head>"), Options{Logout: "/logout"}))
	if strings.Contains(got, "SCRIBE_ACCOUNT") {
		t.Errorf("an account page was named when there is none: %s", got)
	}
}

// A value is encoded so that it cannot end the script element.
func TestTheInjectedValuesCannotEndTheScript(t *testing.T) {
	got := string(indexWith([]byte("<head></head>"), Options{Logout: "/x</script><b>"}))
	if strings.Contains(got, "</script><b>") {
		t.Errorf("the value ended the script: %s", got)
	}
}
