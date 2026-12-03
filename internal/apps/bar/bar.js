// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The apps bar (scribe-serve(8), APPS).  Every app loads it from the
// editor with one tag:
//
//   <script src="/editor/apps/bar.js" defer></script>
//
// It asks the editor which apps this session sees and draws a link to
// each, the current one marked, at the top of the window or on its
// right, as the user last chose (kept in the browser; every app is on
// one host, so one choice for all).  No apps, or no session: no bar.
// Plain script, no module and nothing inline, so a page whose CSP
// allows scripts, styles and images of its own host can load it.
(function () {
  'use strict'
  var me = document.currentScript
  if (!me || document.querySelector('.scribe-appbar')) return
  var src = new URL(me.src, location.href)
  if (src.origin !== location.origin) return
  var base = src.pathname.replace(/\/apps\/bar\.js$/, '')
  var KEY = 'scribe-appbar-side'
  var root = document.documentElement

  function side() {
    try { return localStorage.getItem(KEY) === 'right' ? 'right' : 'top' } catch (e) { return 'top' }
  }

  function place(s) {
    root.classList.toggle('scribe-appbar-top', s === 'top')
    root.classList.toggle('scribe-appbar-right', s === 'right')
  }

  var SVG = 'http://www.w3.org/2000/svg'
  function svg(paths) {
    var el = document.createElementNS(SVG, 'svg')
    el.setAttribute('viewBox', '0 0 20 20')
    el.setAttribute('aria-hidden', 'true')
    paths.forEach(function (p) {
      var x = document.createElementNS(SVG, p[0])
      for (var k in p[1]) x.setAttribute(k, p[1][k])
      el.appendChild(x)
    })
    return el
  }

  // current is the app whose address the page's path starts with,
  // the longest when several do.
  function current(apps) {
    var best = null
    apps.forEach(function (a) {
      var u = a.url.replace(/[?#].*$/, '')
      var dir = u.replace(/[^/]*$/, '')
      if ((location.pathname === u || location.pathname.indexOf(dir) === 0) && (!best || dir.length > best.dir.length)) {
        best = { id: a.id, dir: dir }
      }
    })
    return best && best.id
  }

  function draw(apps) {
    var nav = document.createElement('nav')
    nav.className = 'scribe-appbar'
    nav.setAttribute('aria-label', 'Apps')
    var list = document.createElement('ul')
    var here = current(apps)
    apps.forEach(function (a) {
      var li = document.createElement('li')
      var link = document.createElement('a')
      link.href = a.url
      link.title = a.name
      link.setAttribute('aria-label', a.name)
      if (a.id === here) link.setAttribute('aria-current', 'page')
      if (a.icon) {
        // An SVG is drawn as a mask, in the bar's colour; a picture as
        // it is.  (Set through the CSSOM: a style attribute would need
        // the page's CSP to allow inline styles.)
        var mark = document.createElement('span')
        mark.className = 'scribe-appbar-icon'
        if (a.mask) {
          var u = 'url("' + a.icon.replace(/["\\]/g, '') + '")'
          mark.style.setProperty('-webkit-mask-image', u)
          mark.style.setProperty('mask-image', u)
          mark.classList.add('scribe-appbar-mask')
        } else {
          var img = new Image()
          img.alt = ''
          img.src = a.icon
          mark.appendChild(img)
        }
        link.appendChild(mark)
      } else {
        var letter = document.createElement('span')
        letter.className = 'scribe-appbar-letter'
        letter.textContent = initial(a.name)
        link.appendChild(letter)
      }
      li.appendChild(link)
      list.appendChild(li)
    })
    nav.appendChild(list)

    var move = document.createElement('button')
    move.type = 'button'
    move.className = 'scribe-appbar-move'
    function label() {
      var to = side() === 'top' ? 'the right' : 'the top'
      move.title = 'Move the apps bar to ' + to
      move.setAttribute('aria-label', move.title)
    }
    move.appendChild(svg([
      ['rect', { x: '2.5', y: '3.5', width: '15', height: '13', rx: '1.5', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.5' }],
      ['rect', { class: 'scribe-appbar-top-mark', x: '2.5', y: '3.5', width: '15', height: '4', fill: 'currentColor' }],
      ['rect', { class: 'scribe-appbar-right-mark', x: '13.5', y: '3.5', width: '4', height: '13', fill: 'currentColor' }],
    ]))
    move.addEventListener('click', function () {
      var s = side() === 'top' ? 'right' : 'top'
      try { localStorage.setItem(KEY, s) } catch (e) { /* kept for this page only */ }
      place(s)
      label()
      window.dispatchEvent(new Event('resize'))
    })
    label()
    nav.appendChild(move)
    document.body.appendChild(nav)
    place(side())
    root.classList.add('scribe-appbar-on')
    window.dispatchEvent(new Event('resize'))
  }

  function initial(name) {
    return (name.trim()[0] || '?').toUpperCase()
  }

  function start() {
    var css = document.createElement('link')
    css.rel = 'stylesheet'
    css.href = base + '/apps/bar.css'
    document.head.appendChild(css)
    fetch(base + '/api/apps', { credentials: 'same-origin', headers: { Accept: 'application/json' } })
      .then(function (r) { return r.ok ? r.json() : [] })
      .then(function (apps) { if (Array.isArray(apps) && apps.length > 0) draw(apps) })
      .catch(function () { /* no bar */ })
  }

  // The side is set at once, so the page does not move when the bar
  // comes: the room is taken only once there is a bar (scribe-appbar-on).
  place(side())
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start)
  else start()
})()
