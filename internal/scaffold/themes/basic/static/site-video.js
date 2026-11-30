// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT
//
// Videos (scribe-themes(5), VIDEO).  The build writes a video as a link
// in a <figure class="video">, with the player's address in
// data-video-embed.  This turns each into a Play button: nothing is
// loaded from the provider until the reader presses it, and then the
// player is put in its place.  Without this script the link stays, and
// opens the video at the provider.
//
// The same file is in every theme that ships with scribe.
(function () {
  'use strict'
  var PLAYERS = { 'www.youtube-nocookie.com': 'YouTube', 'player.vimeo.com': 'Vimeo' }

  function player(fig) {
    var link = fig.querySelector('a')
    var embed
    try {
      embed = new URL(fig.getAttribute('data-video-embed') || '')
    } catch (e) {
      return
    }
    // Only a player scribe writes the address of.
    var provider = PLAYERS[embed.host]
    if (!link || embed.protocol !== 'https:' || !provider) return
    var title = link.textContent

    var button = document.createElement('button')
    button.type = 'button'
    button.className = 'video-play'
    button.setAttribute('aria-label', 'Play the video: ' + title + ' (from ' + provider + ')')
    var icon = document.createElement('span')
    icon.className = 'video-play-icon'
    icon.setAttribute('aria-hidden', 'true')
    var name = document.createElement('span')
    name.className = 'video-title'
    name.textContent = title
    var from = document.createElement('span')
    from.className = 'video-from'
    from.textContent = 'Plays from ' + provider
    button.append(icon, name, from)

    button.addEventListener('click', function () {
      embed.searchParams.set('autoplay', '1')
      var frame = document.createElement('iframe')
      frame.src = embed.href
      frame.title = title
      frame.allow = 'autoplay; fullscreen; picture-in-picture; encrypted-media'
      frame.allowFullscreen = true
      frame.referrerPolicy = 'strict-origin-when-cross-origin'
      button.replaceWith(frame)
      frame.focus()
    })
    fig.classList.add('video-ready')
    fig.prepend(button)
  }

  function start() {
    var figs = document.querySelectorAll('figure.video[data-video-embed]')
    for (var i = 0; i < figs.length; i++) player(figs[i])
  }
  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', start)
  else start()
})()
