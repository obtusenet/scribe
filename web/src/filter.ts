// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The page list's filters.
//
// The list stays in the order the server sends it, last edited first.
// A filter only narrows it: by state, by author, by tag, all of them
// together.  The page being edited is never hidden: a page that leaves
// the filter while it is open stays listed, marked, until another is
// opened.

import type { PageSummary } from './api'

/** Which pages by where their content is. */
export type StateFilter = 'all' | 'live' | 'modified' | 'draft'

export interface Filter {
  state: StateFilter
  /** '' for everyone, MINE, NONE, or an author's name. */
  author: string
  /** '' for every tag, NONE, or a tag. */
  tag: string
  /** Who the page is for: '' (or absent) for every page, NONE for the
   * public pages, or a membership level's name. */
  access?: string
}

/** The person signed in, whatever name the page gives them. */
export const MINE = '\u0001mine'
/** No author, or no tag. */
export const NONE = '\u0001none'

export const NO_FILTER: Filter = { state: 'all', author: '', tag: '', access: '' }

export const STATE_CHOICES: ReadonlyArray<[StateFilter, string]> = [
  ['all', 'All pages'],
  ['live', 'Live'],
  ['modified', 'Changes waiting'],
  ['draft', 'Drafts'],
]

/** Whether any filter is on. */
export function isFiltering(f: Filter): boolean {
  return f.state !== 'all' || f.author !== '' || f.tag !== '' || (f.access ?? '') !== ''
}

function pageState(p: PageSummary): 'draft' | 'published' | 'modified' {
  return p.state ?? (p.published ? 'published' : 'draft')
}

const same = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase()

/** Whether a page passes the filter.  user is the person signed in. */
export function matches(p: PageSummary, f: Filter, user: string): boolean {
  const s = pageState(p)
  switch (f.state) {
    case 'live':
      if (s === 'draft') return false
      break
    case 'modified':
      if (s !== 'modified') return false
      break
    case 'draft':
      if (s !== 'draft') return false
      break
  }
  const author = (p.author ?? '').trim()
  if (f.author === MINE) {
    if (!user.trim() || !same(author, user)) return false
  } else if (f.author === NONE) {
    if (author) return false
  } else if (f.author && author !== f.author) {
    return false
  }
  // The tag menu holds the flags too, as "#name"; "untagged" is about
  // tags only.
  const tags = p.tags ?? []
  if (f.tag === NONE) {
    if (tags.length > 0) return false
  } else if (f.tag && !labels(p).includes(f.tag)) {
    return false
  }
  const access = p.access ?? []
  if (f.access === NONE) {
    if (access.length > 0) return false
  } else if (f.access && !access.includes(f.access)) {
    return false
  }
  return true
}

export interface Shown<T> {
  item: T
  /** Listed only because it is the open page. */
  outside: boolean
}

/** The items to list, in their order: those that pass, and the open
 * page whether it does or not.  pageOf finds an item's page; an item
 * with none (a search hit for a page the list has not caught up with)
 * is listed. */
export function visible<T extends { slug: string }>(
  items: T[],
  f: Filter,
  user: string,
  open: string | null,
  pageOf: (item: T) => PageSummary | undefined = (item) => item as unknown as PageSummary,
): Shown<T>[] {
  const out: Shown<T>[] = []
  for (const item of items) {
    const p = pageOf(item)
    const ok = !p || matches(p, f, user)
    if (ok) out.push({ item, outside: false })
    else if (item.slug === open) out.push({ item, outside: true })
  }
  return out
}

export interface Facet {
  value: string
  count: number
}

export interface Facets {
  authors: Facet[]
  /** Pages that name no author. */
  noAuthor: number
  /** The signed-in user's pages. */
  mine: number
  tags: Facet[]
  untagged: number
  /** The membership levels the pages name, and how many name each. */
  levels: Facet[]
  /** Pages for everyone: no level. */
  public: number
}

/** A page's tags and its flags as "#name": the entries of the tag menu. */
function labels(p: PageSummary): string[] {
  return [...(p.tags ?? []), ...(p.flags ?? []).map((f) => '#' + f)]
}

function sorted(counts: Map<string, number>): Facet[] {
  return [...counts]
    .map(([value, count]) => ({ value, count }))
    .sort((a, b) => a.value.localeCompare(b.value, undefined, { sensitivity: 'base' }))
}

/** The authors and tags the pages have, with how many pages each. */
export function facets(pages: PageSummary[], user: string): Facets {
  const authors = new Map<string, number>()
  const tags = new Map<string, number>()
  let noAuthor = 0
  let mine = 0
  let untagged = 0
  const levels = new Map<string, number>()
  let open = 0
  for (const p of pages) {
    const a = (p.author ?? '').trim()
    if (a) authors.set(a, (authors.get(a) ?? 0) + 1)
    else noAuthor++
    if (a && user.trim() && same(a, user)) mine++
    if ((p.tags ?? []).length === 0) untagged++
    for (const t of new Set(labels(p))) tags.set(t, (tags.get(t) ?? 0) + 1)
    const ls = p.access ?? []
    if (ls.length === 0) open++
    for (const l of new Set(ls)) levels.set(l, (levels.get(l) ?? 0) + 1)
  }
  // The flags after the tags.
  const byName = sorted(tags)
  const tagList = [...byName.filter((t) => !t.value.startsWith('#')), ...byName.filter((t) => t.value.startsWith('#'))]
  return { authors: sorted(authors), noAuthor, mine, tags: tagList, untagged, levels: sorted(levels), public: open }
}

/** The filter with what no page has any more taken off: an author or a
 * tag that is gone means every page, not none. */
export function sanitize(f: Filter, fs: Facets, user: string): Filter {
  const state = STATE_CHOICES.some(([s]) => s === f.state) ? f.state : 'all'
  let author = typeof f.author === 'string' ? f.author : ''
  if (author === MINE) {
    if (!user.trim()) author = ''
  } else if (author === NONE) {
    if (fs.noAuthor === 0) author = ''
  } else if (author && !fs.authors.some((a) => a.value === author)) {
    author = ''
  }
  let tag = typeof f.tag === 'string' ? f.tag : ''
  if (tag === NONE) {
    if (fs.untagged === 0) tag = ''
  } else if (tag && !fs.tags.some((t) => t.value === tag)) {
    tag = ''
  }
  let access = typeof f.access === 'string' ? f.access : ''
  if (access === NONE) {
    if (fs.levels.length === 0) access = ''
  } else if (access && !fs.levels.some((l) => l.value === access)) {
    access = ''
  }
  return { state, author, tag, access }
}

const KEY = 'scribe.filter'

/** The filter this browser remembers, or none. */
export function loadFilter(): Filter {
  try {
    const raw = window.localStorage.getItem(KEY)
    if (!raw) return { ...NO_FILTER }
    const v = JSON.parse(raw) as Partial<Filter>
    return {
      state: (v.state as StateFilter) ?? 'all',
      author: typeof v.author === 'string' ? v.author : '',
      tag: typeof v.tag === 'string' ? v.tag : '',
      access: typeof v.access === 'string' ? v.access : '',
    }
  } catch {
    return { ...NO_FILTER }
  }
}

/** Remember the filter in this browser.  Failing is not an error. */
export function saveFilter(f: Filter): void {
  try {
    if (isFiltering(f)) window.localStorage.setItem(KEY, JSON.stringify(f))
    else window.localStorage.removeItem(KEY)
  } catch {
    // Ignored on purpose: the filter simply does not survive a reload.
  }
}
