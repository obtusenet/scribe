// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

import { beforeEach, describe, expect, it } from 'vitest'
import type { PageSummary } from './api'
import {
  facets,
  isFiltering,
  loadFilter,
  matches,
  MINE,
  NO_FILTER,
  NONE,
  sanitize,
  saveFilter,
  visible,
  type Filter,
} from './filter'

const page = (slug: string, more: Partial<PageSummary> = {}): PageSummary => ({
  slug,
  title: slug,
  published: false,
  date: '',
  updated: '',
  ...more,
})

// Last edited first, as the server sends them.
const pages: PageSummary[] = [
  page('a', { state: 'modified', published: true, author: 'Tess', tags: ['go', 'web'] }),
  page('b', { state: 'draft', author: 'Sam', tags: ['web'] }),
  page('c', { state: 'published', published: true }),
  page('d', { state: 'draft', author: 'tess ' }),
]

const f = (more: Partial<Filter>): Filter => ({ ...NO_FILTER, ...more })
const slugs = (fl: Filter, user = 'Tess', open: string | null = null) =>
  visible(pages, fl, user, open).map((s) => (s.outside ? s.item.slug + '*' : s.item.slug))

describe('matches', () => {
  it('shows everything, in order, with no filter', () => {
    expect(slugs(NO_FILTER)).toEqual(['a', 'b', 'c', 'd'])
    expect(isFiltering(NO_FILTER)).toBe(false)
  })
  it('filters by state', () => {
    expect(slugs(f({ state: 'live' }))).toEqual(['a', 'c'])
    expect(slugs(f({ state: 'modified' }))).toEqual(['a'])
    expect(slugs(f({ state: 'draft' }))).toEqual(['b', 'd'])
  })
  it('reads a page with no state from its published flag', () => {
    expect(matches(page('x', { published: true }), f({ state: 'live' }), '')).toBe(true)
    expect(matches(page('x'), f({ state: 'draft' }), '')).toBe(true)
  })
  it('filters by author: a name, mine, or none', () => {
    expect(slugs(f({ author: 'Sam' }))).toEqual(['b'])
    // Mine is the signed-in user, whatever the case and spacing.
    expect(slugs(f({ author: MINE }))).toEqual(['a', 'd'])
    expect(slugs(f({ author: NONE }))).toEqual(['c'])
    // Nobody signed in: nothing is mine.
    expect(slugs(f({ author: MINE }), '')).toEqual([])
  })
  it('filters by tag, or untagged', () => {
    expect(slugs(f({ tag: 'web' }))).toEqual(['a', 'b'])
    expect(slugs(f({ tag: 'go' }))).toEqual(['a'])
    expect(slugs(f({ tag: NONE }))).toEqual(['c', 'd'])
  })
  it('filters by a flag, as "#name" in the tag menu; untagged is about tags only', () => {
    const ps = [page('x', { tags: ['go'], flags: ['featured'] }), page('y', { flags: ['featured'] }), page('z', { tags: ['go'] })]
    const by = (fl: Filter) => visible(ps, fl, '', null).map((s) => s.item.slug)
    expect(by(f({ tag: '#featured' }))).toEqual(['x', 'y'])
    expect(by(f({ tag: 'go' }))).toEqual(['x', 'z'])
    expect(by(f({ tag: NONE }))).toEqual(['y'])
    // The flags come after the tags in the menu.
    expect(facets([...ps, page('w', { tags: ['zebra'] })], '').tags.map((t) => t.value)).toEqual(['go', 'zebra', '#featured'])
  })
  it('ANDs the filters together', () => {
    expect(slugs(f({ state: 'draft', tag: 'web' }))).toEqual(['b'])
    expect(slugs(f({ state: 'draft', author: MINE }))).toEqual(['d'])
    expect(slugs(f({ state: 'live', author: 'Sam' }))).toEqual([])
  })
})

describe('visible', () => {
  it('keeps the open page, marked, when it is outside the filter', () => {
    expect(slugs(f({ state: 'draft' }), 'Tess', 'c')).toEqual(['b', 'c*', 'd'])
    expect(slugs(f({ state: 'draft' }), 'Tess', 'b')).toEqual(['b', 'd'])
  })
  it('filters search hits by their pages', () => {
    const hits = [
      { slug: 'c', title: 'c', state: 'published', snippet: '' },
      { slug: 'b', title: 'b', state: 'draft', snippet: '' },
      { slug: 'new', title: 'new', state: 'draft', snippet: '' },
    ]
    const bySlug = new Map(pages.map((p) => [p.slug, p]))
    const shown = visible(hits, f({ state: 'draft' }), 'Tess', null, (h) => bySlug.get(h.slug))
    // A hit the list does not know yet is listed rather than lost.
    expect(shown.map((s) => s.item.slug)).toEqual(['b', 'new'])
  })
})

describe('facets', () => {
  it('lists the authors and tags, sorted, with counts', () => {
    const fs = facets(pages, 'Tess')
    expect(fs.authors).toEqual([
      { value: 'Sam', count: 1 },
      { value: 'Tess', count: 1 },
      { value: 'tess', count: 1 },
    ])
    expect(fs.mine).toBe(2)
    expect(fs.noAuthor).toBe(1)
    expect(fs.tags).toEqual([
      { value: 'go', count: 1 },
      { value: 'web', count: 2 },
    ])
    expect(fs.untagged).toBe(2)
  })
  it('counts a tag given twice once', () => {
    expect(facets([page('x', { tags: ['go', 'go'] })], '').tags).toEqual([{ value: 'go', count: 1 }])
  })
})

describe('sanitize', () => {
  const fs = facets(pages, 'Tess')
  it('keeps what the pages still have', () => {
    const fl = f({ state: 'draft', author: 'Sam', tag: 'web' })
    expect(sanitize(fl, fs, 'Tess')).toEqual(fl)
    expect(sanitize(f({ author: MINE, tag: NONE }), fs, 'Tess')).toEqual(f({ author: MINE, tag: NONE }))
  })
  it('drops an author or tag no page has, and a state it does not know', () => {
    expect(sanitize(f({ author: 'Gone', tag: 'gone' }), fs, 'Tess')).toEqual(NO_FILTER)
    expect(sanitize({ state: 'bogus' as never, author: '', tag: '' }, fs, 'Tess')).toEqual(NO_FILTER)
    expect(sanitize(f({ author: MINE }), fs, '')).toEqual(NO_FILTER)
    expect(sanitize(f({ tag: NONE, author: NONE }), facets([page('x', { author: 'A', tags: ['t'] })], ''), '')).toEqual(
      NO_FILTER,
    )
  })
})

describe('the remembered filter', () => {
  beforeEach(() => window.localStorage.clear())
  it('survives a reload', () => {
    const fl = f({ state: 'live', author: MINE, tag: 'web' })
    saveFilter(fl)
    expect(loadFilter()).toEqual(fl)
  })
  it('is forgotten when cleared, and none when unreadable', () => {
    saveFilter(f({ state: 'live' }))
    saveFilter(NO_FILTER)
    expect(window.localStorage.getItem('scribe.filter')).toBeNull()
    window.localStorage.setItem('scribe.filter', '{not json')
    expect(loadFilter()).toEqual(NO_FILTER)
  })
})

describe('the audience', () => {
  const mixed: PageSummary[] = [
    page('open'),
    page('club', { access: ['basic'] }),
    page('inner', { access: ['basic', 'vip'] }),
    page('top', { access: ['vip'] }),
  ]
  const who = (fl: Filter) => visible(mixed, fl, '', null).map((s) => s.item.slug)
  it('filters to the public pages, or a level', () => {
    expect(who(f({ access: NONE }))).toEqual(['open'])
    expect(who(f({ access: 'basic' }))).toEqual(['club', 'inner'])
    expect(who(f({ access: 'vip' }))).toEqual(['inner', 'top'])
    expect(who(f({ access: '' }))).toEqual(['open', 'club', 'inner', 'top'])
    expect(isFiltering(f({ access: 'vip' }))).toBe(true)
  })
  it('counts the levels the pages name, and the public pages', () => {
    const fs = facets(mixed, '')
    expect(fs.levels).toEqual([
      { value: 'basic', count: 2 },
      { value: 'vip', count: 2 },
    ])
    expect(fs.public).toBe(1)
  })
  it('drops a level no page names, and Public when no page has a level', () => {
    expect(sanitize(f({ access: 'gold' }), facets(mixed, ''), '')).toEqual(NO_FILTER)
    expect(sanitize(f({ access: NONE }), facets([page('x')], ''), '')).toEqual(NO_FILTER)
    expect(sanitize(f({ access: 'vip' }), facets(mixed, ''), '')).toEqual(f({ access: 'vip' }))
  })
  it('is remembered, and a filter from before it reads as every audience', () => {
    window.localStorage.clear()
    saveFilter(f({ access: 'vip' }))
    expect(loadFilter()).toEqual(f({ access: 'vip' }))
    window.localStorage.setItem('scribe.filter', JSON.stringify({ state: 'live', author: '', tag: '' }))
    expect(loadFilter()).toEqual(f({ state: 'live' }))
  })
})
