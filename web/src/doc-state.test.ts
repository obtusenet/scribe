// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The open document's state after each server answer.  These are the
// rules app.ts follows; they live apart from the DOM so they can be
// pinned.

import { describe, expect, it } from 'vitest'
import type { PageDoc } from './api'
import { afterPublish, dateFor, dayOf, formFields } from './doc-state'

const doc = (over: Partial<PageDoc> = {}): PageDoc => ({
  slug: 'hello',
  frontmatter: {
    title: 'Hello',
    published: false,
    date: '2026-10-19T14:00:00-04:00',
    updated: '2026-10-19T14:00:00-04:00',
  },
  body: 'Body.\n',
  etag: 'old-etag',
  state: 'draft',
  ...over,
})

describe('after a publish or an unpublish', () => {
  it('takes the etag the server answered with', () => {
    // The etag covers the live file and the draft, and a publish changes
    // both; the old one makes the next save a conflict.
    const next = afterPublish(doc(), {
      slug: 'hello',
      published: true,
      etag: 'new-etag',
      state: 'published',
    })
    expect(next.etag).toBe('new-etag')
    expect(next.state).toBe('published')
    expect(next.frontmatter.published).toBe(true)
  })

  it('takes the ID a first publish gave, and keeps one it had', () => {
    const id = '0b8f5f8e-3c1a-4d2e-9f00-1a2b3c4d5e6f'
    const given = afterPublish(doc(), { slug: 'hello', published: true, etag: 'e', id })
    expect(given.frontmatter.id).toBe(id)
    const kept = afterPublish(doc({ frontmatter: { ...doc().frontmatter, id } }), {
      slug: 'hello',
      published: false,
      etag: 'e',
    })
    expect(kept.frontmatter.id).toBe(id)
  })

  it('records an unpublish', () => {
    const next = afterPublish(doc({ state: 'published' }), {
      slug: 'hello',
      published: false,
      etag: 'e2',
      state: 'draft',
    })
    expect(next.etag).toBe('e2')
    expect(next.state).toBe('draft')
    expect(next.frontmatter.published).toBe(false)
  })

  it('leaves the text and the rest of the page alone', () => {
    const before = doc()
    const next = afterPublish(before, { slug: 'hello', published: true, etag: 'e', state: 'published' })
    expect(next.body).toBe(before.body)
    expect(next.frontmatter.title).toBe('Hello')
    expect(before.etag).toBe('old-etag')
  })
})

describe('the form for a document', () => {
  it('fills every field from the document', () => {
    const fields = formFields(
      doc({
        slug: 'restored',
        frontmatter: {
          title: 'Restored',
          published: false,
          date: '2025-01-02T09:30:00Z',
          updated: '2025-01-02T09:30:00Z',
          description: 'd',
          author: 'Ada',
          template: 'wide',
          tags: ['a', 'b'],
          id: '0b8f5f8e-3c1a-4d2e-9f00-1a2b3c4d5e6f',
        },
      }),
      { user: 'alice', typedAuthor: 'someone', authorEdited: false },
    )
    expect(fields).toEqual({
      title: 'Restored',
      description: 'd',
      author: 'Ada',
      date: '2025-01-02',
      template: 'wide',
      slug: 'restored',
      tags: 'a, b',
      id: '0b8f5f8e-3c1a-4d2e-9f00-1a2b3c4d5e6f',
    })
  })

  it('offers the person signed in when the page names nobody', () => {
    const fields = formFields(doc(), { user: 'alice', typedAuthor: '', authorEdited: false })
    expect(fields.author).toBe('alice')
    expect(fields.template).toBe('')
    expect(fields.tags).toBe('')
    expect(fields.id).toBe('')
  })
})

describe('the date of a page', () => {
  const stored = '2026-10-19T14:00:00-04:00'

  it('is kept as it is when the day was not changed', () => {
    expect(dateFor(stored, dayOf(stored))).toBe(stored)
  })

  it('keeps its time of day when the day is changed', () => {
    expect(dateFor(stored, '2026-11-01')).toBe('2026-11-01T14:00:00-04:00')
  })

  it('is kept when the field is emptied', () => {
    expect(dateFor(stored, '')).toBe(stored)
  })

  it('starts at midnight UTC when there was no time to keep', () => {
    expect(dateFor('', '2026-11-01')).toBe('2026-11-01T00:00:00Z')
  })
})
