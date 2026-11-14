// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

import { describe, expect, it } from 'vitest'
import { typeOptions, type ThemeInfo } from './pagetype'

const theme: ThemeInfo = {
  dir: 'news',
  name: 'News',
  types: [
    { name: 'page', label: 'Story', description: 'A story.' },
    { name: 'brief', label: 'Brief' },
  ],
}

describe('typeOptions', () => {
  it('lists the theme types, with page as the empty field', () => {
    expect(typeOptions(theme, '')).toEqual([
      { value: '', label: 'Story', description: 'A story.', missing: false },
      { value: 'brief', label: 'Brief', description: '', missing: false },
    ])
  })
  it('keeps a page that spells out page as it is', () => {
    expect(typeOptions(theme, 'page')[0].value).toBe('page')
  })
  it('shows a type the theme does not have, so it is not lost', () => {
    const opts = typeOptions(theme, 'post')
    expect(opts).toHaveLength(3)
    expect(opts[2]).toMatchObject({ value: 'post', label: 'post (not in this theme)', missing: true })
    expect(opts[2].description).toContain('will not build')
  })
  it('without a theme, offers what the page has', () => {
    expect(typeOptions(null, '')).toEqual([{ value: '', label: 'page', description: '', missing: false }])
    expect(typeOptions(null, 'wide')).toEqual([{ value: 'wide', label: 'wide', description: '', missing: false }])
  })
})
