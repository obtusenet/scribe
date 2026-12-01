// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

import { describe, expect, it } from 'vitest'
import { accessField, accessHint, accessOptions, reach, type SiteInfo } from './access'

const site: SiteInfo = {
  subscribe: 'subscribe',
  levels: [
    { name: 'basic', label: 'Basic members', dir: 'basic' },
    { name: 'advanced', label: 'Advanced', dir: 'adv', includes: ['basic'] },
    { name: 'vip', label: 'VIP', dir: 'vip', includes: ['advanced'] },
  ],
}

describe('accessOptions', () => {
  it('offers every level, ticked as the page has it', () => {
    expect(accessOptions(site, ['advanced'])).toEqual([
      { name: 'basic', label: 'Basic members', checked: false, missing: false },
      { name: 'advanced', label: 'Advanced', checked: true, missing: false },
      { name: 'vip', label: 'VIP', checked: false, missing: false },
    ])
  })
  it('keeps a level the site lacks, ticked and marked, so a save does not drop it', () => {
    const opts = accessOptions(site, ['gold'])
    expect(opts[opts.length - 1]).toEqual({ name: 'gold', label: 'gold (not a level of this site)', checked: true, missing: true })
  })
  it('offers nothing on a site with no levels and a public page', () => {
    expect(accessOptions({ levels: [], subscribe: 'subscribe' }, undefined)).toEqual([])
    expect(accessOptions(null, undefined)).toEqual([])
  })
  it('does not mark a level missing while the levels have not loaded', () => {
    expect(accessOptions(null, ['basic'])[0].missing).toBe(false)
  })
})

describe('reach', () => {
  const names = (ns: string[]) => reach(site, ns).map((l) => l.name)
  it('follows includes, in site.yaml order, as the builder does', () => {
    expect(names(['basic'])).toEqual(['basic', 'advanced', 'vip'])
    expect(names(['advanced'])).toEqual(['advanced', 'vip'])
    expect(names(['vip'])).toEqual(['vip'])
    expect(names(['vip', 'basic'])).toEqual(['basic', 'advanced', 'vip'])
    expect(names([])).toEqual([])
  })
  it('does not loop on levels that include each other', () => {
    const loop: SiteInfo = {
      subscribe: 's',
      levels: [
        { name: 'a', label: 'A', dir: 'a', includes: ['b'] },
        { name: 'b', label: 'B', dir: 'b', includes: ['a'] },
      ],
    }
    expect(reach(loop, ['a']).map((l) => l.name)).toEqual(['a', 'b'])
  })
})

describe('accessHint', () => {
  it('says a page with no level is public', () => {
    expect(accessHint(site, [])).toMatch(/^Public/)
  })
  it('names the levels a choice also reaches, by their labels', () => {
    expect(accessHint(site, ['basic'])).toBe('Also readable by: Advanced, VIP.')
    expect(accessHint(site, ['vip'])).toBe('')
  })
  it('says a page for members is not built while membership is off', () => {
    const off: SiteInfo = { ...site, subscribe: '', membership: { enabled: false, pages: [] } }
    expect(accessHint(off, ['basic'])).toMatch(/^Membership is off/)
    expect(accessHint(off, [])).toMatch(/^Public/)
    const on: SiteInfo = { ...site, membership: { enabled: true, pages: [] } }
    expect(accessHint(on, ['basic'])).toBe('Also readable by: Advanced, VIP.')
  })
})

describe('accessField', () => {
  it('leaves the field out for a public page, never sends it empty', () => {
    expect(accessField([])).toBeUndefined()
    expect(JSON.stringify({ access: accessField([]) })).toBe('{}')
    expect(accessField(['vip'])).toEqual(['vip'])
  })
})
