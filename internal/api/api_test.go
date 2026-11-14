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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/obtusenet/scribe/internal/gitrepo"
	"github.com/obtusenet/scribe/internal/version"
)

func newTestServer(t *testing.T) (*httptest.Server, *gitrepo.Repo) {
	t.Helper()
	dir := t.TempDir()
	repo, err := gitrepo.Init(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := New(repo, log.New(io.Discard, "", 0))
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, repo
}

// do performs a JSON request with the required identity header.
func do(t *testing.T, ts *httptest.Server, method, path string, body any, ifMatch string) (int, []byte) {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, ts.URL+path, rdr)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-Forwarded-User", "alice")
	if ifMatch != "" {
		req.Header.Set("If-Match", ifMatch)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, out
}

func doMap(t *testing.T, ts *httptest.Server, method, path string, body any, ifMatch string) (int, map[string]any) {
	t.Helper()
	code, raw := do(t, ts, method, path, body, ifMatch)
	var m map[string]any
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatalf("%s %s: non-object JSON: %v in %q", method, path, err, raw)
		}
	}
	return code, m
}

func str(v any) string { s, _ := v.(string); return s }

func fmOf(m map[string]any) map[string]any {
	fm, _ := m["frontmatter"].(map[string]any)
	return fm
}

func TestAuthRequired(t *testing.T) {
	ts, _ := newTestServer(t)
	req, _ := http.NewRequest("GET", ts.URL+"/api/pages", nil)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("missing identity header: got %d, want 401", resp.StatusCode)
	}
}

// The editor shows the version of the server at the foot of the sidebar.
func TestServerVersion(t *testing.T) {
	ts, _ := newTestServer(t)
	code, body := doRaw(t, ts, "GET", "/api/version", "")
	if code != 200 {
		t.Fatalf("version: %d", code)
	}
	if !strings.Contains(body, "\"version\"") {
		t.Errorf("the answer has no version: %s", body)
	}
	if !strings.Contains(body, version.Version) {
		t.Errorf("the version is %s, want %s", body, version.Version)
	}
}

// The editor shows the name of the user at the foot of the sidebar.
func TestTheCurrentUser(t *testing.T) {
	ts, _ := newTestServer(t)

	code, body := doMap(t, ts, "GET", "/api/me", nil, "")
	if code != 200 {
		t.Fatalf("me: %d", code)
	}
	if str(body["user"]) != "alice" {
		t.Errorf("user = %q, want alice", str(body["user"]))
	}
}

func TestCreateGetPutPublishDelete(t *testing.T) {
	ts, _ := newTestServer(t)

	code, doc := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Hello World!"}, "")
	if code != http.StatusCreated {
		t.Fatalf("create: %d %v", code, doc)
	}
	if str(doc["slug"]) != "hello-world" {
		t.Errorf("slug = %q, want hello-world", doc["slug"])
	}
	if fmOf(doc)["published"] != false {
		t.Errorf("new page must be unpublished")
	}
	if fmOf(doc)["title"] != "Hello World!" {
		t.Errorf("title not stored")
	}
	etag1 := str(doc["etag"])

	// GET one
	code, doc = doMap(t, ts, "GET", "/api/pages/hello-world", nil, "")
	if code != 200 || str(doc["etag"]) != etag1 || doc["body"] != "" {
		t.Fatalf("get: %d %v", code, doc)
	}

	// PUT with correct etag
	newFM := map[string]any{"title": "Hello World!", "description": "hi"}
	body := map[string]any{"frontmatter": newFM, "body": "Fresh content\n"}
	code, doc = doMap(t, ts, "PUT", "/api/pages/hello-world", body, etag1)
	if code != 200 {
		t.Fatalf("put: %d %v", code, doc)
	}
	etag2 := str(doc["etag"])
	if etag2 == etag1 {
		t.Error("etag must change after save")
	}
	if doc["body"] != "Fresh content\n" {
		t.Errorf("body round trip: %v", doc["body"])
	}
	// server-managed fields: published preserved (was false), updated set
	if fmOf(doc)["published"] != false {
		t.Errorf("save must not change published")
	}
	if str(fmOf(doc)["updated"]) == "" || str(fmOf(doc)["updated"]) == "0001-01-01T00:00:00Z" {
		t.Error("updated should be server-set")
	}

	// PUT with stale etag -> 412 with current embedded
	code, conf := doMap(t, ts, "PUT", "/api/pages/hello-world", body, etag1)
	if code != http.StatusPreconditionFailed {
		t.Fatalf("stale etag: %d", code)
	}
	cur, _ := conf["current"].(map[string]any)
	if cur == nil || str(cur["etag"]) != etag2 {
		t.Errorf("412 must embed current doc: %v", conf)
	}

	// PUT without If-Match -> 428
	code, _ = doMap(t, ts, "PUT", "/api/pages/hello-world", body, "")
	if code != http.StatusPreconditionRequired {
		t.Errorf("missing If-Match: %d, want 428", code)
	}

	// publish / unpublish
	code, doc = doMap(t, ts, "POST", "/api/pages/hello-world/publish", nil, "")
	if code != 200 || doc["published"] != true {
		t.Fatalf("publish: %d %v", code, doc)
	}
	code, doc = doMap(t, ts, "GET", "/api/pages/hello-world", nil, "")
	if fmOf(doc)["published"] != true {
		t.Errorf("published flag not persisted")
	}
	code, doc = doMap(t, ts, "POST", "/api/pages/hello-world/unpublish", nil, "")
	if code != 200 || doc["published"] != false {
		t.Fatalf("unpublish: %d %v", code, doc)
	}

	// list contains the page
	code, raw := do(t, ts, "GET", "/api/pages", nil, "")
	var list []map[string]any
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatal(err)
	}
	if code != 200 || len(list) != 1 || list[0]["slug"] != "hello-world" {
		t.Fatalf("list: %d %s", code, raw)
	}

	// delete
	code, _ = do(t, ts, "DELETE", "/api/pages/hello-world", nil, "")
	if code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if code, _ = do(t, ts, "GET", "/api/pages/hello-world", nil, ""); code != 404 {
		t.Errorf("get after delete: %d, want 404", code)
	}
}

func TestCreateSlugUniquification(t *testing.T) {
	ts, _ := newTestServer(t)
	code, doc := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Same Title"}, "")
	if code != 201 || str(doc["slug"]) != "same-title" {
		t.Fatalf("first: %d %v", code, doc)
	}
	_, doc = doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Same Title"}, "")
	if str(doc["slug"]) != "same-title-2" {
		t.Errorf("second slug = %q", doc["slug"])
	}
	_, doc = doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "!!!"}, "")
	if !regexp.MustCompile(`^page(-\d+)?$`).MatchString(str(doc["slug"])) {
		t.Errorf("fallback slug = %q", doc["slug"])
	}
}

func TestEmptyTitleRejected(t *testing.T) {
	ts, _ := newTestServer(t)
	code, _ := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "  "}, "")
	if code != http.StatusBadRequest {
		t.Errorf("empty title: %d, want 400", code)
	}
}

func TestBadSlugsAndTraversalRejected(t *testing.T) {
	ts, _ := newTestServer(t)
	for _, bad := range []string{"/api/pages/BAD_SLUG", "/api/pages/a%20b", "/api/pages/UPPER"} {
		code, _ := do(t, ts, "GET", bad, nil, "")
		if code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", bad, code)
		}
	}
	// traversal attempts must not be served (400 via validation or 404 via mux cleaning)
	for _, trav := range []string{"/api/pages/..%2f..%2fetc", "/api/pages/%2e%2e/passwd"} {
		code, body := do(t, ts, "GET", trav, nil, "")
		if code == 200 || bytes.Contains(body, []byte("root:")) {
			t.Errorf("traversal %s: code=%d body=%q", trav, code, body)
		}
	}
}

func TestPublishUnknownPage(t *testing.T) {
	ts, _ := newTestServer(t)
	code, _ := doMap(t, ts, "POST", "/api/pages/ghost/publish", nil, "")
	if code != http.StatusNotFound {
		t.Errorf("publish ghost: %d, want 404", code)
	}
}

func TestAssetUpload(t *testing.T) {
	ts, repo := newTestServer(t)
	if code, _ := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "With Pic"}, ""); code != 201 {
		t.Fatalf("setup create: %d", code)
	}

	upload := func(slug, fname string, content []byte) (int, map[string]any) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, err := mw.CreateFormFile("file", fname)
		if err != nil {
			t.Fatal(err)
		}
		part.Write(content)
		mw.Close()
		req, _ := http.NewRequest("POST", ts.URL+"/api/assets?slug="+slug, &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-Forwarded-User", "alice")
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	code, out := upload("with-pic", "Picture ONE.png", []byte("fake-png-bytes"))
	if code != 200 {
		t.Fatalf("upload: %d %v", code, out)
	}
	path := str(out["path"])
	if !regexp.MustCompile(`^/assets/with-pic/[0-9a-f]{8}-picture-one\.png$`).MatchString(path) {
		t.Errorf("asset path = %q", path)
	}
	repoPath := filepath.Join(repo.Dir(), "assets", "with-pic")
	entries, _ := os.ReadDir(repoPath)
	if len(entries) != 1 {
		t.Fatalf("asset not in repo: %v", entries)
	}
	// same bytes -> same hash prefix -> same name (dedup, no collision churn)
	_, out2 := upload("with-pic", "Picture ONE.png", []byte("fake-png-bytes"))
	if str(out2["path"]) != path {
		t.Errorf("identical upload should reuse name: %q vs %q", out2["path"], path)
	}

	if code, _ := upload("with-pic", "evil.exe", []byte("x")); code != http.StatusBadRequest {
		t.Errorf("bad extension: %d, want 400", code)
	}
	if code, _ := upload("ghost", "ok.png", []byte("x")); code != http.StatusNotFound {
		t.Errorf("unknown slug: %d, want 404", code)
	}

	// oversize upload -> 413
	big := make([]byte, 11<<20)
	code, _ = upload("with-pic", "big.png", big)
	if code != http.StatusRequestEntityTooLarge {
		t.Errorf("oversize: %d, want 413", code)
	}
}

func TestPutTitleRequired(t *testing.T) {
	ts, _ := newTestServer(t)
	_, doc := doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "T One"}, "")
	etag := str(doc["etag"])
	code, _ := doMap(t, ts, "PUT", "/api/pages/t-one",
		map[string]any{"frontmatter": map[string]any{"title": ""}, "body": "x"}, etag)
	if code != http.StatusBadRequest {
		t.Errorf("empty title on PUT: %d, want 400", code)
	}
}

// An uploaded file is served so that it cannot act on the editor: an
// SVG may carry script, and opening one directly must run nothing.
func TestPageAssetsAreSandboxed(t *testing.T) {
	ts, repo := newTestServer(t)
	doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Pic"}, "")
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if err := repo.WriteAsset("pic", "abcd1234-x.svg", svg, "asset", "alice"); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest("GET", ts.URL+"/assets/pic/abcd1234-x.svg", nil)
	req.Header.Set("X-Forwarded-User", "alice")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("status %d", res.StatusCode)
	}
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("Content-Security-Policy = %q", csp)
	}
	if got := res.Header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options = %q", got)
	}
}
