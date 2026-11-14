// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// What the signed-in user's role lets them do with the open page.
//
// The server decides (internal/api/permissions.go) and enforces it with
// a 403; /api/me hands the client the answer so the controls the role
// cannot use are not offered.  Nothing here restates the policy: it only
// reads the server's flags against the page's state.

/** The flags /api/me answers with. */
export interface May {
  publish: boolean
  rename: boolean
  delete: boolean
  rename_live: boolean
  delete_live: boolean
}

/** Until /api/me answers, or if it cannot, nothing is hidden: the
 * server still refuses what the role may not do. */
export const EVERYTHING: May = {
  publish: true,
  rename: true,
  delete: true,
  rename_live: true,
  delete_live: true,
}

/** Which of the page's controls are offered. */
export interface Controls {
  publish: boolean
  rename: boolean
  delete: boolean
}

/** live: the page is on the site ("published" or "modified"). */
export function isLive(pageState: string | undefined): boolean {
  return pageState === 'published' || pageState === 'modified'
}

export function controlsFor(may: May, pageState: string | undefined): Controls {
  const live = isLive(pageState)
  return {
    publish: may.publish,
    rename: live ? may.rename_live : may.rename,
    delete: live ? may.delete_live : may.delete,
  }
}

/** Reads the flags from /api/me's answer.  A missing or malformed field
 * means the server is older than roles: nothing is hidden. */
export function mayFrom(answer: unknown): May {
  const m = (answer as { may?: Partial<Record<keyof May, unknown>> } | null)?.may
  if (!m || typeof m !== 'object') return EVERYTHING
  const flag = (k: keyof May) => (typeof m[k] === 'boolean' ? (m[k] as boolean) : true)
  return {
    publish: flag('publish'),
    rename: flag('rename'),
    delete: flag('delete'),
    rename_live: flag('rename_live'),
    delete_live: flag('delete_live'),
  }
}
