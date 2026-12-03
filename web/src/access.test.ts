// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

import { describe, expect, it } from 'vitest'
import { accessField, accessOptions, type Level } from './access'

const levels: Level[] = [
  { name: 'basic', label: 'Basic members' },
  { name: 'advanced', label: 'Advanced' },
  { name: 'vip', label: 'VIP' },
]

describe('accessOptions', () => {
  it('offers every level, ticked as the page has it', () => {
    expect(accessOptions(levels, ['advanced'])).toEqual([
      { name: 'basic', label: 'Basic members', checked: false, missing: false },
      { name: 'advanced', label: 'Advanced', checked: true, missing: false },
      { name: 'vip', label: 'VIP', checked: false, missing: false },
    ])
  })
  it('keeps a level that is not offered, ticked and marked, so a save does not drop it', () => {
    const opts = accessOptions(levels, ['gold'])
    expect(opts[opts.length - 1]).toEqual({ name: 'gold', label: 'gold (not a level of this site)', checked: true, missing: true })
    expect(accessOptions([], ['gold'])[0].missing).toBe(true)
  })
  it('offers nothing on a site with no levels and a public page', () => {
    expect(accessOptions([], undefined)).toEqual([])
    expect(accessOptions(null, undefined)).toEqual([])
  })
  it('does not mark a level missing while the levels have not loaded', () => {
    expect(accessOptions(null, ['basic'])[0].missing).toBe(false)
  })
})

describe('accessField', () => {
  it('leaves the field out for a public page, never sends it empty', () => {
    expect(accessField([])).toBeUndefined()
    expect(accessField(['basic'])).toEqual(['basic'])
  })
})
