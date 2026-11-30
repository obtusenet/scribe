// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The notice a publish or an unpublish shows: under way, done, done with
// a warning, or not done and why.

import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, ConflictError } from './api'
import { busyLabel, publishBusy, publishDone, publishFailed, setupNotice, showNotice } from './notice'

function box(): HTMLDivElement {
  document.body.innerHTML =
    '<div id="notice" role="status" hidden><span class="notice-text"></span><button class="notice-close">x</button></div>'
  const b = document.getElementById('notice') as HTMLDivElement
  setupNotice(b)
  return b
}

describe('what a publish says', () => {
  it('says it is under way, on the button and in the notice', () => {
    expect(busyLabel(true)).toBe('Publishing…')
    expect(busyLabel(false)).toBe('Unpublishing…')
    expect(publishBusy(true)).toEqual({ tone: 'busy', text: expect.stringMatching(/^Publishing: .*rebuilding the site/) })
    expect(publishBusy(false).text).toMatch(/^Unpublishing: /)
  })

  it('says it is done', () => {
    expect(publishDone(true)).toEqual({ tone: 'ok', text: 'Published: the page is on the site.' })
    expect(publishDone(false).tone).toBe('ok')
  })

  it('says done, but, when the server warned', () => {
    expect(publishDone(true, 'the site was not rebuilt: boom')).toEqual({
      tone: 'warn',
      text: 'Published, but: the site was not rebuilt: boom',
    })
  })

  it('says why it was not done', () => {
    expect(publishFailed(true, new ApiError(422, 'the hook said no'))).toEqual({
      tone: 'error',
      text: 'Not published: the hook said no',
    })
    expect(publishFailed(false, new ApiError(403, 'forbidden')).text).toBe('Not unpublished: forbidden')
    expect(publishFailed(true, new TypeError('Failed to fetch')).text).toMatch(/could not be reached/)
    expect(publishFailed(true, new ConflictError({})).text).toMatch(/changed on the server/)
  })
})

describe('the notice', () => {
  beforeEach(() => vi.useFakeTimers())
  afterEach(() => vi.useRealTimers())

  it('shows busy with no dismiss button, and stays', () => {
    const b = box()
    showNotice(b, publishBusy(true))
    expect(b.hidden).toBe(false)
    expect(b.dataset.tone).toBe('busy')
    expect((b.querySelector('.notice-close') as HTMLButtonElement).hidden).toBe(true)
    vi.advanceTimersByTime(60_000)
    expect(b.hidden).toBe(false)
  })

  it('lets a success go by itself', () => {
    const b = box()
    showNotice(b, publishBusy(true))
    showNotice(b, publishDone(true), 1000)
    expect(b.querySelector('.notice-text')!.textContent).toBe('Published: the page is on the site.')
    vi.advanceTimersByTime(999)
    expect(b.hidden).toBe(false)
    vi.advanceTimersByTime(1)
    expect(b.hidden).toBe(true)
  })

  it('keeps a failure until it is dismissed, and announces it at once', () => {
    const b = box()
    showNotice(b, publishFailed(true, new ApiError(500, 'boom')), 1000)
    vi.advanceTimersByTime(60_000)
    expect(b.hidden).toBe(false)
    expect(b.getAttribute('aria-live')).toBe('assertive')
    ;(b.querySelector('.notice-close') as HTMLButtonElement).click()
    expect(b.hidden).toBe(true)
  })

  it('does not let an old success hide a newer notice', () => {
    const b = box()
    showNotice(b, publishDone(true), 1000)
    showNotice(b, publishBusy(false))
    vi.advanceTimersByTime(5000)
    expect(b.hidden).toBe(false)
    expect(b.dataset.tone).toBe('busy')
  })
})
