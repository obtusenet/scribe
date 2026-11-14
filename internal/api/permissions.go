// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"context"
	"net/http"

	"github.com/obtusenet/scribe/internal/auth"
)

// The roles.
//
// signet says who a user is and, in claims.role, what they are; auth
// turns that into a Role.  What a role may do is decided here, in one
// table, and nowhere else: the editor asks /api/me rather than restating
// it.
//
// Everybody may read, create, save, reload, restore from the history
// and upload images.  What is held back is what changes the site or
// takes a page away.

// permissions is what a role may do beyond writing pages.
type permissions struct {
	// Publish puts a page on the site or takes it off.
	Publish bool `json:"publish"`
	// Rename changes the slug of a page that is not on the site.
	Rename bool `json:"rename"`
	// Delete removes a page that is not on the site.
	Delete bool `json:"delete"`
	// RenameLive renames a page that is on the site: it moves there.
	RenameLive bool `json:"rename_live"`
	// DeleteLive deletes a page that is on the site: it comes off.
	DeleteLive bool `json:"delete_live"`
}

func permissionsOf(role auth.Role) permissions {
	switch role {
	case auth.RolePublisher:
		return permissions{Publish: true, Rename: true, Delete: true, RenameLive: true, DeleteLive: true}
	case auth.RoleEditor:
		return permissions{Rename: true, Delete: true}
	default:
		// A contributor, and anything auth did not name: the least.
		return permissions{}
	}
}

const roleKey ctxKey = 3

// withRole carries the role of the request's user.
func withRole(r *http.Request, role auth.Role) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), roleKey, role))
}

// roleFrom is the role of the request's user.  A request that carries
// none was not checked with signet, which has nothing to say about
// roles: publisher.
func roleFrom(r *http.Request) auth.Role {
	if role, ok := r.Context().Value(roleKey).(auth.Role); ok && role != "" {
		return role
	}
	return auth.RolePublisher
}

func mayFrom(r *http.Request) permissions { return permissionsOf(roleFrom(r)) }

// forbid refuses an operation the user's role does not allow.
func (s *Server) forbid(w http.ResponseWriter, r *http.Request, message string) {
	role := roleFrom(r)
	s.log.Printf("api: %s %s: %s (%s): %s", r.Method, r.URL.Path, userFrom(r), role, message)
	writeJSON(w, http.StatusForbidden, map[string]string{"error": message, "role": string(role)})
}
