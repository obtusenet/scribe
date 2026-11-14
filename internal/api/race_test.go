// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"io"
	"log"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/obtusenet/scribe/internal/gitrepo"
)

// Two saves that hold the same etag: one wins, and the other is told
// the page changed.  The check and the write happen together, so both
// cannot pass the check before either writes.
func TestConcurrentSavesWithOneEtag(t *testing.T) {
	ts, _ := newTestServer(t)
	doMap(t, ts, "POST", "/api/pages", map[string]string{"title": "Race"}, "")
	_, doc := doMap(t, ts, "GET", "/api/pages/race", nil, "")
	etag := str(doc["etag"])

	const n = 8
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i], _ = do(t, ts, "PUT", "/api/pages/race", map[string]any{
				"frontmatter": map[string]any{"title": "Race"},
				"body":        "writer " + string(rune('a'+i)) + "\n",
				"commit":      false,
			}, etag)
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		switch c {
		case 200:
			ok++
		case 412:
		default:
			t.Errorf("unexpected status %d", c)
		}
	}
	if ok != 1 {
		t.Errorf("%d saves were accepted with one etag, want 1 (%v)", ok, codes)
	}
}

// Two publishes at once do not build the site at the same time: the
// builds share a temporary directory.
func TestRebuildsDoNotOverlap(t *testing.T) {
	repo, err := gitrepo.Init(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := New(repo, log.New(io.Discard, "", 0))
	var inFlight, overlaps atomic.Int32
	s.Rebuild = func(slug, user string) error {
		if inFlight.Add(1) > 1 {
			overlaps.Add(1)
		}
		time.Sleep(30 * time.Millisecond)
		inFlight.Add(-1)
		return nil
	}
	ts := httptest.NewServer(s.Handler())
	defer ts.Close()
	s.DevUser = "alice"

	slugs := []string{"a", "b", "c", "d"}
	for _, slug := range slugs {
		doMap(t, ts, "POST", "/api/pages", map[string]string{"title": slug}, "")
	}
	var wg sync.WaitGroup
	for _, slug := range slugs {
		wg.Add(1)
		go func(slug string) {
			defer wg.Done()
			do(t, ts, "POST", "/api/pages/"+slug+"/publish", nil, "")
		}(slug)
	}
	wg.Wait()
	if overlaps.Load() != 0 {
		t.Errorf("%d rebuilds ran alongside another", overlaps.Load())
	}
}
