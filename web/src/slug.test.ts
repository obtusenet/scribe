// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The client's slug and tag rules must match the server's exactly
// (internal/api/server.go slugify, internal/page NormalizeTags). If they
// drift, the editor shows a slug the server rewrites behind the user's
// back, or tags that never match the ones on disk.

import { describe, expect, it } from 'vitest'
import { normalizeTag, normalizeTags, slugify, splitTagsField, tagsField, validSlug } from './slug'

describe('slugify', () => {
  it('lowercases and dash-separates', () => {
    expect(slugify('My Great Page')).toBe('my-great-page')
    expect(slugify('Hello, world!')).toBe('hello-world')
    expect(slugify('Web Dev')).toBe('web-dev')
  })

  it('collapses runs of separators', () => {
    expect(slugify('a   b')).toBe('a-b')
    expect(slugify('a---b')).toBe('a-b')
  })

  it('trims leading and trailing dashes', () => {
    expect(slugify('  !hello!  ')).toBe('hello')
    expect(slugify('...')).toBe('')
  })

  it('keeps digits', () => {
    expect(slugify('Release 2 Point 0')).toBe('release-2-point-0')
  })

  it('caps the length', () => {
    expect(slugify('a'.repeat(200)).length).toBeLessThanOrEqual(55)
  })

  it('always produces a valid slug', () => {
    for (const t of ['Hello World', '!!!', 'A', '2024 review', 'Ünïcödé']) {
      const s = slugify(t)
      if (s === '') continue
      expect(validSlug(s)).toBe(true)
    }
  })
})

describe('validSlug', () => {
  it('accepts the server format', () => {
    expect(validSlug('a')).toBe(true)
    expect(validSlug('my-page-2')).toBe(true)
    expect(validSlug('a'.repeat(64))).toBe(true)
  })

  it('rejects what the server rejects', () => {
    expect(validSlug('')).toBe(false)
    expect(validSlug('My-Page')).toBe(false)
    expect(validSlug('my_page')).toBe(false)
    expect(validSlug('-page')).toBe(false)
    expect(validSlug('a'.repeat(65))).toBe(false)
  })
})

describe('tag normalization', () => {
  it('matches the server rules', () => {
    expect(normalizeTag('Web Dev')).toBe('web-dev')
    expect(normalizeTag('  Go  ')).toBe('go')
    expect(normalizeTag('!!!')).toBe('')
    expect(normalizeTag('C++')).toBe('c')
  })

  it('parses a comma separated list', () => {
    expect(normalizeTags('news, tech , news')).toEqual(['news', 'tech'])
    expect(normalizeTags('')).toEqual([])
    expect(normalizeTags(' , , ')).toEqual([])
  })

  it('produces valid slugs', () => {
    for (const t of normalizeTags('Web Dev, 2024, !!!, C++')) {
      expect(validSlug(t)).toBe(true)
    }
  })
})

describe('the Tags field', () => {
  it('takes "#name" entries as flags, and normalizes both', () => {
    expect(splitTagsField('Web Dev, #Featured, go,  #members only, #featured')).toEqual({
      tags: ['web-dev', 'go'],
      flags: ['featured', 'members-only'],
    })
    expect(splitTagsField('')).toEqual({ tags: [], flags: [] })
    expect(splitTagsField('#')).toEqual({ tags: [], flags: [] })
  })

  it('shows the tags, then the flags as "#name"', () => {
    expect(tagsField(['news', 'go'], ['featured'])).toBe('news, go, #featured')
    expect(tagsField(undefined, ['featured'])).toBe('#featured')
    expect(tagsField(undefined, undefined)).toBe('')
  })

  it('reads back what it shows', () => {
    expect(splitTagsField(tagsField(['news'], ['featured', 'pinned']))).toEqual({ tags: ['news'], flags: ['featured', 'pinned'] })
  })
})
