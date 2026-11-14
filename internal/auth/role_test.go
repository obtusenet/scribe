// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package auth

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/obtusenet/scribe/internal/auth/authtest"
)

// Every shape claims.role can take, as signet sends it, and the role
// it gives.
func TestTheRoleComesFromTheClaims(t *testing.T) {
	for _, c := range []struct {
		claims string
		want   Role
		log    string
	}{
		{`{"role":"publisher"}`, RolePublisher, "role publisher"},
		{`{"role":"editor"}`, RoleEditor, "role editor"},
		{`{"role":"contributor"}`, RoleContributor, "role contributor"},
		// Nothing said: nothing taken away.
		{``, RolePublisher, "no role claim"},
		{`{}`, RolePublisher, "no role claim"},
		{`{"role":null}`, RolePublisher, "no role claim"},
		{`{"groups":"editor"}`, RolePublisher, "no role claim"},
		// The key is the singular, as signet's own hook example has it:
		// the plural says nothing.
		{`{"roles":"contributor"}`, RolePublisher, "no role claim"},
		// A role meant but not known: the least.
		{`{"role":"admin"}`, RoleContributor, `unknown role "admin"`},
		{`{"role":"contributer"}`, RoleContributor, `unknown role "contributer"`},
		{`{"role":"Editor"}`, RoleContributor, `unknown role "Editor"`},
		{`{"role":""}`, RoleContributor, `unknown role ""`},
		{`{"role":["publisher"]}`, RoleContributor, `unknown role ["publisher"] (not a string)`},
		{`{"role":7}`, RoleContributor, "unknown role 7 (not a string)"},
		{`{"role":{"x":1}}`, RoleContributor, "not a string"},
	} {
		s := authtest.New(t)
		s.SetClaims(c.claims)
		v := validator(s, 0)
		var logged []string
		v.Log = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
		session, err := v.Validate(withCookie("abc"))
		if err != nil {
			t.Fatalf("%s: %v", c.claims, err)
		}
		if session.Role != c.want {
			t.Errorf("%s: role = %q, want %q", c.claims, session.Role, c.want)
		}
		if len(logged) != 1 || !strings.Contains(logged[0], "alice") || !strings.Contains(logged[0], c.log) {
			t.Errorf("%s: logged %q, want one line naming alice and %q", c.claims, logged, c.log)
		}
	}
}

// The role is logged when signet answers, not for every request the
// cache answers: a burst of autosaves is one line.  ValidateNow asks
// signet, so it is logged again.
func TestTheRoleIsLoggedOncePerAnswer(t *testing.T) {
	s := authtest.New(t)
	s.SetRole("editor")
	v := validator(s, time.Minute)
	var mu sync.Mutex
	n := 0
	v.Log = func(string, ...any) { mu.Lock(); n++; mu.Unlock() }
	for i := 0; i < 5; i++ {
		if _, err := v.Validate(withCookie("abc")); err != nil {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Errorf("logged %d times for one answer from signet, want 1", n)
	}
	if _, err := v.ValidateNow(withCookie("abc")); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("logged %d times after a fresh check, want 2", n)
	}
}

// A role changed in signet takes effect when the cache runs out, and at
// once for a fresh check.
func TestARoleTakenAwayApplies(t *testing.T) {
	s := authtest.New(t)
	v := validator(s, time.Minute)
	if got, _ := v.Validate(withCookie("abc")); got.Role != RolePublisher {
		t.Fatalf("role = %q", got.Role)
	}
	s.SetRole("contributor")
	if got, _ := v.Validate(withCookie("abc")); got.Role != RolePublisher {
		t.Errorf("the cache was not used: role = %q", got.Role)
	}
	if got, _ := v.ValidateNow(withCookie("abc")); got.Role != RoleContributor {
		t.Errorf("a fresh check kept the old role: %q", got.Role)
	}
}
