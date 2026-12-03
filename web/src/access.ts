// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The Access boxes of the page details.
//
// A page's access names the membership levels of site.yaml it is for;
// no level ticked is a public page, and saves no access at all.  A level
// may include others, so a page for basic also reaches every level that
// includes basic: the editor says so beside the boxes, as the member
// service opens it (config.Site.Reach on the server).

export interface Level {
  name: string
  label: string
  includes?: string[]
}

/** A page site.yaml's membership section names, and what it is for. */
export interface MemberPage {
  role: string
  slug: string
  /** No published page of the slug: the site shows scribe's own words.
   * Absent from a server older than 0.27.0. */
  builtin?: boolean
}

export interface SiteInfo {
  levels: Level[]
  /** The subscribe page's slug; empty when membership is off. */
  subscribe: string
  /** Whether membership is on (site.yaml membership: enabled), and the
   * pages it names.  Absent from a server older than 0.26.0, which
   * built the pages for members without a switch. */
  membership?: { enabled: boolean; dir?: string; pages: MemberPage[]; mail?: { types: string[] } }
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
  if (site?.membership && !site.membership.enabled) {
    return 'Membership is off (site.yaml membership: enabled), so this page is not put on the site.'
  }
  const also = reach(site, names).filter((l) => !names.includes(l.name))
  if (also.length === 0) return ''
  return 'Also readable by: ' + also.map((l) => l.label || l.name).join(', ') + '.'
}

/** Whether the page's first publish is mailed to the members
 * (site.yaml membership: mail: types, and the flag nomail), as a line
 * for the page details; '' when the site mails nothing, or the server
 * is one that does not say.  type is the page type ('' is page);
 * labelOf names a type as the editor shows it. */
export function mailHint(site: SiteInfo | null, type: string, flags: string[], labelOf: (name: string) => string): string {
  const types = site?.membership?.enabled ? (site.membership.mail?.types ?? []) : []
  if (types.length === 0) return ''
  if (!types.includes(type || 'page')) {
    return 'Not mailed to the members: only ' + types.map(labelOf).join(', ') + ' pages are.'
  }
  if (flags.includes('nomail')) return 'Not mailed to the members: it has the flag #nomail.'
  return 'Mailed to the members who can read it, when it is first published.'
}

/** The access a save sends: undefined for a public page, so the field is
 * left out rather than sent empty, which the server refuses. */
export function accessField(names: string[]): string[] | undefined {
  return names.length > 0 ? names : undefined
}
