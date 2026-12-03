// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

package api

import (
	"net/http"

	"github.com/obtusenet/scribe/internal/addons"
)

// handleAddons answers what the site's add-ons add to the page details
// (scribe-addons(5), FIELDS): the add-on that serves the restricted
// pages, "" when none does, and every field, in the add-ons' order.
// The editor asks each field's choices and info of the add-on itself.
func (s *Server) handleAddons(w http.ResponseWriter, r *http.Request) {
	set, err := addons.Load(s.repo.Dir())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := struct {
		Restricted string         `json:"restricted"`
		Fields     []addons.Field `json:"fields"`
	}{Fields: []addons.Field{}}
	if a := set.Restricted(); a != nil {
		out.Restricted = a.Name
	}
	for _, a := range set.List {
		out.Fields = append(out.Fields, a.Fields...)
	}
	writeJSON(w, http.StatusOK, out)
}
