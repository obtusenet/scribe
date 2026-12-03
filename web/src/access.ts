// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The Access boxes of the page details.
//
// A page's access names the levels it is for, which the add-on that
// serves the restricted pages offers (scribe-addons(5)); no level ticked
// is a public page, and saves no access at all.  What a level includes,
// and so who can read the page, the add-on says behind the i button.

export interface Level {
  name: string
  label: string
}

/** What the editor needs of site.yaml (GET /api/site). */
export interface SiteInfo {
  /** The video providers site.yaml allows (video:); absent from an
   * older server, which shows none. */
  video?: string[]
}

export interface AccessOption {
  name: string
  label: string
  checked: boolean
  /** The page names a level the site does not have. */
  missing: boolean
}

/** The boxes: one per level, ticked as the page has it, and one for
 * each level the page names that is not offered, marked, so a save does
 * not quietly drop it.  levels is null while they have not loaded (or
 * could not be), when nothing is marked. */
export function accessOptions(levels: Level[] | null, current: string[] | undefined): AccessOption[] {
  const have = new Set(current ?? [])
  const out: AccessOption[] = (levels ?? []).map((l) => ({
    name: l.name,
    label: l.label || l.name,
    checked: have.has(l.name),
    missing: false,
  }))
  for (const name of current ?? []) {
    if (!(levels ?? []).some((l) => l.name === name)) {
      out.push({ name, label: `${name} (not a level of this site)`, checked: true, missing: levels !== null })
    }
  }
  return out
}

/** The access a save sends: undefined for a public page, so the field is
 * left out rather than sent empty, which the server refuses. */
export function accessField(names: string[]): string[] | undefined {
  return names.length > 0 ? names : undefined
}
