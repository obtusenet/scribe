// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT
//
// The reader's colour scheme (scribe-themes(5), DARK AND LIGHT): a
// choice kept in localStorage is applied before the page is drawn, so
// there is no flash of the other scheme.  Loaded at the top of the head,
// without defer, from a file rather than inline, so a site may send
// Content-Security-Policy: script-src 'self'.
//
// The same file is in every theme that ships with scribe and has the
// colour scheme button.
try {
	var t = localStorage.getItem("theme");
	if (t === "light" || t === "dark") document.documentElement.dataset.theme = t;
} catch (e) { /* none kept */ }
