// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The history of a page: every commit that touched it, and the ability
// to put an earlier version back into the working copy.

// doRaw returns the status and the body of a request.
func doRaw(t *testing.T, ts *httptest.Server, method, path string, ifMatch string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Forwarded-User", "alice")
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	res, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(raw)
}

func TestHistoryAndRestore(t *testing.T) {
	ts, _ := newTestServer(t)

	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Old"}, "")
	slug := created["slug"].(string)

	// Save it, publish it, and change it again: three versions.
	doMap(t, ts, "PUT", "/api/pages/"+slug, map[string]any{
		"frontmatter": map[string]any{"title": "First"},
		"body":        "The first version.\n",
	}, created["etag"].(string))
	code, published := doMap(t, ts, "POST", "/api/pages/"+slug+"/publish", nil, "")
	if code != 200 {
		t.Fatalf("publish: %d", code)
	}
	code, _ = doMap(t, ts, "PUT", "/api/pages/"+slug, map[string]any{
		"frontmatter": map[string]any{"title": "Second"},
		"body":        "The second version.\n",
	}, published["etag"].(string))
	if code != 200 {
		t.Fatalf("save: %d", code)
	}

	// The history.
	code, body := doRaw(t, ts, "GET", "/api/pages/"+slug+"/history", "")
	if code != 200 {
		t.Fatalf("history: %d", code)
	}
	if !strings.Contains(body, "hash") || !strings.Contains(body, "author") {
		t.Errorf("the history is missing its fields: %s", body)
	}
	if n := strings.Count(body, "\"hash\""); n < 3 {
		t.Errorf("the history has %d entries, want at least 3: %s", n, body)
	}

	// The version with the first text.
	first := versionWith(t, ts, slug, body, "The first version.")
	if first == "" {
		t.Fatalf("no hash in the history: %s", body)
	}
	code, version := doRaw(t, ts, "GET", "/api/pages/"+slug+"/history/"+first, "")
	if code != 200 {
		t.Fatalf("version: %d", code)
	}
	if !strings.Contains(version, "The first version.") {
		t.Errorf("the version does not hold the content: %s", version)
	}

	// Restoring it puts it in the working copy.
	code, restored := doMap(t, ts, "POST", "/api/pages/"+slug+"/restore", map[string]any{"hash": first}, "")
	if code != 200 {
		t.Fatalf("restore: %d (%v)", code, restored)
	}
	if !strings.Contains(restored["body"].(string), "The first version.") {
		t.Errorf("the restored page does not hold the old content: %v", restored)
	}
}

// The flow the end-to-end test does: a page is published, changed,
// unpublished, and then an earlier version is restored.
func TestRestoreAfterUnpublish(t *testing.T) {
	ts, _ := newTestServer(t)

	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Old"}, "")
	slug := created["slug"].(string)

	doMap(t, ts, "PUT", "/api/pages/"+slug, map[string]any{
		"frontmatter": map[string]any{"title": "First"},
		"body":        "The first version.\n",
	}, created["etag"].(string))
	code, published := doMap(t, ts, "POST", "/api/pages/"+slug+"/publish", nil, "")
	if code != 200 {
		t.Fatalf("publish: %d", code)
	}
	code, _ = doMap(t, ts, "PUT", "/api/pages/"+slug, map[string]any{
		"frontmatter": map[string]any{"title": "Second"},
		"body":        "The second version.\n",
	}, published["etag"].(string))
	if code != 200 {
		t.Fatalf("save: %d", code)
	}
	code, _ = doMap(t, ts, "POST", "/api/pages/"+slug+"/unpublish", nil, "")
	if code != 200 {
		t.Fatalf("unpublish: %d", code)
	}

	code, body := doRaw(t, ts, "GET", "/api/pages/"+slug+"/history", "")
	if code != 200 {
		t.Fatalf("history: %d", code)
	}
	first := versionWith(t, ts, slug, body, "The first version.")
	if first == "" {
		t.Fatalf("no version holds the first text: %s", body)
	}
	code, restored := doMap(t, ts, "POST", "/api/pages/"+slug+"/restore", map[string]any{"hash": first}, "")
	if code != 200 {
		t.Fatalf("restore: %d (%v)", code, restored)
	}
	if !strings.Contains(restored["body"].(string), "The first version.") {
		t.Errorf("the restored page does not hold the old content: %v", restored)
	}
}

func TestRestoreRejectsABadHash(t *testing.T) {
	ts, _ := newTestServer(t)
	_, created := doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Old"}, "")
	slug := created["slug"].(string)

	for _, bad := range []string{"", "..", "HEAD:pages/x.md", "nothex"} {
		code, _ := doMap(t, ts, "POST", "/api/pages/"+slug+"/restore", map[string]any{"hash": bad}, "")
		if code == 200 {
			t.Errorf("the hash %q was accepted", bad)
		}
	}
}

// firstHash returns the hash of the oldest entry in a history listing:
// a JSON array, newest first.
func firstHash(body string) string {
	var versions []struct {
		Hash string `json:"hash"`
	}
	if err := json.Unmarshal([]byte(body), &versions); err != nil || len(versions) == 0 {
		return ""
	}
	return versions[len(versions)-1].Hash
}

// Whether a page is published is whether it is on the site.  A restored
// version may carry the flag it had when it was live; the page list and
// the page still say what is true now.
func TestPublishedMeansOnTheSite(t *testing.T) {
	ts, _ := newTestServer(t)
	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "P"}, "")
	_, pub := doMap(t, ts, "POST", "/api/pages/p/publish", nil, "")
	doMap(t, ts, "PUT", "/api/pages/p", map[string]any{
		"frontmatter": map[string]any{"title": "P"}, "body": "live edit\n",
	}, str(pub["etag"]))
	doMap(t, ts, "POST", "/api/pages/p/unpublish", nil, "")

	// The save was made while the page was live: its version says so.
	_, body := doRaw(t, ts, "GET", "/api/pages/p/history", "")
	hash := firstHash(body)
	doMap(t, ts, "POST", "/api/pages/p/restore", map[string]any{"hash": hash}, "")

	_, list := doRaw(t, ts, "GET", "/api/pages", "")
	if !strings.Contains(list, `"published":false`) {
		t.Errorf("the list says the page is on the site: %s", list)
	}
	_, doc := doMap(t, ts, "GET", "/api/pages/p", nil, "")
	if fmOf(doc)["published"] != false || doc["state"] != "draft" {
		t.Errorf("the page says it is on the site: %v", doc)
	}
}

// versionWith returns the hash of the newest version in a history
// listing whose content holds text.
func versionWith(t *testing.T, ts *httptest.Server, slug, listing, text string) string {
	t.Helper()
	var versions []struct {
		Hash string `json:"hash"`
	}
	if err := json.Unmarshal([]byte(listing), &versions); err != nil {
		t.Fatalf("history listing: %v", err)
	}
	for _, v := range versions {
		if code, body := doRaw(t, ts, "GET", "/api/pages/"+slug+"/history/"+v.Hash, ""); code == 200 && strings.Contains(body, text) {
			return v.Hash
		}
	}
	return ""
}
