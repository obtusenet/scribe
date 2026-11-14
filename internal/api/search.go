// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"errors"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/obtusenet/scribe/internal/auth"
	"github.com/obtusenet/scribe/internal/page"
)

// The session check.
//
// The proxy in front of the server authenticates the user and sends the
// name in X-Forwarded-User.  The browser also holds the session cookie
// the authentication process gave it, and that cookie is checked
// against the authentication backend.
//
// Every request is checked when its identity is worked out, and a good
// answer is trusted for auth.cache, so a burst of autosaves costs one
// round trip.  Where the answer has to be current — the page list the
// editor loads first, and publishing — it is checked again, with no
// cache.

// requireSession checks the session cookie of a request.  A request
// whose session is not good is refused, with the login page in the
// answer so the editor can send the browser there.
func (s *Server) requireSession(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Validator == nil {
			next(w, r)
			return
		}
		// The fresh answer's role is the one that counts: a role taken
		// away in signet applies to the next publish at once.
		session, err := s.Validator.ValidateNow(r)
		if err == nil {
			next(w, withRole(r, session.Role))
			return
		}
		if s.checkFailed(w, r, err) {
			return
		}
		s.log.Printf("api: %s %s: %v", r.Method, r.URL.Path, err)
		message := "the session is not valid"
		if errors.Is(err, auth.ErrNoCookie) {
			message = "no session cookie"
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{
			"error": message,
			"login": s.AuthRedirect,
		})
	}
}

// The search.
//
// The editor needs to find a page by what is in it.  The index is built
// from the content repository, and it is thrown away when the content
// changes, so it is never stale.

type searchEntry struct {
	slug  string
	title string
	state string
	text  string
}

type searchResult struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	State   string `json:"state"`
	Snippet string `json:"snippet"`
}

// searchIndex holds the text of the pages.  It is thrown away when the
// content changes, so it is never stale.
type searchIndex struct {
	mu      sync.Mutex
	entries []searchEntry
	built   time.Time
}

// invalidate throws the index away, so the next search builds it again.
func (i *searchIndex) invalidate() {
	i.mu.Lock()
	i.entries = nil
	i.built = time.Time{}
	i.mu.Unlock()
}

// get returns the index, building it if it is missing or old.
func (i *searchIndex) get(build func() []searchEntry) []searchEntry {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.entries != nil && time.Since(i.built) < time.Minute {
		return i.entries
	}

	entries := build()
	i.entries = entries
	i.built = time.Now()
	return i.entries
}

// buildSearchIndex reads every page of the content repository.
func (s *Server) buildSearchIndex() []searchEntry {
	entries := []searchEntry{}
	slugs, err := s.repo.List()
	if err != nil {
		return entries
	}
	for _, slug := range slugs {
		raw, err := s.repo.ReadWorking(slug)
		if err != nil {
			continue
		}
		p, err := page.Parse(slug, raw)
		if err != nil {
			continue
		}
		entries = append(entries, searchEntry{
			slug:  slug,
			title: p.Frontmatter.Title,
			state: string(s.repo.State(slug)),
			text:  p.Body,
		})
	}
	return entries
}

// changed throws the search index away, because the content changed.
func (s *Server) changed() {
	s.index.invalidate()
}

// handleSearch finds the pages whose title or text hold every one of
// the words asked for.  A page whose title holds them is found first.
func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeJSON(w, 200, []searchResult{})
		return
	}
	writeJSON(w, 200, s.searchPages(query))
}

// searchPages does the work of handleSearch.
func (s *Server) searchPages(query string) []searchResult {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return []searchResult{}
	}

	type hit struct {
		result    searchResult
		titleHits int
	}
	var hits []hit

	for _, e := range s.index.get(func() []searchEntry { return s.buildSearchIndex() }) {
		title := strings.ToLower(e.title)
		text := strings.ToLower(e.text)
		all := true
		inTitle := 0
		for _, t := range terms {
			switch {
			case strings.Contains(title, t):
				inTitle++
			case strings.Contains(text, t):
			default:
				all = false
			}
			if !all {
				break
			}
		}
		if !all {
			continue
		}
		hits = append(hits, hit{
			result: searchResult{
				Slug:    e.slug,
				Title:   e.title,
				State:   e.state,
				Snippet: snippet(e.text, terms),
			},
			titleHits: inTitle,
		})
	}

	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].titleHits != hits[j].titleHits {
			return hits[i].titleHits > hits[j].titleHits
		}
		return hits[i].result.Slug < hits[j].result.Slug
	})

	out := make([]searchResult, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.result)
		if len(out) == 25 {
			break
		}
	}
	return out
}

// snippet cuts the text of a page around the first word that was
// looked for, so the answer shows what was matched.
//
// It works in characters, not bytes: a cut in the middle of a character
// would answer invalid text.  The text is lowercased a character at a
// time, so positions in the lowered text are positions in the original.
func snippet(text string, terms []string) string {
	flat := []rune(strings.Join(strings.Fields(text), " "))
	low := lowerRunes(flat)
	at := -1
	for _, t := range terms {
		if i := runeIndex(low, lowerRunes([]rune(t))); i >= 0 && (at < 0 || i < at) {
			at = i
		}
	}
	if at < 0 {
		if len(flat) > 160 {
			return string(flat[:160]) + "…"
		}
		return string(flat)
	}
	start := max(at-40, 0)
	end := min(at+120, len(flat))
	out := string(flat[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(flat) {
		out = out + "…"
	}
	return out
}

// lowerRunes lowercases one character at a time, so the result has as
// many characters as the input.
func lowerRunes(rs []rune) []rune {
	out := make([]rune, len(rs))
	for i, r := range rs {
		out[i] = unicode.ToLower(r)
	}
	return out
}

// runeIndex is strings.Index over characters.
func runeIndex(s, sub []rune) int {
	if len(sub) == 0 {
		return -1
	}
	for i := 0; i+len(sub) <= len(s); i++ {
		if slices.Equal(s[i:i+len(sub)], sub) {
			return i
		}
	}
	return -1
}
