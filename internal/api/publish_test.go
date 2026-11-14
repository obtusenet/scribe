// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"bytes"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/gitrepo"
	"github.com/obtusenet/scribe/internal/hooks"
)

// newHookServer starts a test server with: a stub Rebuild recording
// "slug:user" calls, and real hook scripts that append "$SCRIBE_EVENT
// $SCRIBE_SLUG $SCRIBE_USER" lines to <repo>/fired.txt.
func newHookServer(t *testing.T) (ts *httptest.Server, repoDir, artifact string, rebuilds *[]string) {
	t.Helper()
	repoDir = t.TempDir()
	repo, err := gitrepo.Init(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	artifact = filepath.Join(repoDir, "fired.txt")
	if err := os.MkdirAll(filepath.Join(repoDir, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\necho \"$SCRIBE_EVENT $SCRIBE_SLUG $SCRIBE_USER\" >> " + artifact + "\n"
	for _, ev := range []string{"post-publish", "post-unpublish", "post-save", "post-asset-upload", "post-build"} {
		if err := os.WriteFile(filepath.Join(repoDir, "hooks", ev), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := New(repo, log.New(io.Discard, "", 0))
	s.Hooks = hooks.New(repoDir, "/tmp/site-out", log.New(io.Discard, "", 0))
	var calls []string
	s.Rebuild = func(slug, user string) error {
		calls = append(calls, slug+":"+user)
		return nil
	}
	ts = httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, repoDir, artifact, &calls
}

func firedLines(t *testing.T, artifact string) string {
	t.Helper()
	b, err := os.ReadFile(artifact)
	if err != nil {
		return ""
	}
	return string(b)
}

func TestPublishSideEffects(t *testing.T) {
	ts, _, artifact, rebuilds := newHookServer(t)

	if code, _ := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Hooked Page"}, ""); code != 201 {
		t.Fatalf("create: %d", code)
	}

	// publish: rebuild with slug+user, then hook order = post-build then post-publish
	code, doc := doMap(t, ts, "POST", "/api/pages/hooked-page/publish", nil, "")
	if code != 200 || doc["published"] != true {
		t.Fatalf("publish: %d %v", code, doc)
	}
	if _, ok := doc["warning"]; ok {
		t.Errorf("successful rebuild must not set warning: %v", doc)
	}
	if len(*rebuilds) != 1 || (*rebuilds)[0] != "hooked-page:alice" {
		t.Errorf("rebuild calls = %v", *rebuilds)
	}
	got := firedLines(t, artifact)
	if !strings.Contains(got, "post-build hooked-page alice\n") {
		t.Errorf("post-build hook did not fire first: %q", got)
	}
	if !strings.Contains(got, "post-publish hooked-page alice") {
		t.Errorf("post-publish hook did not fire: %q", got)
	}
	// hook order: post-build line must precede post-publish line
	iBuild := strings.Index(got, "post-build")
	iPub := strings.Index(got, "post-publish")
	if iBuild < 0 || iPub < 0 || iBuild > iPub {
		t.Errorf("expected post-build before post-publish:\n%s", got)
	}

	// unpublish fires its own event
	if code, _ = doMap(t, ts, "POST", "/api/pages/hooked-page/unpublish", nil, ""); code != 200 {
		t.Fatalf("unpublish: %d", code)
	}
	if !strings.Contains(firedLines(t, artifact), "post-unpublish hooked-page alice") {
		t.Errorf("post-unpublish did not fire")
	}
}

func TestSaveAndAssetFireEvents(t *testing.T) {
	ts, _, artifact, rebuilds := newHookServer(t)
	_, doc := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Ev One"}, "")
	etag := str(doc["etag"])

	code, _ := doMap(t, ts, "PUT", "/api/pages/ev-one",
		map[string]any{"frontmatter": map[string]any{"title": "Ev One"}, "body": "x\n"}, etag)
	if code != 200 {
		t.Fatalf("put: %d", code)
	}
	if !strings.Contains(firedLines(t, artifact), "post-save ev-one alice") {
		t.Errorf("post-save did not fire")
	}
	// saves must not trigger a site rebuild
	if len(*rebuilds) != 0 {
		t.Errorf("save triggered rebuild: %v", *rebuilds)
	}

	// asset upload event
	if resp := uploadPng(t, ts, "ev-one", "pic.png"); len(resp) == 0 {
		t.Errorf("empty upload response")
	}
	if !strings.Contains(firedLines(t, artifact), "post-asset-upload ev-one alice") {
		t.Errorf("post-asset-upload did not fire")
	}
}

func uploadPng(t *testing.T, ts *httptest.Server, slug, fname string) []byte {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", fname)
	if err != nil {
		t.Fatal(err)
	}
	part.Write([]byte("data"))
	mw.Close()
	req, _ := http.NewRequest("POST", ts.URL+"/api/assets?slug="+slug, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Forwarded-User", "alice")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("asset upload: %d", resp.StatusCode)
	}
	b, _ := io.ReadAll(resp.Body)
	return b
}

func TestRebuildFailureAdvisory(t *testing.T) {
	repoDir := t.TempDir()
	repo, err := gitrepo.Init(repoDir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(repo, log.New(io.Discard, "", 0))
	s.Rebuild = func(slug, user string) error { return errors.New("boom") }
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	code, doc := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Boom Page"}, "")
	if code != 201 {
		t.Fatal(code)
	}
	code, doc = doMap(t, ts, "POST", "/api/pages/boom-page/publish", nil, "")
	if code != 200 {
		t.Fatalf("publish with failing rebuild should still be 200, got %d", code)
	}
	if doc["published"] != true {
		t.Errorf("published must still flip")
	}
	w, _ := doc["warning"].(string)
	if !strings.Contains(w, "boom") {
		t.Errorf("warning should surface rebuild error, got %q", w)
	}
}

// Deleting a page that is on the site rebuilds the site, so the page
// comes off it.  Deleting a draft has nothing to take off.
func TestDeleteRebuildsALivePage(t *testing.T) {
	ts, _, artifact, rebuilds := newHookServer(t)
	doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Live"}, "")
	doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Draft"}, "")
	doMap(t, ts, "POST", "/api/pages/live/publish", nil, "")
	*rebuilds = nil

	if code, _ := doMap(t, ts, "DELETE", "/api/pages/draft", nil, ""); code != 200 {
		t.Fatalf("delete draft: %d", code)
	}
	if len(*rebuilds) != 0 {
		t.Errorf("deleting a draft rebuilt the site: %v", *rebuilds)
	}
	code, resp := doMap(t, ts, "DELETE", "/api/pages/live", nil, "")
	if code != 200 {
		t.Fatalf("delete live: %d", code)
	}
	if len(*rebuilds) != 1 || (*rebuilds)[0] != "live:alice" {
		t.Errorf("rebuild calls = %v", *rebuilds)
	}
	if _, ok := resp["warning"]; ok {
		t.Errorf("a good rebuild set a warning: %v", resp)
	}
	if !strings.HasSuffix(firedLines(t, artifact), "post-build live alice\n") {
		t.Errorf("post-build did not follow the rebuild:\n%s", firedLines(t, artifact))
	}
}

// Renaming a page that is on the site rebuilds it, so the page moves to
// its new address.
func TestRenameRebuildsALivePage(t *testing.T) {
	ts, _, _, rebuilds := newHookServer(t)
	doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Live"}, "")
	doMap(t, ts, "POST", "/api/pages/live/publish", nil, "")
	_, doc := doMap(t, ts, "GET", "/api/pages/live", nil, "")
	*rebuilds = nil

	code, resp := doMap(t, ts, "PUT", "/api/pages/live", map[string]any{
		"frontmatter": map[string]any{"title": "Live"}, "body": "b\n", "slug": "moved",
	}, str(doc["etag"]))
	if code != 200 {
		t.Fatalf("rename: %d %v", code, resp)
	}
	if len(*rebuilds) != 1 || (*rebuilds)[0] != "moved:alice" {
		t.Errorf("rebuild calls = %v", *rebuilds)
	}

	// A plain save of a live page changes nothing on the site.
	_, doc = doMap(t, ts, "GET", "/api/pages/moved", nil, "")
	doMap(t, ts, "PUT", "/api/pages/moved", map[string]any{
		"frontmatter": map[string]any{"title": "Live"}, "body": "c\n",
	}, str(doc["etag"]))
	if len(*rebuilds) != 1 {
		t.Errorf("a plain save rebuilt the site: %v", *rebuilds)
	}
}

// A failed rebuild after a delete is reported, not fatal.
func TestDeleteRebuildFailureIsAWarning(t *testing.T) {
	repo, err := gitrepo.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New(repo, log.New(io.Discard, "", 0))
	fail := false
	s.Rebuild = func(slug, user string) error {
		if fail {
			return errors.New("boom")
		}
		return nil
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()

	doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Live"}, "")
	doMap(t, ts, "POST", "/api/pages/live/publish", nil, "")
	fail = true
	code, resp := doMap(t, ts, "DELETE", "/api/pages/live", nil, "")
	if code != 200 || !strings.Contains(str(resp["warning"]), "boom") {
		t.Errorf("delete: %d %v", code, resp)
	}
}
