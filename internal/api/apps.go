// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/obtusenet/scribe/internal/apps"
)

// The apps bar (scribe-serve(8), APPS): the apps of the drop-in
// directory a session may see, their icons, and the bar's script and
// style, which the editor and every other app load.

type appOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	// Icon is the icon's address, "" for an app with none.
	Icon string `json:"icon"`
	// Mask: the icon is an SVG, which the bar draws in its own
	// colour; a picture is shown as it is.
	Mask bool `json:"mask"`
}

// visibleApps are the apps the request's session sees, in order.
func (s *Server) visibleApps(r *http.Request) []apps.App {
	if s.Apps == nil {
		return nil
	}
	role, claims := string(roleFrom(r)), claimsFrom(r)
	var out []apps.App
	for _, a := range s.Apps.Apps() {
		if a.Visible(role, claims) {
			out = append(out, a)
		}
	}
	return out
}

func (s *Server) handleApps(w http.ResponseWriter, r *http.Request) {
	out := []appOut{}
	for _, a := range s.visibleApps(r) {
		o := appOut{ID: a.ID, Name: a.Name, URL: a.URL}
		if a.Icon != "" {
			o.Icon = s.BasePath + "/apps/" + a.ID + "/icon"
			o.Mask = strings.EqualFold(filepath.Ext(a.Icon), ".svg")
		}
		out = append(out, o)
	}
	writeJSON(w, http.StatusOK, out)
}

// iconTypes are the icons' types, by extension.
var iconTypes = map[string]string{
	".svg": "image/svg+xml", ".png": "image/png", ".jpg": "image/jpeg",
	".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp",
}

// handleAppIcon serves an app's icon, to a session that sees the app.
func (s *Server) handleAppIcon(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	for _, a := range s.visibleApps(r) {
		if a.ID != id || a.Icon == "" {
			continue
		}
		b, err := os.ReadFile(a.Icon)
		if err != nil {
			s.log.Printf("apps: %s: %v", a.Icon, err)
			http.NotFound(w, r)
			return
		}
		h := w.Header()
		h.Set("Content-Type", iconTypes[strings.ToLower(filepath.Ext(a.Icon))])
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "private, max-age=3600")
		// An SVG opened on its own runs nothing, as the uploads.
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
		w.Write(b)
		return
	}
	http.NotFound(w, r)
}

// handleAppBar serves bar.js and bar.css.
func (s *Server) handleAppBar(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("file")
	if name != "bar.js" && name != "bar.css" {
		http.NotFound(w, r)
		return
	}
	b, err := apps.Bar.ReadFile("bar/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := "text/javascript; charset=utf-8"
	if strings.HasSuffix(name, ".css") {
		ct = "text/css; charset=utf-8"
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-cache")
	w.Write(b)
}
