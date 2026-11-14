// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

import { describe, expect, it } from 'vitest'
import { ApiError } from './api'
import { outcome, refusal } from './outcome'

describe('outcome', () => {
  it('is ok with no warning', () => {
    expect(outcome('published')).toEqual(['published', 'ok'])
    expect(outcome('saved', '')).toEqual(['saved', 'ok'])
  })
  it('tells a warning, as an error, with what was done', () => {
    expect(outcome('unpublished', 'post-unpublish failed: exit status 1')).toEqual([
      'unpublished (post-unpublish failed: exit status 1)',
      'error',
    ])
  })
})

describe('refusal', () => {
  it('says a pre-* hook refused, and why', () => {
    const err = new ApiError(422, 'pre-publish: drafts/p.md has no description')
    expect(refusal(err, 'not published')).toBe('not published: pre-publish: drafts/p.md has no description')
  })
  it('passes any other error through', () => {
    expect(refusal(new ApiError(403, 'this role may not publish a page'), 'not published')).toBe(
      'this role may not publish a page',
    )
    expect(refusal(new Error('network down'), 'not published')).toBe('network down')
    expect(refusal('x', 'not published')).toBe('x')
  })
})
