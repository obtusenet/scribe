// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// site-search.js: search the site in the browser.
//
// post-build-search-index writes /search-index.json, one entry per
// published page.  This downloads it the first time the box is used and
// shows the pages in which every word typed appears, titles first.
// Copy it to the theme's static/ (the example themes have it) and put
// in a template:
//
//   <input type="search" data-site-search placeholder="Search">
//   <ul data-site-search-results></ul>
//   <script src="/site-search.js" defer></script>
//
// Nothing else is needed; style the list as the theme likes.
//
// On a site with membership levels, each level's directory has its own
// index, with the level's pages as well as the public ones.  The box
// names the index to load, the one of the tree the page is in:
//
//   <input type="search" data-site-search
//          data-site-search-index="{{template "home" .}}search-index.json">
//
// Without the attribute it loads /search-index.json.

(function () {
	"use strict";

	var input = document.querySelector("[data-site-search]");
	var list = document.querySelector("[data-site-search-results]");
	if (!input || !list) return;
	var index = null;

	function load() {
		if (index) return Promise.resolve(index);
		return fetch(input.getAttribute("data-site-search-index") || "/search-index.json")
			.then(function (r) {
				if (!r.ok) throw new Error("no search index");
				return r.json();
			})
			.then(function (data) { index = data; return data; });
	}

	// 0 if a word is missing, more when the words are in the title.
	function score(entry, words) {
		var title = entry.title.toLowerCase(), text = entry.text.toLowerCase();
		var s = 1;
		for (var i = 0; i < words.length; i++) {
			if (title.indexOf(words[i]) >= 0) s++;
			else if (text.indexOf(words[i]) < 0) return 0;
		}
		return s;
	}

	function show(entries) {
		list.textContent = "";
		entries.forEach(function (e) {
			var li = document.createElement("li");
			var a = document.createElement("a");
			a.href = e.url;
			a.textContent = e.title || e.url;
			li.appendChild(a);
			// A page for members: marked, as the theme's lists mark it.
			if (e.members) {
				var m = document.createElement("span");
				m.className = "members-mark";
				m.textContent = "Members";
				li.appendChild(document.createTextNode(" "));
				li.appendChild(m);
			}
			list.appendChild(li);
		});
	}

	var timer;
	input.addEventListener("input", function () {
		clearTimeout(timer);
		timer = setTimeout(function () {
			var words = input.value.toLowerCase().split(/\s+/).filter(Boolean);
			if (!words.length) { show([]); return; }
			load().then(function (all) {
				var hits = all
					.map(function (e) { return { e: e, s: score(e, words) }; })
					.filter(function (h) { return h.s > 0; })
					.sort(function (a, b) { return b.s - a.s; })
					.slice(0, 20)
					.map(function (h) { return h.e; });
				show(hits);
			}, function () { show([]); });
		}, 150);
	});
})();
