// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The docs theme: the colour scheme toggle, the search box, and the
// table of contents and heading links of a page.
(function () {
	"use strict";
	var root = document.documentElement;

	// Light, dark, or whatever the system says.  The choice is kept in
	// this browser; the head of each page applies it before the page is
	// drawn, so there is no flash of the other scheme.
	var KEY = "theme";
	var ORDER = ["system", "light", "dark"];
	var NAMES = { system: "Auto", light: "Light", dark: "Dark" };
	var mode = "system";
	try { mode = localStorage.getItem(KEY) || "system"; } catch (e) { /* none kept */ }
	if (ORDER.indexOf(mode) < 0) mode = "system";

	// The icon says which scheme is in force: a half-filled circle for
	// the system's, a sun for light, a moon for dark.  It is drawn in the
	// button's own colour.
	var ICONS = {
		system: '<circle cx="8" cy="8" r="6.25" fill="none" stroke="currentColor" stroke-width="1.5"/>' +
			'<path d="M8 1.75a6.25 6.25 0 0 1 0 12.5z" fill="currentColor"/>',
		light: '<circle cx="8" cy="8" r="3" fill="currentColor"/>' +
			'<path d="M8 .75v1.5M8 13.75v1.5M.75 8h1.5M13.75 8h1.5M2.87 2.87l1.06 1.06M12.07 12.07l1.06 1.06' +
			'M2.87 13.13l1.06-1.06M12.07 3.93l1.06-1.06" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/>',
		dark: '<path d="M13.6 10.1A6 6 0 0 1 5.9 2.4a6 6 0 1 0 7.7 7.7z" fill="currentColor"/>'
	};
	var toggle = document.querySelector("[data-theme-toggle]");
	function show() {
		toggle.innerHTML = '<svg class="scheme-icon" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true" focusable="false">' +
			ICONS[mode] + "</svg><span>" + NAMES[mode] + "</span>";
		toggle.setAttribute("aria-label", "Colour scheme: " + NAMES[mode] + ". Change it");
	}
	if (toggle) {
		show();
		toggle.hidden = false;
		toggle.addEventListener("click", function () {
			mode = ORDER[(ORDER.indexOf(mode) + 1) % ORDER.length];
			if (mode === "system") delete root.dataset.theme;
			else root.dataset.theme = mode;
			try {
				if (mode === "system") localStorage.removeItem(KEY);
				else localStorage.setItem(KEY, mode);
			} catch (e) { /* the choice lasts this page only */ }
			show();
		});
	}

	// The search box shows only when the site has an index, which the
	// post-build-search-index hook writes (one per level, in its
	// directory).  site-search.js does the rest.
	var search = document.querySelector("[data-search]");
	if (search && window.fetch) {
		search.addEventListener("submit", function (ev) { ev.preventDefault(); });
		// The index of the tree the page is in: a level has its own.
		var box = search.querySelector("[data-site-search-index]");
		var index = (box && box.getAttribute("data-site-search-index")) || "/search-index.json";
		fetch(index, { method: "HEAD" }).then(function (r) {
			if (r.ok) search.hidden = false;
		}, function () {});
	}

	// A link beside each section heading, to copy or share.
	var heads = document.querySelectorAll(".doc h2[id], .doc h3[id]");
	Array.prototype.forEach.call(heads, function (h) {
		h.setAttribute("data-text", h.textContent);
		var a = document.createElement("a");
		a.className = "anchor";
		a.href = "#" + h.id;
		a.setAttribute("aria-label", "Link to this section");
		a.textContent = "#";
		h.appendChild(a);
	});

	// The table of contents: the page's sections, when it has at least
	// two.  Without JavaScript there is none, and nothing is missing.
	var toc = document.querySelector("[data-toc]");
	if (toc && heads.length >= 2) {
		var list = toc.querySelector("ol");
		Array.prototype.forEach.call(heads, function (h) {
			var li = document.createElement("li");
			li.className = h.tagName === "H3" ? "sub" : "";
			var a = document.createElement("a");
			a.href = "#" + h.id;
			a.textContent = h.getAttribute("data-text");
			li.appendChild(a);
			list.appendChild(li);
		});
		toc.hidden = false;
	}
})();
