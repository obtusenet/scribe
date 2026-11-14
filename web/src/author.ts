// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The author of a page.
//
// A page usually names its author.  When it does not, the person editing
// it is the obvious candidate, so the editor offers their name.  Typing
// over it wins: a page can be by somebody else.

/** The author the editor shows: the one stored with the page, or the
 * person editing it when the page names nobody. */
export function authorFor(
  stored: string | undefined,
  user: string | undefined,
): string {
  const fromPage = (stored ?? '').trim()
  if (fromPage) return fromPage
  return (user ?? '').trim()
}

/** The author to put in the field.
 *
 * The page's own author wins.  When the page names nobody, the person
 * signed in fills the gap.  A name typed in by hand wins over both: a
 * page can be by somebody else, and the name of the person signed in
 * must not come back over it. */
export function authorField(
  stored: string | undefined,
  user: string | undefined,
  typed: string | undefined,
  edited: boolean,
): string {
  if (edited) return (typed ?? '').trim()
  return authorFor(stored, user)
}
