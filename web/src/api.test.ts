// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// How the client reads an answer that is not ok.

import { afterEach, describe, expect, it } from 'vitest'
import { failure } from './api'

describe('a failed answer', () => {
  const href = window.location.href
  afterEach(() => {
    window.history.replaceState(null, '', href)
  })

  it('carries the server message', () => {
    const err = failure(400, { error: 'file type not allowed: .exe' }, 'upload')
    expect(err.message).toBe('file type not allowed: .exe')
    expect(err.status).toBe(400)
  })

  it('names what failed when the server says nothing', () => {
    expect(failure(500, 'oops', 'upload').message).toBe('upload failed (500)')
  })

  it('sends a refused session to the login page', () => {
    let target = ''
    const loc = window.location
    Object.defineProperty(window, 'location', {
      configurable: true,
      value: { ...loc, set href(v: string) { target = v } },
    })
    try {
      failure(401, { error: 'the session is not valid', login: 'https://login.example.com/' }, 'upload')
    } finally {
      Object.defineProperty(window, 'location', { configurable: true, value: loc })
    }
    expect(target).toBe('https://login.example.com/')
  })
})
