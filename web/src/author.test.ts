// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The author rule: the page's own author wins, and the person editing
// fills in the blanks.  Pinned here so the two cannot drift.

import { describe, expect, it } from 'vitest'
import { authorField, authorFor } from './author'

describe('the author of a page', () => {
  it('keeps the author the page names', () => {
    expect(authorFor('Ada Lovelace', 'alice')).toBe('Ada Lovelace')
  })

  it('offers the person editing when the page names nobody', () => {
    expect(authorFor(undefined, 'alice')).toBe('alice')
    expect(authorFor('', 'alice')).toBe('alice')
  })

  it('offers nobody when there is no person to offer', () => {
    expect(authorFor(undefined, undefined)).toBe('')
    expect(authorFor('', '')).toBe('')
  })

  it('ignores whitespace around the names', () => {
    expect(authorFor('  Ada Lovelace  ', 'alice')).toBe('Ada Lovelace')
    expect(authorFor(undefined, '  alice  ')).toBe('alice')
  })
})

describe('the author in the field', () => {
  it('shows the author the page names', () => {
    expect(authorField('Ada Lovelace', 'alice', undefined, false)).toBe(
      'Ada Lovelace',
    )
  })

  it('offers the person signed in when the page names nobody', () => {
    expect(authorField(undefined, 'alice', undefined, false)).toBe('alice')
  })

  it('keeps a name typed in by hand', () => {
    // The person signed in must not come back over it: a page can be by
    // somebody else.
    expect(authorField(undefined, 'alice', 'Grace Hopper', true)).toBe(
      'Grace Hopper',
    )
    expect(authorField('Ada Lovelace', 'alice', 'Grace Hopper', true)).toBe(
      'Grace Hopper',
    )
  })

  it('lets the author be cleared by hand', () => {
    expect(authorField('Ada Lovelace', 'alice', '', true)).toBe('')
  })

  it('falls back when the field has not been typed in', () => {
    expect(authorField(undefined, undefined, undefined, false)).toBe('')
  })
})
