// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/obtusenet/scribe/internal/apps"
	"github.com/obtusenet/scribe/internal/auth"
	"github.com/obtusenet/scribe/internal/auth/authtest"
	"github.com/obtusenet/scribe/internal/gitrepo"
)

// appsServer is an editor under /editor with three apps: the editor
// for everyone, the members' panel for publishers with the claim
// members: admin, and a report for editors.
func appsServer(t *testing.T) (*httptest.Server, *authtest.Signet, string) {
	t.Helper()
	dir := t.TempDir()
	icon := filepath.Join(dir, "members.svg")
	files := map[string]string{
		"members.svg":     `<svg xmlns="http://www.w3.org/2000/svg"/>`,
		"01-editor.yaml":  "name: Editor\nurl: /editor/\n",
		"02-members.yaml": "name: Members\nurl: /membership/admin/\nicon: " + icon + "\nroles: [publisher]\nclaim: {members: admin}\n",
		"03-report.yaml":  "name: Report\nurl: /report/\nroles: [editor]\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	signet := authtest.New(t)
	repo, err := gitrepo.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New(repo, log.New(io.Discard, "", 0))
	s.BasePath = "/editor"
	s.Validator = auth.New(signet.ValidateURL(), "session", authtest.Key, time.Second, 0, true)
	s.Apps = apps.NewDir(dir, nil)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)
	return ts, signet, dir
}

func appsGet(t *testing.T, ts *httptest.Server, path string, signedIn bool) *http.Response {
	t.Helper()
	req, _ := http.NewRequest("GET", ts.URL+path, nil)
	if signedIn {
		req.AddCookie(&http.Cookie{Name: "session", Value: "abc"})
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func appIDs(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	res := appsGet(t, ts, "/editor/api/apps", true)
	var out []map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil || res.StatusCode != 200 {
		t.Fatalf("api/apps: %d %v", res.StatusCode, err)
	}
	var ids []string
	for _, a := range out {
		ids = append(ids, a["id"].(string))
	}
	return strings.Join(ids, " ")
}

// Each session sees the apps its role and claims let it, in order.
func TestAppsByRoleAndClaim(t *testing.T) {
	ts, signet, _ := appsServer(t)
	signet.SetClaims(`{"role": "publisher", "members": "admin"}`)
	if got := appIDs(t, ts); got != "01-editor 02-members" {
		t.Errorf("an administrator sees %q", got)
	}
	signet.SetClaims(`{"role": "publisher"}`)
	if got := appIDs(t, ts); got != "01-editor" {
		t.Errorf("a publisher without the claim sees %q", got)
	}
	signet.SetClaims(`{"role": "editor", "members": ["admin"]}`)
	if got := appIDs(t, ts); got != "01-editor 03-report" {
		t.Errorf("an editor sees %q", got)
	}
	// What the bar is told of an app.
	signet.SetClaims(`{"role": "publisher", "members": "admin"}`)
	res := appsGet(t, ts, "/editor/api/apps", true)
	var out []map[string]any
	json.NewDecoder(res.Body).Decode(&out)
	if m := out[1]; m["name"] != "Members" || m["url"] != "/membership/admin/" || m["icon"] != "/editor/apps/02-members/icon" || m["mask"] != true {
		t.Errorf("members: %v", m)
	}
	if out[0]["icon"] != "" {
		t.Errorf("an app with no icon has %q", out[0]["icon"])
	}
}

// The icon, to a session that sees its app; the bar's files; nothing
// without a session.
func TestAppsIconAndBar(t *testing.T) {
	ts, signet, _ := appsServer(t)
	signet.SetClaims(`{"role": "publisher", "members": "admin"}`)
	res := appsGet(t, ts, "/editor/apps/02-members/icon", true)
	body, _ := io.ReadAll(res.Body)
	h := res.Header
	if res.StatusCode != 200 || h.Get("Content-Type") != "image/svg+xml" || h.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.HasPrefix(h.Get("Content-Security-Policy"), "sandbox") || !strings.Contains(string(body), "<svg") {
		t.Errorf("icon: %d %v %q", res.StatusCode, h, body)
	}
	signet.SetClaims(`{"role": "publisher"}`)
	if res := appsGet(t, ts, "/editor/apps/02-members/icon", true); res.StatusCode != 404 {
		t.Errorf("the icon of an app not seen: %d", res.StatusCode)
	}
	for file, ct := range map[string]string{"bar.js": "text/javascript; charset=utf-8", "bar.css": "text/css; charset=utf-8"} {
		res := appsGet(t, ts, "/editor/apps/"+file, true)
		if res.StatusCode != 200 || res.Header.Get("Content-Type") != ct {
			t.Errorf("%s: %d %s", file, res.StatusCode, res.Header.Get("Content-Type"))
		}
	}
	if res := appsGet(t, ts, "/editor/apps/other.js", true); res.StatusCode != 404 {
		t.Errorf("another file: %d", res.StatusCode)
	}
	for _, p := range []string{"/editor/api/apps", "/editor/apps/bar.js", "/editor/apps/02-members/icon"} {
		if res := appsGet(t, ts, p, false); res.StatusCode != 401 {
			t.Errorf("%s without a session: %d", p, res.StatusCode)
		}
	}
}

// A drop-in added or removed shows at the next request.
func TestAppsFollowTheDirectory(t *testing.T) {
	ts, signet, dir := appsServer(t)
	signet.SetClaims(`{"role": "contributor"}`)
	if got := appIDs(t, ts); got != "01-editor" {
		t.Fatalf("a contributor sees %q", got)
	}
	os.WriteFile(filepath.Join(dir, "04-help.yaml"), []byte("name: Help\nurl: /help/\n"), 0o644)
	if got := appIDs(t, ts); got != "01-editor 04-help" {
		t.Errorf("added: %q", got)
	}
	os.Remove(filepath.Join(dir, "01-editor.yaml"))
	if got := appIDs(t, ts); got != "04-help" {
		t.Errorf("removed: %q", got)
	}
}
