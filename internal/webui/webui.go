// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Package webui serves the editor client (the built web/dist bundle)
// embedded in the binary, so deployment is a single file plus the content
// repo. The bundle is built at development time with npm (see web/) and
// vendored into web/dist; the server never needs node.
package webui

import (
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// Assets returns the embedded client files rooted at the dist directory.
func Assets() (fs.FS, error) {
	return fs.Sub(distFS, "dist")
}

// Handler serves the editor client at the root.
func Handler() (http.Handler, error) {
	return HandlerAt("")
}

// Options says where the editor is mounted and where the client signs
// out.
type Options struct {
	// Base is the URL path prefix the editor is mounted under, like
	// "/scribe"; empty for the root.
	Base string
	// Logout is where the client posts to sign out: the authentication
	// service's /logout, on the editor's own host.  Empty leaves the
	// client's default, /logout.
	Logout string
	// Account is signet's account page, which the user's name links
	// to.  Empty offers no link.
	Account string
}

// HandlerAt serves the editor client as if it were mounted at base, a
// URL path prefix like "/scribe" (empty for the root).
func HandlerAt(base string) (http.Handler, error) {
	return HandlerWith(Options{Base: base})
}

// HandlerWith serves the editor client with the given options.
//
// The built bundle refers to its CSS and JavaScript by absolute paths
// under /assets, and the client asks for /api.  Both are rewritten to
// the prefix here, and the prefix is handed to the client in
// window.SCRIBE_BASE so its API calls follow; the sign-out address goes
// in window.SCRIBE_LOGOUT.  The files themselves are still served from
// the bundle's own /assets paths: the API server strips the prefix
// before routing.
func HandlerWith(opts Options) (http.Handler, error) {
	sub, err := Assets()
	if err != nil {
		return nil, err
	}
	files := http.FileServer(http.FS(sub))
	index, err := fs.ReadFile(sub, "index.html")
	if err != nil {
		return nil, err
	}
	index = indexWith(index, opts)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := strings.TrimPrefix(r.URL.Path, "/")
		if clean == "" {
			clean = "index.html"
		}
		// The index is the rewritten copy, not the file on disk: the
		// bundle's asset links may carry a prefix.
		if clean == "index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(index)
			return
		}
		if f, err := sub.Open(clean); err == nil {
			f.Close()
			if st, err := f.Stat(); err == nil && !st.IsDir() {
				files.ServeHTTP(w, r)
				return
			}
		}
		// SPA fallback.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(index)
	}), nil
}

// indexAt points the built index at a prefix and tells the client where
// it is mounted.
func indexAt(index []byte, base string) []byte {
	return indexWith(index, Options{Base: base})
}

// indexWith rewrites the built index for the options.
//
// The tags are absolute in the bundle, so a <base> element would not
// move them; the two attribute forms are rewritten instead.  The values
// handed to the client are JSON-encoded, which escapes < and >, so none
// can end the script element.
func indexWith(index []byte, opts Options) []byte {
	s := string(index)
	var vars []string
	if opts.Base != "" {
		s = strings.ReplaceAll(s, `href="/assets/`, `href="`+opts.Base+`/assets/`)
		s = strings.ReplaceAll(s, `src="/assets/`, `src="`+opts.Base+`/assets/`)
		vars = append(vars, "window.SCRIBE_BASE="+jsString(opts.Base)+";")
	}
	if opts.Logout != "" {
		vars = append(vars, "window.SCRIBE_LOGOUT="+jsString(opts.Logout)+";")
	}
	if opts.Account != "" {
		vars = append(vars, "window.SCRIBE_ACCOUNT="+jsString(opts.Account)+";")
	}
	if len(vars) == 0 {
		return index
	}
	inject := "<script>" + strings.Join(vars, "") + "</script>"
	if strings.Contains(s, "<head>") {
		s = strings.Replace(s, "<head>", "<head>\n"+inject, 1)
	} else {
		s = inject + s
	}
	return []byte(s)
}

// jsString is a JavaScript string literal for s.
func jsString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
