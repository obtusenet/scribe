// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Videos, as the editor sees them.
//
// A video is written as an image whose address is a video of a provider
// scribe knows: ![title](https://youtu.be/…).  The build turns it into a
// player on the site (internal/build/video.go reads addresses the same
// way).  In the editor it is shown as a card, never as the player: the
// editor loads nothing from the provider.

export interface Video {
  provider: 'youtube' | 'vimeo'
  id: string
}

const YOUTUBE_ID = /^[A-Za-z0-9_-]{11}$/
const VIMEO_ID = /^[0-9]{1,12}$/
const VIMEO_HASH = /^[0-9a-f]{6,20}$/

/** The video an address names, or null. */
export function parseVideo(raw: string): Video | null {
  let u: URL
  try {
    u = new URL(raw.trim())
  } catch {
    return null
  }
  if ((u.protocol !== 'https:' && u.protocol !== 'http:') || u.username || u.password) return null
  const host = u.hostname.toLowerCase().replace(/^www\./, '').replace(/^m\./, '')
  const parts = u.pathname.replace(/^\/+|\/+$/g, '').split('/')
  let v: Video | null = null
  let hash = ''
  switch (host) {
    case 'youtu.be':
      v = { provider: 'youtube', id: parts[0] }
      break
    case 'youtube.com':
    case 'music.youtube.com':
      if (parts.length === 1 && parts[0] === 'watch') v = { provider: 'youtube', id: u.searchParams.get('v') ?? '' }
      else if (parts.length === 2 && ['shorts', 'embed', 'live'].includes(parts[0])) v = { provider: 'youtube', id: parts[1] }
      break
    case 'youtube-nocookie.com':
      if (parts.length === 2 && parts[0] === 'embed') v = { provider: 'youtube', id: parts[1] }
      break
    case 'vimeo.com':
      if (parts.length >= 1 && parts.length <= 2) {
        v = { provider: 'vimeo', id: parts[0] }
        hash = parts[1] ?? ''
      }
      break
    case 'player.vimeo.com':
      if (parts.length === 2 && parts[0] === 'video') {
        v = { provider: 'vimeo', id: parts[1] }
        hash = u.searchParams.get('h') ?? ''
      }
      break
  }
  if (!v) return null
  if (v.provider === 'youtube' && !YOUTUBE_ID.test(v.id)) return null
  if (v.provider === 'vimeo' && (!VIMEO_ID.test(v.id) || (hash !== '' && !VIMEO_HASH.test(hash)))) return null
  return v
}

/** How a provider is named to a writer. */
export function providerName(p: string): string {
  return p === 'youtube' ? 'YouTube' : p === 'vimeo' ? 'Vimeo' : p
}

/** Why an address cannot be a video on this site, or '' when it can.
 * allowed is the site's providers (site.yaml video). */
export function videoProblem(address: string, allowed: string[]): string {
  if (!address.trim()) return 'Give the address of the video.'
  const v = parseVideo(address)
  const names = allowed.map(providerName).join(' or ')
  if (allowed.length === 0) return 'This site does not show videos (video: [] in site.yaml).'
  if (!v) return `That is not the address of a video on ${names}.`
  if (!allowed.includes(v.provider)) return `This site does not show videos from ${providerName(v.provider)}; it shows ${names}.`
  return ''
}
