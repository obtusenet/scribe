// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"bytes"
	"encoding/json"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obtusenet/scribe/internal/auth"
	"github.com/obtusenet/scribe/internal/auth/authtest"
	"github.com/obtusenet/scribe/internal/gitrepo"
)

// roleServer is an editor whose sessions are checked with a fake signet
// and no cache, so a role set on the fake applies to the next request.
type roleServer struct {
	t      *testing.T
	ts     *httptest.Server
	signet *authtest.Signet
	logs   *bytes.Buffer
}

func newRoleServer(t *testing.T) *roleServer {
	t.Helper()
	signet := authtest.New(t)
	repo, err := gitrepo.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	var mu sync.Mutex
	logger := log.New(writerFunc(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return logs.Write(p)
	}), "", 0)
	s := New(repo, logger)
	s.Validator = auth.New(signet.ValidateURL(), "session", authtest.Key, time.Second, 0, true)
	s.Validator.Log = logger.Printf
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return &roleServer{t: t, ts: ts, signet: signet, logs: logs}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// do makes a request as alice, signed in, with whatever role the fake
// says she has.
func (rs *roleServer) do(method, path string, body any, ifMatch string) (int, map[string]any) {
	rs.t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, rs.ts.URL+path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	res, err := rs.ts.Client().Do(req)
	if err != nil {
		rs.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return res.StatusCode, m
}

func (rs *roleServer) upload(slug string) int {
	rs.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", "a.png")
	part.Write([]byte("data"))
	mw.Close()
	req, _ := http.NewRequest("POST", rs.ts.URL+"/api/assets?slug="+slug, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	res, err := rs.ts.Client().Do(req)
	if err != nil {
		rs.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode
}

// create makes a page as a publisher, whatever the role is now.
func (rs *roleServer) create(slug string, live bool) string {
	rs.t.Helper()
	rs.signet.SetRole("publisher")
	code, doc := rs.do("POST", "/api/pages", map[string]any{"title": slug, "slug": slug}, "")
	if code != 201 {
		rs.t.Fatalf("create %s: %d %v", slug, code, doc)
	}
	if live {
		if code, m := rs.do("POST", "/api/pages/"+slug+"/publish", nil, ""); code != 200 {
			rs.t.Fatalf("publish %s: %d %v", slug, code, m)
		}
	}
	_, doc = rs.do("GET", "/api/pages/"+slug, nil, "")
	return str(doc["etag"])
}

func (rs *roleServer) save(slug, etag, newSlug string) int {
	rs.t.Helper()
	code, _ := rs.do("PUT", "/api/pages/"+slug,
		map[string]any{"frontmatter": map[string]any{"title": slug}, "body": "text", "slug": newSlug}, etag)
	return code
}

// Every cell of the roles table in docs/DESIGN.md, for every role.
func TestWhatEachRoleMayDo(t *testing.T) {
	type want struct{ publisher, editor, contributor int }
	cases := []struct {
		name string
		// setup runs as a publisher; act runs in the role under test.
		setup func(rs *roleServer) string
		act   func(rs *roleServer, etag string) int
		want  want
	}{
		{"list", nil,
			func(rs *roleServer, _ string) int { c, _ := rs.do("GET", "/api/pages", nil, ""); return c },
			want{200, 200, 200}},
		{"search", nil,
			func(rs *roleServer, _ string) int { c, _ := rs.do("GET", "/api/search?q=x", nil, ""); return c },
			want{200, 200, 200}},
		{"create", nil,
			func(rs *roleServer, _ string) int {
				c, _ := rs.do("POST", "/api/pages", map[string]any{"title": "New", "slug": "new"}, "")
				return c
			},
			want{201, 201, 201}},
		{"open (reload from the last save)", func(rs *roleServer) string { return rs.create("p", false) },
			func(rs *roleServer, _ string) int { c, _ := rs.do("GET", "/api/pages/p", nil, ""); return c },
			want{200, 200, 200}},
		{"save", func(rs *roleServer) string { return rs.create("p", false) },
			func(rs *roleServer, etag string) int { return rs.save("p", etag, "") },
			want{200, 200, 200}},
		{"save a live page", func(rs *roleServer) string { return rs.create("p", true) },
			func(rs *roleServer, etag string) int { return rs.save("p", etag, "") },
			want{200, 200, 200}},
		{"history", func(rs *roleServer) string { return rs.create("p", false) },
			func(rs *roleServer, _ string) int { c, _ := rs.do("GET", "/api/pages/p/history", nil, ""); return c },
			want{200, 200, 200}},
		{"load from history", func(rs *roleServer) string { return rs.create("p", false) },
			func(rs *roleServer, _ string) int {
				code, raw := doRawCookie(rs, "/api/pages/p/history")
				if code != 200 {
					return code
				}
				c, _ := rs.do("POST", "/api/pages/p/restore", map[string]any{"hash": firstHash(raw)}, "")
				return c
			},
			want{200, 200, 200}},
		{"upload an image", func(rs *roleServer) string { return rs.create("p", false) },
			func(rs *roleServer, _ string) int { return rs.upload("p") },
			want{200, 200, 200}},
		{"rename a draft", func(rs *roleServer) string { return rs.create("p", false) },
			func(rs *roleServer, etag string) int { return rs.save("p", etag, "q") },
			want{200, 200, 403}},
		{"rename a live page", func(rs *roleServer) string { return rs.create("p", true) },
			func(rs *roleServer, etag string) int { return rs.save("p", etag, "q") },
			want{200, 403, 403}},
		{"delete a draft", func(rs *roleServer) string { return rs.create("p", false) },
			func(rs *roleServer, _ string) int { c, _ := rs.do("DELETE", "/api/pages/p", nil, ""); return c },
			want{200, 200, 403}},
		{"delete a live page", func(rs *roleServer) string { return rs.create("p", true) },
			func(rs *roleServer, _ string) int { c, _ := rs.do("DELETE", "/api/pages/p", nil, ""); return c },
			want{200, 403, 403}},
		{"publish", func(rs *roleServer) string { return rs.create("p", false) },
			func(rs *roleServer, _ string) int { c, _ := rs.do("POST", "/api/pages/p/publish", nil, ""); return c },
			want{200, 403, 403}},
		{"unpublish", func(rs *roleServer) string { return rs.create("p", true) },
			func(rs *roleServer, _ string) int { c, _ := rs.do("POST", "/api/pages/p/unpublish", nil, ""); return c },
			want{200, 403, 403}},
	}
	for _, c := range cases {
		for role, status := range map[string]int{
			"publisher": c.want.publisher, "editor": c.want.editor, "contributor": c.want.contributor,
		} {
			rs := newRoleServer(t)
			etag := ""
			if c.setup != nil {
				etag = c.setup(rs)
			}
			rs.signet.SetRole(role)
			if got := c.act(rs, etag); got != status {
				t.Errorf("%s as %s: %d, want %d", c.name, role, got, status)
			}
		}
	}
}

func doRawCookie(rs *roleServer, path string) (int, string) {
	req, _ := http.NewRequest("GET", rs.ts.URL+path, nil)
	req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	res, err := rs.ts.Client().Do(req)
	if err != nil {
		rs.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// A refused operation changes nothing: the page is where it was, and
// still on the site.
func TestARefusedOperationChangesNothing(t *testing.T) {
	rs := newRoleServer(t)
	etag := rs.create("p", true)
	rs.signet.SetRole("editor")
	if got := rs.save("p", etag, "q"); got != 403 {
		t.Fatalf("rename: %d", got)
	}
	if c, _ := rs.do("DELETE", "/api/pages/p", nil, ""); c != 403 {
		t.Fatalf("delete: %d", c)
	}
	if c, _ := rs.do("POST", "/api/pages/p/unpublish", nil, ""); c != 403 {
		t.Fatalf("unpublish: %d", c)
	}
	code, doc := rs.do("GET", "/api/pages/p", nil, "")
	if code != 200 || str(doc["state"]) != "published" {
		t.Errorf("the page moved or came off the site: %d %v", code, doc["state"])
	}
	if c, _ := rs.do("GET", "/api/pages/q", nil, ""); c != 404 {
		t.Errorf("the rename happened: %d", c)
	}
}

// The 403 names the role and says why, and the refusal is logged.
func TestARefusalSaysWhy(t *testing.T) {
	rs := newRoleServer(t)
	rs.create("p", false)
	rs.signet.SetRole("contributor")
	code, m := rs.do("POST", "/api/pages/p/publish", nil, "")
	if code != 403 || str(m["role"]) != "contributor" || !strings.Contains(str(m["error"]), "publish") {
		t.Errorf("answer = %d %v", code, m)
	}
	if !strings.Contains(rs.logs.String(), "alice (contributor): this role may not publish") {
		t.Errorf("the refusal was not logged:\n%s", rs.logs)
	}
}

// /api/me tells the client the role and what it may do, so the client
// does not restate the table.
func TestMeSaysWhatTheRoleMayDo(t *testing.T) {
	for role, may := range map[string]map[string]bool{
		"publisher":   {"publish": true, "rename": true, "delete": true, "rename_live": true, "delete_live": true},
		"editor":      {"publish": false, "rename": true, "delete": true, "rename_live": false, "delete_live": false},
		"contributor": {"publish": false, "rename": false, "delete": false, "rename_live": false, "delete_live": false},
		"admin":       {"publish": false, "rename": false, "delete": false, "rename_live": false, "delete_live": false},
	} {
		rs := newRoleServer(t)
		rs.signet.SetRole(role)
		code, m := rs.do("GET", "/api/me", nil, "")
		if code != 200 {
			t.Fatalf("%s: %d", role, code)
		}
		wantRole := role
		if role == "admin" {
			wantRole = "contributor"
		}
		if str(m["role"]) != wantRole {
			t.Errorf("%s: role = %v, want %s", role, m["role"], wantRole)
		}
		got, _ := m["may"].(map[string]any)
		for k, v := range may {
			if got[k] != v {
				t.Errorf("%s: may.%s = %v, want %v", role, k, got[k], v)
			}
		}
	}
}

// Without a role claim, a user may do everything, as before roles.
func TestNoRoleClaimIsAPublisher(t *testing.T) {
	rs := newRoleServer(t)
	rs.create("p", false)
	rs.signet.SetClaims(`{}`)
	if c, m := rs.do("POST", "/api/pages/p/publish", nil, ""); c != 200 {
		t.Errorf("publish without a role claim: %d %v", c, m)
	}
	if !strings.Contains(rs.logs.String(), "auth: alice: no role claim: publisher") {
		t.Errorf("the lack of a role was not logged:\n%s", rs.logs)
	}
}

// Without signet there is no claim: a proxy's user is a publisher.
func TestWithoutSignetEveryoneIsAPublisher(t *testing.T) {
	ts, _ := newTestServer(t)
	code, m := doMap(t, ts, "GET", "/api/me", nil, "")
	if code != 200 || str(m["role"]) != "publisher" {
		t.Errorf("/api/me = %d %v", code, m)
	}
	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "P", "slug": "p"}, "")
	if c, m := doMap(t, ts, "POST", "/api/pages/p/publish", nil, ""); c != 200 {
		t.Errorf("publish: %d %v", c, m)
	}
}

// Publishing checks the session with no cache, and the fresh role is the
// one that counts: a role taken away in signet stops the next publish,
// even while a cached answer still says publisher.
func TestARoleTakenAwayStopsTheNextPublish(t *testing.T) {
	signet := authtest.New(t)
	repo, err := gitrepo.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New(repo, log.New(io.Discard, "", 0))
	s.Validator = auth.New(signet.ValidateURL(), "session", authtest.Key, time.Second, time.Hour, true)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	rs := &roleServer{t: t, ts: ts, signet: signet, logs: &bytes.Buffer{}}

	rs.create("p", false)
	signet.SetRole("editor")
	// The cache still says publisher for an ordinary request ...
	if _, m := rs.do("GET", "/api/me", nil, ""); str(m["role"]) != "publisher" {
		t.Fatalf("the cache was not used: %v", m["role"])
	}
	// ... but publishing asks again.
	if c, _ := rs.do("POST", "/api/pages/p/publish", nil, ""); c != 403 {
		t.Errorf("publish after the role was taken away: %d, want 403", c)
	}
}
