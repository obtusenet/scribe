// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The Access boxes of the page details.
//
// A page's access names the membership levels of site.yaml it is for;
// no level ticked is a public page, and saves no access at all.  A level
// may include others, so a page for basic also reaches every level that
// includes basic: the editor says so beside the boxes, as the builder
// copies it (config.Site.Reach on the server).

export interface Level {
  name: string
  label: string
  dir: string
  includes?: string[]
}

export interface SiteInfo {
  levels: Level[]
  subscribe: string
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

/** The boxes: one per level of the site, ticked as the page has it, and
 * one for each level the page names that the site lacks, marked, so a
 * save does not quietly drop it. */
export function accessOptions(site: SiteInfo | null, current: string[] | undefined): AccessOption[] {
  const levels = site?.levels ?? []
  const have = new Set(current ?? [])
  const out: AccessOption[] = levels.map((l) => ({
    name: l.name,
    label: l.label || l.name,
    checked: have.has(l.name),
    missing: false,
  }))
  for (const name of current ?? []) {
    if (!levels.some((l) => l.name === name)) {
      out.push({ name, label: `${name} (not a level of this site)`, checked: true, missing: site !== null })
    }
  }
  return out
}

/** Whether level l gets the pages of level name: it is that level, or
 * includes it, directly or through another. */
function covers(levels: Level[], l: Level, name: string): boolean {
  const seen = new Set<string>()
  const stack = [l.name]
  while (stack.length > 0) {
    const n = stack.pop() as string
    if (n === name) return true
    if (seen.has(n)) continue
    seen.add(n)
    const lv = levels.find((x) => x.name === n)
    if (lv) stack.push(...(lv.includes ?? []))
  }
  return false
}

/** The levels a page with these names is copied to, in site.yaml's
 * order, as the builder does it. */
export function reach(site: SiteInfo | null, names: string[]): Level[] {
  const levels = site?.levels ?? []
  return levels.filter((l) => names.some((n) => covers(levels, l, n)))
}

/** What to say beside the boxes: who can read the page. */
export function accessHint(site: SiteInfo | null, names: string[]): string {
  if (names.length === 0) return 'Public: anyone can read this page.'
  const also = reach(site, names).filter((l) => !names.includes(l.name))
  if (also.length === 0) return ''
  return 'Also readable by: ' + also.map((l) => l.label || l.name).join(', ') + '.'
}

/** The access a save sends: undefined for a public page, so the field is
 * left out rather than sent empty, which the server refuses. */
export function accessField(names: string[]): string[] | undefined {
  return names.length > 0 ? names : undefined
}
