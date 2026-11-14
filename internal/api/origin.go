// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"mime"
	"net/http"
	"net/url"
)

// crossOrigin reports whether a request that changes something came
// from another site's page.  A browser sends the editor's sign-in with
// any request to it, a cached basic-auth password included, so without
// this a form on any site could create and publish a page.
//
// It follows the rule of Go 1.25's http.CrossOriginProtection:
//   - GET, HEAD and OPTIONS change nothing, and pass;
//   - Sec-Fetch-Site, which every current browser sends, must be
//     same-origin, or none (typed by the user, or not from a page);
//   - without it, an Origin must name the host the request was sent to;
//   - with neither, the request is not from a browser, and passes.
//
// The Host compared is the one the proxy passes on, so a proxy in front
// of scribe must keep the Host header (Caddy and nginx's FastCGI
// parameters do).  Only a browser too old to send Sec-Fetch-Site needs
// that.
func crossOrigin(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	switch r.Header.Get("Sec-Fetch-Site") {
	case "same-origin", "none":
		return false
	case "":
	default:
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return true
	}
	return u.Host != r.Host
}

// isJSON reports whether a request says its body is JSON.  A form on
// another site can send JSON-shaped text as text/plain without asking
// first; it cannot send application/json without the browser asking
// scribe's permission, which scribe never gives.
func isJSON(r *http.Request) bool {
	t, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && t == "application/json"
}
