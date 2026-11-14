// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The URL prefix the editor is mounted under.
//
// The server injects window.SCRIBE_BASE into index.html when scribe.yaml
// sets base_path.  Everything the client asks the server for follows it:
// API calls, uploads, and the display of page assets.  The markdown keeps
// the site paths (/assets/<slug>/<file>), because the published site is
// served at its own root.

declare global {
  interface Window {
    /** The URL prefix the editor is mounted under; set by index.html. */
    SCRIBE_BASE?: string
    /** Where the client posts to sign out; set by index.html from
     * auth.logout. */
    SCRIBE_LOGOUT?: string
    /** signet's account page; set by index.html from auth.account when
     * sessions are checked with signet. */
    SCRIBE_ACCOUNT?: string
  }
}

export function basePath(): string {
  if (typeof window === 'undefined') return ''
  return window.SCRIBE_BASE ?? ''
}

/** Prefix a server path with the editor's mount point. */
export function withBase(path: string): string {
  return basePath() + path
}

/**
 * The URL to load a page asset from in the editor.
 *
 * Only site-absolute asset paths move: an external URL, a data URL or a
 * relative path already resolves on its own, and prefixing it would
 * break it.
 */
export function assetURL(src: string): string {
  const base = basePath()
  if (base && src.startsWith('/assets/')) return base + src
  return src
}

/**
 * Where the client posts to sign out: the authentication service's
 * /logout, which the server names from auth.logout.  It is not under the
 * editor's prefix: it belongs to the authentication service, on the same
 * host.
 */
export function logoutPath(): string {
  if (typeof window === 'undefined') return '/logout'
  return window.SCRIBE_LOGOUT || '/logout'
}

/**
 * signet's account page, which the user's name links to, or '' when
 * there is none: the server names it only when sessions are checked with
 * signet.  Like logoutPath, it is on the same host, not under the
 * editor's prefix.
 */
export function accountPath(): string {
  if (typeof window === 'undefined') return ''
  return window.SCRIBE_ACCOUNT ?? ''
}
