// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// The rules of the editor shell: how wide the page list may be, and the
// steps of the zoom.  Pinned here so the wiring cannot drift from them.

import { beforeEach, describe, expect, it } from 'vitest'
import {
  SIDEBAR_DEFAULT,
  SIDEBAR_MAX,
  SIDEBAR_MIN,
  ZOOM_LEVELS,
  clampSidebarWidth,
  loadNumber,
  nearestZoom,
  nextZoom,
  saveNumber,
  zoomLabel,
} from './layout'

describe('the width of the page list', () => {
  it('keeps a width that can be used', () => {
    expect(clampSidebarWidth(10)).toBe(SIDEBAR_MIN)
    expect(clampSidebarWidth(9999)).toBe(SIDEBAR_MAX)
    expect(clampSidebarWidth(300)).toBe(300)
  })

  it('rounds to whole pixels', () => {
    expect(clampSidebarWidth(300.4)).toBe(300)
    expect(clampSidebarWidth(300.6)).toBe(301)
  })

  it('falls back when the number is not a number', () => {
    expect(clampSidebarWidth(Number.NaN)).toBe(SIDEBAR_DEFAULT)
    expect(clampSidebarWidth(Number.POSITIVE_INFINITY)).toBe(SIDEBAR_DEFAULT)
  })
})

describe('the zoom', () => {
  it('starts at normal size', () => {
    expect(nearestZoom(1)).toBe(1)
    expect(nextZoom(1, 1)).toBe(ZOOM_LEVELS[1])
  })

  it('steps up and down through the levels', () => {
    expect(nextZoom(ZOOM_LEVELS[1], 1)).toBe(ZOOM_LEVELS[2])
    expect(nextZoom(ZOOM_LEVELS[2], -1)).toBe(ZOOM_LEVELS[1])
  })

  it('stops at the ends of the scale', () => {
    expect(nextZoom(1, -1)).toBe(1)
    expect(nextZoom(ZOOM_LEVELS[ZOOM_LEVELS.length - 1], 1)).toBe(
      ZOOM_LEVELS[ZOOM_LEVELS.length - 1],
    )
  })

  it('snaps an odd factor to the nearest level', () => {
    expect(nearestZoom(1.2)).toBe(1.15)
    expect(nearestZoom(1.7)).toBe(1.75)
    expect(nearestZoom(Number.NaN)).toBe(1)
  })

  it('shows the size as a percentage', () => {
    expect(zoomLabel(1)).toBe('100%')
    expect(zoomLabel(1.5)).toBe('150%')
  })
})

describe('what the browser remembers', () => {
  beforeEach(() => {
    window.localStorage.clear()
  })

  it('keeps a number and gives it back', () => {
    saveNumber('scribe.test', 42)
    expect(loadNumber('scribe.test', 0)).toBe(42)
  })

  it('falls back when the number was never kept', () => {
    expect(loadNumber('scribe.test', 7)).toBe(7)
  })

  it('falls back when what was kept is not a number', () => {
    window.localStorage.setItem('scribe.test', 'wide')
    expect(loadNumber('scribe.test', 7)).toBe(7)
  })
})
