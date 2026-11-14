// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The editor's mount point is injected into index.html by the server.
// Everything the client asks for follows it, but only site-absolute
// asset paths: an external or relative URL must be left alone, or the
// editor would rewrite a perfectly good address into a broken one.

import { afterEach, describe, expect, it } from 'vitest'
import { accountPath, assetURL, logoutPath, withBase } from './base'

afterEach(() => {
  delete window.SCRIBE_BASE
})

describe('withBase', () => {
  it('leaves paths alone at the root', () => {
    expect(withBase('/api/pages')).toBe('/api/pages')
  })

  it('prefixes server paths when mounted', () => {
    window.SCRIBE_BASE = '/scribe'
    expect(withBase('/api/pages')).toBe('/scribe/api/pages')
  })
})

describe('assetURL', () => {
  it('leaves page assets alone at the root', () => {
    expect(assetURL('/assets/page/abc-pic.png')).toBe('/assets/page/abc-pic.png')
  })

  it('moves site asset paths under the mount point', () => {
    window.SCRIBE_BASE = '/scribe'
    expect(assetURL('/assets/page/abc-pic.png')).toBe('/scribe/assets/page/abc-pic.png')
  })

  it('leaves external, data and relative URLs alone', () => {
    window.SCRIBE_BASE = '/scribe'
    expect(assetURL('https://example.com/pic.png')).toBe('https://example.com/pic.png')
    expect(assetURL('data:image/png;base64,AAAA')).toBe('data:image/png;base64,AAAA')
    expect(assetURL('./pic.png')).toBe('./pic.png')
  })
})

describe('the sign-out address', () => {
  afterEach(() => {
    delete window.SCRIBE_LOGOUT
  })

  it('is /logout unless the server says otherwise', () => {
    expect(logoutPath()).toBe('/logout')
  })

  it('is what the server says, without the editor prefix', () => {
    window.SCRIBE_BASE = '/scribe'
    window.SCRIBE_LOGOUT = '/comments-auth/logout'
    expect(logoutPath()).toBe('/comments-auth/logout')
    delete window.SCRIBE_BASE
  })
})

describe('accountPath', () => {
  afterEach(() => {
    delete window.SCRIBE_ACCOUNT
  })
  it('is empty unless the server names one: no link without signet', () => {
    expect(accountPath()).toBe('')
  })
  it('is the path the server names', () => {
    window.SCRIBE_ACCOUNT = '/comments-auth/account'
    expect(accountPath()).toBe('/comments-auth/account')
  })
})
