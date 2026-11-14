// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// send makes a request as alice, with the given headers.
func send(t *testing.T, ts *httptest.Server, method, path, body string, headers map[string]string) int {
	t.Helper()
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	var req *http.Request
	var err error
	if rdr != nil {
		req, err = http.NewRequest(method, ts.URL+path, rdr)
	} else {
		req, err = http.NewRequest(method, ts.URL+path, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-User", "alice")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// A page on another site may not change anything, signed in or not:
// the browser sends the user's credentials with its request.  This is
// the attack that was shown: a text/plain POST made a page, and a
// second one published it.
func TestRequestsFromAnotherSiteAreRefused(t *testing.T) {
	ts, _ := newTestServer(t)
	json := map[string]string{"Content-Type": "application/json"}
	if c := send(t, ts, "POST", "/api/pages", `{"title":"Hello"}`, json); c != 201 {
		t.Fatalf("create: %d", c)
	}

	host := strings.TrimPrefix(ts.URL, "http://")
	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"Sec-Fetch-Site cross-site", map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}, 403},
		{"Sec-Fetch-Site same-site", map[string]string{"Sec-Fetch-Site": "same-site", "Origin": "https://other.example"}, 403},
		{"Sec-Fetch-Site same-origin", map[string]string{"Sec-Fetch-Site": "same-origin", "Origin": ts.URL}, 200},
		{"Sec-Fetch-Site none", map[string]string{"Sec-Fetch-Site": "none"}, 200},
		{"an old browser, another Origin", map[string]string{"Origin": "https://evil.example"}, 403},
		{"an old browser, its own Origin", map[string]string{"Origin": "http://" + host}, 200},
		{"an Origin that does not parse", map[string]string{"Origin": "http://%zz"}, 403},
		{"not a browser", map[string]string{}, 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// Unpublish, then publish: each is a POST with no body.
			for _, action := range []string{"publish", "unpublish"} {
				if got := send(t, ts, "POST", "/api/pages/hello/"+action, "", c.headers); got != c.want {
					t.Errorf("%s: status %d, want %d", action, got, c.want)
				}
			}
		})
	}

	// Reading is not refused: GET changes nothing.
	cross := map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"}
	if c := send(t, ts, "GET", "/api/pages/hello", "", cross); c != 200 {
		t.Errorf("GET from another site: %d, want 200", c)
	}
	// And the other changes are refused the same way.
	for _, r := range []struct{ method, path, body string }{
		{"POST", "/api/pages", `{"title":"Pwned"}`},
		{"PUT", "/api/pages/hello", `{"frontmatter":{"title":"x"},"body":"x\n"}`},
		{"DELETE", "/api/pages/hello", ""},
		{"POST", "/api/pages/hello/restore", `{"hash":"abcdef1"}`},
		{"POST", "/api/assets?slug=hello", "x"},
	} {
		h := map[string]string{"Content-Type": "application/json"}
		for k, v := range cross {
			h[k] = v
		}
		if c := send(t, ts, r.method, r.path, r.body, h); c != 403 {
			t.Errorf("%s %s from another site: %d, want 403", r.method, r.path, c)
		}
	}
}

// A JSON body has to say it is JSON: a form can send JSON-shaped text as
// text/plain without the browser asking scribe first.
func TestJSONBodiesMustSayTheyAreJSON(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, ct := range []string{"", "text/plain", "application/x-www-form-urlencoded"} {
		h := map[string]string{}
		if ct != "" {
			h["Content-Type"] = ct
		}
		if c := send(t, ts, "POST", "/api/pages", `{"title":"Plain"}`, h); c != 400 {
			t.Errorf("create with Content-Type %q: %d, want 400", ct, c)
		}
	}
	if c := send(t, ts, "POST", "/api/pages", `{"title":"Typed"}`,
		map[string]string{"Content-Type": "application/json; charset=utf-8"}); c != 201 {
		t.Errorf("create with application/json; charset=utf-8: %d, want 201", c)
	}
}

// No other site may frame the editor.
func TestTheEditorCannotBeFramed(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, path := range []string{"/", "/api/pages", "/api/nothing"} {
		req, _ := http.NewRequest("GET", ts.URL+path, nil)
		req.Header.Set("X-Forwarded-User", "alice")
		res, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if got := res.Header.Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s: X-Frame-Options %q", path, got)
		}
		if got := res.Header.Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
			t.Errorf("%s: Content-Security-Policy %q", path, got)
		}
	}
	// Without a sign-in too: the refusal is a page as well.
	res, err := ts.Client().Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("X-Frame-Options") != "DENY" {
		t.Error("an anonymous answer can be framed")
	}
}
