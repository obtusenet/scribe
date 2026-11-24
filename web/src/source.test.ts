// Copyright (c) 2026 Obtuse Networking LLC
// SPDX-License-Identifier: MIT

import { afterEach, describe, expect, it } from 'vitest'
import { imageMarkdown, insertAt, loadView, saveView } from './source'

describe('the remembered view', () => {
  afterEach(() => window.localStorage.clear())

  it('is the formatted editor until the reader chooses', () => {
    expect(loadView()).toBe('formatted')
  })

  it('remembers the Markdown view', () => {
    saveView('markdown')
    expect(loadView()).toBe('markdown')
    saveView('formatted')
    expect(loadView()).toBe('formatted')
  })
})

describe('an image in the Markdown view', () => {
  it('is written as Markdown image syntax', () => {
    expect(imageMarkdown('/assets/hello/1a2b3c4d-cat.png', 'cat.png')).toBe(
      '![cat.png](/assets/hello/1a2b3c4d-cat.png)',
    )
  })

  it('cannot end its alt text early', () => {
    expect(imageMarkdown('/a.png', 'a]b[c\\d')).toBe('![a\\]b\\[c\\\\d](/a.png)')
    expect(imageMarkdown('/a.png', 'one\ntwo')).toBe('![one two](/a.png)')
  })
})

describe('inserting at the caret', () => {
  it('puts the snippet at the caret, with the caret after it', () => {
    expect(insertAt('ab', 1, 1, 'X')).toEqual({ text: 'aXb', caret: 2 })
  })

  it('replaces a selection', () => {
    expect(insertAt('a sel b', 2, 5, 'X')).toEqual({ text: 'a X b', caret: 3 })
  })

  it('keeps inside the text', () => {
    expect(insertAt('ab', 9, 12, 'X')).toEqual({ text: 'abX', caret: 3 })
    expect(insertAt('ab', 2, 0, 'X')).toEqual({ text: 'abX', caret: 3 })
  })
})
