// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

// Where the page details sit and whether they are shown: the form the
// browser keeps them in, and the wiring of the two buttons.

import { afterEach, describe, expect, it } from 'vitest'
import {
  DETAILS_DEFAULT,
  formatDetailsLayout,
  loadDetailsLayout,
  parseDetailsLayout,
  setupDetails,
  showDetails,
} from './layout'

describe('the page details layout', () => {
  afterEach(() => window.localStorage.clear())

  it('is shown at the top until the writer chooses', () => {
    expect(parseDetailsLayout(null)).toEqual(DETAILS_DEFAULT)
    expect(loadDetailsLayout()).toEqual({ place: 'top', open: true })
  })

  it('reads back what it writes', () => {
    for (const place of ['top', 'side'] as const) {
      for (const open of [true, false]) {
        expect(parseDetailsLayout(formatDetailsLayout({ place, open }))).toEqual({ place, open })
      }
    }
  })

  it('takes anything it does not know for the default', () => {
    expect(parseDetailsLayout('left,shut')).toEqual({ place: 'top', open: true })
  })
})

describe('the page details buttons', () => {
  afterEach(() => window.localStorage.clear())

  const build = () => {
    const workspace = document.createElement('div')
    const toggle = document.createElement('button')
    const move = document.createElement('button')
    const fields = document.createElement('div')
    setupDetails(workspace, { toggle, move, fields })
    return { workspace, toggle, move, fields }
  }

  it('put the details away and bring them back, in either place', () => {
    const { workspace, toggle, move, fields } = build()
    expect(workspace.dataset.details).toBe('top')
    toggle.click()
    expect(fields.hidden).toBe(true)
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    move.click()
    expect(workspace.dataset.details).toBe('side')
    expect(workspace.dataset.detailsOpen).toBe('false')
    toggle.click()
    expect(fields.hidden).toBe(false)
    expect(move.title).toBe('Move the page details to the top')
  })

  it('remember the layout', () => {
    const first = build()
    first.move.click()
    first.toggle.click()
    const second = build()
    expect(second.workspace.dataset.details).toBe('side')
    expect(second.fields.hidden).toBe(true)
  })

  it('come back when a field needs attention', () => {
    const { workspace, toggle, fields } = build()
    toggle.click()
    showDetails(workspace, toggle)
    expect(fields.hidden).toBe(false)
    showDetails(workspace, toggle)
    expect(fields.hidden).toBe(false)
  })
})
