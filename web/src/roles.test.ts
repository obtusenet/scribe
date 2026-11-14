// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

import { describe, expect, it } from 'vitest'
import { controlsFor, EVERYTHING, mayFrom } from './roles'

const editor = { publish: false, rename: true, delete: true, rename_live: false, delete_live: false }
const contributor = { publish: false, rename: false, delete: false, rename_live: false, delete_live: false }

describe('controlsFor', () => {
  it('offers a publisher everything, live or not', () => {
    for (const s of ['draft', 'published', 'modified']) {
      expect(controlsFor(EVERYTHING, s)).toEqual({ publish: true, rename: true, delete: true })
    }
  })
  it('lets an editor rename and delete a draft, not a live page', () => {
    expect(controlsFor(editor, 'draft')).toEqual({ publish: false, rename: true, delete: true })
    expect(controlsFor(editor, 'published')).toEqual({ publish: false, rename: false, delete: false })
    expect(controlsFor(editor, 'modified')).toEqual({ publish: false, rename: false, delete: false })
  })
  it('offers a contributor none of them', () => {
    for (const s of ['draft', 'published', 'modified', undefined]) {
      expect(controlsFor(contributor, s)).toEqual({ publish: false, rename: false, delete: false })
    }
  })
})

describe('mayFrom', () => {
  it('reads the flags', () => {
    expect(mayFrom({ user: 'a', role: 'editor', may: editor })).toEqual(editor)
  })
  it('hides nothing when the server says nothing', () => {
    expect(mayFrom({ user: 'a' })).toEqual(EVERYTHING)
    expect(mayFrom(null)).toEqual(EVERYTHING)
    expect(mayFrom({ may: 'x' })).toEqual(EVERYTHING)
  })
  it('takes a flag it cannot read as allowed: the server still refuses', () => {
    expect(mayFrom({ may: { publish: 'no' } }).publish).toBe(true)
  })
})
