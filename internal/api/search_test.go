// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

// The editor searches the pages by what is in them.

// put saves a page the way the editor does, with the etag it needs.
func put(t *testing.T, ts *httptest.Server, slug, title, body string) {
	t.Helper()
	_, page := doMap(t, ts, "GET", "/api/pages/"+slug, nil, "")
	doMap(t, ts, "PUT", "/api/pages/"+slug, map[string]any{
		"frontmatter": map[string]any{"title": title},
		"body":        body,
	}, str(page["etag"]))
}

func searchServer(t *testing.T) *httptest.Server {
	t.Helper()
	ts, _ := newTestServer(t)
	return ts
}

func TestSearchFindsAPageByItsTitle(t *testing.T) {
	ts := searchServer(t)

	// A page, published, with a title and a body.
	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Network design"}, "")
	put(t, ts, "network-design", "Network design", "Routers, switches and the cables between them.\n")

	code, body := doRaw(t, ts, "GET", "/api/search?q=network", "")
	if code != 200 {
		t.Fatalf("search: %d", code)
	}
	if !strings.Contains(body, "network-design") {
		t.Errorf("the page was not found: %s", body)
	}
	if !strings.Contains(body, "Network design") {
		t.Errorf("the title is not in the answer: %s", body)
	}
}

func TestSearchFindsAPageByItsText(t *testing.T) {
	ts := searchServer(t)

	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Services"}, "")
	put(t, ts, "services", "Services", "We look after the firewall and the backups.\n")

	code, body := doRaw(t, ts, "GET", "/api/search?q=firewall", "")
	if code != 200 {
		t.Fatalf("search: %d", code)
	}
	if !strings.Contains(body, "services") {
		t.Errorf("the page was not found: %s", body)
	}
	if !strings.Contains(body, "firewall") {
		t.Errorf("the snippet does not show what was matched: %s", body)
	}
}

func TestSearchNeedsEveryWord(t *testing.T) {
	ts := searchServer(t)

	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Services"}, "")
	put(t, ts, "services", "Services", "We look after the firewall and the backups.\n")

	code, body := doRaw(t, ts, "GET", "/api/search?q=firewall+zebra", "")
	if code != 200 {
		t.Fatalf("search: %d", code)
	}
	if strings.Contains(body, "services") {
		t.Errorf("a page was found without holding every word: %s", body)
	}
}

func TestSearchWithNothingToFind(t *testing.T) {
	ts := searchServer(t)

	code, body := doRaw(t, ts, "GET", "/api/search?q=", "")
	if code != 200 {
		t.Fatalf("search: %d", code)
	}
	if strings.TrimSpace(body) != "[]" {
		t.Errorf("the answer is %s, want an empty list", body)
	}
}

func TestSearchFindsADraft(t *testing.T) {
	ts := searchServer(t)

	// A page that was never published is still in the editor, and the
	// search must find it.
	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Secret plans"}, "")
	put(t, ts, "secret-plans", "Secret plans", "Nothing published here yet.\n")

	code, body := doRaw(t, ts, "GET", "/api/search?q=secret", "")
	if code != 200 {
		t.Fatalf("search: %d", code)
	}
	if !strings.Contains(body, "secret-plans") {
		t.Errorf("the draft was not found: %s", body)
	}
	if !strings.Contains(body, "\"state\":\"draft\"") {
		t.Errorf("the draft is not marked as one: %s", body)
	}
}

func TestTheSearchFollowsAChange(t *testing.T) {
	ts := searchServer(t)

	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Notes"}, "")
	put(t, ts, "notes", "Notes", "Something about penguins.\n")

	code, body := doRaw(t, ts, "GET", "/api/search?q=penguins", "")
	if code != 200 || !strings.Contains(body, "notes") {
		t.Fatalf("the page was not found: %d %s", code, body)
	}

	// Change the page: the search must not keep the old answer.
	put(t, ts, "notes", "Notes", "Something about walruses.\n")

	code, body = doRaw(t, ts, "GET", "/api/search?q=penguins", "")
	if code != 200 {
		t.Fatalf("search: %d", code)
	}
	if strings.Contains(body, "notes") {
		t.Errorf("the index still holds the old text: %s", body)
	}
	code, body = doRaw(t, ts, "GET", "/api/search?q=walruses", "")
	if !strings.Contains(body, "notes") {
		t.Errorf("the new text was not found: %s", body)
	}
}

// A page that was just created is found at once, with no save in
// between: the create changes the content, so the index is rebuilt.
func TestTheSearchFindsANewPage(t *testing.T) {
	ts := searchServer(t)
	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "First"}, "")
	if _, body := doRaw(t, ts, "GET", "/api/search?q=zebra", ""); strings.Contains(body, "zebra") {
		t.Fatalf("found a page that is not there yet: %s", body)
	}
	doMap(t, ts, "POST", "/api/pages", map[string]any{"title": "Zebra crossing"}, "")
	if code, body := doRaw(t, ts, "GET", "/api/search?q=zebra", ""); code != 200 || !strings.Contains(body, "zebra-crossing") {
		t.Errorf("the new page was not found: %d %s", code, body)
	}
}

// A snippet is cut on character boundaries, so a page in a language
// with more than one byte to a character answers valid text.
func TestTheSnippetIsValidText(t *testing.T) {
	text := strings.Repeat("ß日本語é ", 40) + "needle " + strings.Repeat("ÀÉÎÕÜ ", 60)
	for _, terms := range [][]string{{"needle"}, {"nothing"}} {
		got := snippet(text, terms)
		if !utf8.ValidString(got) {
			t.Errorf("snippet for %v is not valid UTF-8: %q", terms, got)
		}
	}
	if got := snippet(text, []string{"needle"}); !strings.Contains(got, "needle") {
		t.Errorf("the snippet does not show the match: %q", got)
	}
	// Lowercasing can change the length of the text: the match is still
	// found where it is.
	odd := strings.Repeat("İ", 50) + " target here"
	if got := snippet(odd, []string{"target"}); !strings.Contains(got, "target") || !utf8.ValidString(got) {
		t.Errorf("snippet = %q", got)
	}
}
